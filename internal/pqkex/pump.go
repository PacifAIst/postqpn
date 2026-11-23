// SPDX-License-Identifier: AGPL-3.0-only

package pqkex

import (
	"bytes"
	"crypto/hpke"
	"crypto/rand"
	"crypto/subtle"
	"errors"

	"github.com/PacifAIst/postqpn/internal/ctrl"
)

// X-Wing sizes (verified against go1.27.4, docs/DEPENDENCIES.md).
const (
	EKSize    = 1216
	EncSize   = 1120
	NonceSize = 32
)

// ErrProtocol means the authenticated peer sent something that cannot happen
// in a correct implementation (a failed key confirmation, a broken
// commitment, an invalid X-Wing key). The session must fail closed: there is
// no retry with weaker settings.
var ErrProtocol = errors.New("pqkex: post-quantum key exchange failed verification")

var errNotIdle = errors.New("pqkex: a round is already running")

// Msg is a pump message to send or that was received. Epoch is the key epoch
// it is (to be) authenticated under.
type Msg struct {
	Type  byte
	Epoch uint64
	Body  []byte
}

// Step tells the session what to do after an event. Apply it in this order:
// NewKeys (create the "next" control key set from the new chain key), then
// Install (switch to the next epoch), then Send.
type Step struct {
	NewKeys      *Key // chain key psk_{n+1}; the caller erases it after use
	Install      bool
	Send         []Msg
	Done         bool // a round completed
	SafetyNumber SafetyNumber
	HasSafety    bool // SafetyNumber is set (only when round 0 completes)
}

type state uint8

const (
	idle     state = iota // no round running
	waitCT                // I: PUMP_PK sent
	waitDone              // I: PUMP_ACK sent
	pending               // R: PUMP_CT sent, psk_{n+1} not installed yet
)

// Pump is the post-quantum PSK pump of one peer (docs/PROTOCOL.md section 9).
// It is a pure state machine: no I/O, no clock, no goroutines. Randomness
// comes from crypto/rand (deterministic under testing/cryptotest).
type Pump struct {
	role  Role
	epoch uint64 // epoch of the installed chain key
	psk   Key    // psk_epoch
	th    Key    // transcript hash entering round `epoch`
	st    state

	sk     hpke.PrivateKey // I: ephemeral X-Wing key of the running round
	nonce  Key             // I: nonce_I of the running round
	commit Key
	kconf  Key    // R: confirmation key of psk_{n+1}
	pkBody []byte // I: our PUMP_PK; R: the one PUMP_PK we accepted this round
	ctBody []byte // I: the one PUMP_CT we accepted; R: our cached PUMP_CT
	ackBod []byte // I: our cached PUMP_ACK; R: the PUMP_ACK we accepted (DONE cache)

	nextPSK Key
	nextTH  Key
	sn      SafetyNumber
	hasSN   bool
	th1     Key // transcript after round 0 (not secret; overlay candidates, PROTOCOL.md 9.8)
	hasTH1  bool
}

// NewPump starts a pump in epoch 0 with psk_0 and th_0.
func NewPump(role Role, psk0, th0 *Key) *Pump {
	return &Pump{role: role, psk: *psk0, th: *th0}
}

// Role returns the pump role.
func (p *Pump) Role() Role { return p.role }

// Epoch returns the epoch of the installed chain key.
func (p *Pump) Epoch() uint64 { return p.epoch }

// StateName is the round state as named in docs/PROTOCOL.md sections 9.2
// and 9.3: "idle", "wait-ct", "wait-done" (initiator) or "pending"
// (responder). Used by tests, the state-transition vectors and status.
func (p *Pump) StateName() string {
	return [...]string{"idle", "wait-ct", "wait-done", "pending"}[p.st]
}

// TH1 returns th_1, the transcript hash after round 0, once round 0 is
// complete. It is not key material (a hash over messages that are public to
// the two peers); the overlay candidates are derived from it.
func (p *Pump) TH1() (Key, bool) { return p.th1, p.hasTH1 }

// Busy reports whether a round is running.
func (p *Pump) Busy() bool { return p.st != idle }

// SafetyNumber returns the round-0 safety number once round 0 has completed.
func (p *Pump) SafetyNumber() (SafetyNumber, bool) {
	return p.sn, p.hasSN && p.epoch > 0
}

// StartRound begins round n = Epoch() (initiator only).
func (p *Pump) StartRound() (Step, error) {
	if p.role != Initiator || p.st != idle {
		return Step{}, errNotIdle
	}
	sk, err := hpke.MLKEM768X25519().GenerateKey()
	if err != nil {
		return Step{}, err
	}
	if _, err := rand.Read(p.nonce[:]); err != nil {
		return Step{}, err
	}
	p.sk = sk
	p.commit = commitTo(&p.nonce)
	ek := sk.PublicKey().Bytes()
	p.pkBody = make([]byte, 0, ctrl.PumpPKSize)
	p.pkBody = append(append(p.pkBody, p.commit[:]...), ek...)
	p.st = waitCT
	return Step{Send: []Msg{{Type: ctrl.TypePumpPK, Epoch: p.epoch, Body: p.pkBody}}}, nil
}

// Retransmit returns the message the initiator must resend while it waits
// (PUMP_PK in WAIT_CT, PUMP_ACK in WAIT_DONE). Only the initiator ever
// retransmits.
func (p *Pump) Retransmit() Step {
	if p.role != Initiator {
		return Step{}
	}
	switch p.st {
	case waitCT:
		return Step{Send: []Msg{{Type: ctrl.TypePumpPK, Epoch: p.epoch, Body: p.pkBody}}}
	case waitDone:
		return Step{Send: []Msg{{Type: ctrl.TypePumpACK, Epoch: p.epoch + 1, Body: p.ackBod}}}
	}
	return Step{}
}

// Observe must be called for every authenticated control packet from the
// peer. For the initiator, any packet the responder sent under the next
// epoch proves the responder installed it, so it counts as PUMP_DONE.
func (p *Pump) Observe(epoch uint64) Step {
	if p.role == Initiator && p.st == waitDone && epoch == p.epoch+1 {
		return p.finish(nil)
	}
	return Step{}
}

// Handle processes one authenticated pump message. A nil error with an empty
// Step means the message was a harmless duplicate or out of place and was
// ignored. ErrProtocol means fail closed.
func (p *Pump) Handle(m Msg) (Step, error) {
	if p.role == Initiator {
		return p.handleInitiator(m)
	}
	return p.handleResponder(m)
}

func (p *Pump) handleInitiator(m Msg) (Step, error) {
	switch m.Type {
	case ctrl.TypePumpCT:
		// Only the first PUMP_CT of a round is ever used; duplicates (R
		// answering a retransmitted PK) and different ones are ignored.
		if p.st == waitCT && m.Epoch == p.epoch {
			return p.acceptCT(m.Body)
		}
	case ctrl.TypePumpDone:
		if p.st == waitDone && m.Epoch == p.epoch+1 && len(m.Body) == 0 {
			return p.finish(nil), nil
		}
	}
	return Step{}, nil
}

func (p *Pump) acceptCT(body []byte) (Step, error) {
	if len(body) != ctrl.PumpCTSize || p.sk == nil {
		return Step{}, ErrProtocol
	}
	enc, confR := body[:EncSize], body[EncSize:]
	r, err := hpke.NewRecipient(enc, p.sk, hpke.HKDFSHA256(), hpke.ExportOnly(), pumpInfo(p.epoch, &p.th))
	if err != nil {
		return Step{}, ErrProtocol
	}
	ss, err := r.Export(labelPumpSS, 32)
	if err != nil {
		return Step{}, ErrProtocol
	}
	ek := p.pkBody[32:]
	thNext := nextTranscript(&p.th, p.epoch, &p.commit, ek, enc)
	psk := nextPSK(&p.psk, ss, &thNext)
	clear(ss)
	keys := DeriveEpochKeys(&psk)
	defer keys.Erase()
	want := confirmR(&keys.Confirm, &thNext)
	if subtle.ConstantTimeCompare(want[:], confR) != 1 {
		clear(psk[:])
		return Step{}, ErrProtocol
	}
	confI := confirmI(&keys.Confirm, &thNext, &p.nonce)
	p.sk = nil // drop the ephemeral private key (opaque; best-effort erasure)
	p.ctBody = bytes.Clone(body)
	p.ackBod = append(append(make([]byte, 0, ctrl.PumpACKSize), p.nonce[:]...), confI[:]...)
	p.nextPSK, p.nextTH = psk, thNext
	if p.epoch == 0 {
		p.sn, p.hasSN = safetyNumber(&thNext, &p.nonce), true
	}
	p.st = waitDone
	newKeys := psk
	return Step{
		NewKeys: &newKeys,
		Send:    []Msg{{Type: ctrl.TypePumpACK, Epoch: p.epoch + 1, Body: p.ackBod}},
	}, nil
}

func (p *Pump) handleResponder(m Msg) (Step, error) {
	switch m.Type {
	case ctrl.TypePumpPK:
		if m.Epoch != p.epoch {
			return Step{}, nil // a late PK of a finished round
		}
		switch p.st {
		case idle:
			return p.acceptPK(m.Body)
		case pending:
			if bytes.Equal(m.Body, p.pkBody) { // retransmission: replay the cached CT
				return Step{Send: []Msg{{Type: ctrl.TypePumpCT, Epoch: p.epoch, Body: p.ctBody}}}, nil
			}
			// A different PK for the same round is never answered: that would
			// let a man-in-the-middle choose among several encapsulations.
		}
	case ctrl.TypePumpACK:
		if p.st == pending && m.Epoch == p.epoch+1 {
			return p.acceptACK(m.Body)
		}
		if p.st == idle && p.ackBod != nil && m.Epoch == p.epoch && bytes.Equal(m.Body, p.ackBod) {
			// PUMP_DONE was lost: replay it from the cache.
			return Step{Send: []Msg{{Type: ctrl.TypePumpDone, Epoch: p.epoch, Body: []byte{}}}}, nil
		}
	}
	return Step{}, nil
}

func (p *Pump) acceptPK(body []byte) (Step, error) {
	if len(body) != ctrl.PumpPKSize {
		return Step{}, ErrProtocol
	}
	var commit Key
	copy(commit[:], body[:32])
	ek := body[32:]
	pk, err := hpke.MLKEM768X25519().NewPublicKey(ek)
	if err != nil {
		return Step{}, ErrProtocol
	}
	enc, s, err := hpke.NewSender(pk, hpke.HKDFSHA256(), hpke.ExportOnly(), pumpInfo(p.epoch, &p.th))
	if err != nil {
		return Step{}, ErrProtocol
	}
	ss, err := s.Export(labelPumpSS, 32)
	if err != nil {
		return Step{}, ErrProtocol
	}
	thNext := nextTranscript(&p.th, p.epoch, &commit, ek, enc)
	psk := nextPSK(&p.psk, ss, &thNext)
	clear(ss)
	keys := DeriveEpochKeys(&psk)
	confR := confirmR(&keys.Confirm, &thNext)
	p.kconf = keys.Confirm
	keys.Erase()

	p.commit = commit
	p.pkBody = bytes.Clone(body)
	p.ctBody = append(append(make([]byte, 0, ctrl.PumpCTSize), enc...), confR[:]...)
	p.ackBod = nil // the previous round's DONE cache is no longer needed
	p.nextPSK, p.nextTH = psk, thNext
	p.st = pending
	newKeys := psk
	return Step{
		NewKeys: &newKeys,
		Send:    []Msg{{Type: ctrl.TypePumpCT, Epoch: p.epoch, Body: p.ctBody}},
	}, nil
}

func (p *Pump) acceptACK(body []byte) (Step, error) {
	if len(body) != ctrl.PumpACKSize {
		return Step{}, ErrProtocol
	}
	var nonce Key
	copy(nonce[:], body[:32])
	c := commitTo(&nonce)
	want := confirmI(&p.kconf, &p.nextTH, &nonce)
	okCommit := subtle.ConstantTimeCompare(c[:], p.commit[:])
	okConf := subtle.ConstantTimeCompare(want[:], body[32:])
	if okCommit&okConf != 1 {
		return Step{}, ErrProtocol
	}
	if p.epoch == 0 {
		p.sn, p.hasSN = safetyNumber(&p.nextTH, &nonce), true
	}
	clear(nonce[:])
	ack := bytes.Clone(body)
	st := p.finish(ack)
	st.Send = []Msg{{Type: ctrl.TypePumpDone, Epoch: p.epoch, Body: []byte{}}}
	return st, nil
}

// finish installs psk_{n+1}: the epoch advances and the old chain key,
// transcript and round secrets are erased.
func (p *Pump) finish(ackCache []byte) Step {
	round := p.epoch
	clear(p.psk[:])
	p.psk, p.th = p.nextPSK, p.nextTH
	clear(p.nextPSK[:])
	clear(p.nonce[:])
	clear(p.kconf[:])
	p.epoch++
	p.st = idle
	p.sk = nil
	p.pkBody, p.ctBody = nil, nil
	p.ackBod = ackCache
	st := Step{Install: true, Done: true}
	if round == 0 {
		p.th1, p.hasTH1 = p.th, true
	}
	if round == 0 && p.hasSN {
		st.SafetyNumber, st.HasSafety = p.sn, true
	}
	return st
}

// Close erases all key material held by the pump.
func (p *Pump) Close() {
	clear(p.psk[:])
	clear(p.th[:])
	clear(p.nextPSK[:])
	clear(p.nextTH[:])
	clear(p.nonce[:])
	clear(p.kconf[:])
	p.sk = nil
	p.pkBody, p.ctBody, p.ackBod = nil, nil, nil
	p.st = idle
}
