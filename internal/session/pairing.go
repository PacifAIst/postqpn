// SPDX-License-Identifier: AGPL-3.0-only

package session

import (
	"crypto/ecdh"
	"crypto/rand"
	"errors"
	"sync"
	"time"

	"github.com/PacifAIst/postqpn/internal/bundle"
	"github.com/PacifAIst/postqpn/internal/pqkex"
	"github.com/PacifAIst/postqpn/internal/ui"
)

// InviterProbeDeadline: how long the inviter probes after accepting the reply
// (docs/PROTOCOL.md section 8.4).
const InviterProbeDeadline = 60 * time.Second

// newWGKey creates the per-session WireGuard static key pair. In Phases 1–2
// only the public key is used (roles and transcript); the tunnel uses the
// private key from Phase 3.
func newWGKey() (*ecdh.PrivateKey, [32]byte, error) {
	k, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		return nil, [32]byte{}, err
	}
	return k, [32]byte(k.PublicKey().Bytes()), nil
}

// Inviter holds the inviter's pairing state until one reply is accepted.
type Inviter struct {
	secret  pqkex.Key
	pairing *pqkex.Pairing
	Invite  *bundle.Invite
	Frame   []byte // the 558-byte invite
	pt      []byte
	wgPriv  *ecdh.PrivateKey
	opts    bundle.Options

	mu   sync.Mutex
	used bool
}

// NewInviter creates a fresh pairing secret, session ID and WireGuard key and
// encrypts the invite.
func NewInviter(now time.Time, ttl time.Duration, cands []bundle.Candidate, nat bundle.NATHint, flags uint8, opts bundle.Options) (*Inviter, error) {
	inv := &Inviter{opts: opts}
	if _, err := rand.Read(inv.secret[:]); err != nil {
		return nil, err
	}
	priv, pub, err := newWGKey()
	if err != nil {
		return nil, err
	}
	inv.wgPriv = priv
	inv.pairing = pqkex.NewPairing(&inv.secret)
	inv.Invite = &bundle.Invite{
		Created: now, Expires: now.Add(ttl), WGPublic: pub, NAT: nat, Flags: flags, Candidates: cands,
	}
	if _, err := rand.Read(inv.Invite.SessionID[:]); err != nil {
		return nil, err
	}
	inv.Frame, inv.pt, err = bundle.SealInvite(&inv.pairing.A2B, inv.Invite, rand.Reader, opts)
	if err != nil {
		return nil, err
	}
	return inv, nil
}

// Secret returns the pairing secret, which only goes into the link or the
// text invite that the user passes on.
func (i *Inviter) Secret() *pqkex.Key { return &i.secret }

// AcceptReply validates a reply. Only the first valid reply is ever accepted
// (single use, docs/PROTOCOL.md section 5.7 step 7).
func (i *Inviter) AcceptReply(frame []byte, now time.Time) (Peer, error) {
	i.mu.Lock()
	defer i.mu.Unlock()
	if i.used {
		return Peer{}, ui.AlreadyUsed
	}
	rep, rpt, err := bundle.OpenReply(&i.pairing.B2A, frame, i.Invite, now, i.opts)
	if err != nil {
		return Peer{}, bundleProblem(err, false)
	}
	i.used = true
	th0, psk0 := i.pairing.Finish(i.pt, rpt)
	p := Peer{
		Inviter: true, PSK0: psk0, TH0: th0, OwnWG: i.Invite.WGPublic, PeerWG: rep.WGPublic,
		OwnWGPriv:      [32]byte(i.wgPriv.Bytes()),
		PeerCandidates: rep.Candidates, ProbeDeadline: now.Add(InviterProbeDeadline),
		OwnNAT: i.Invite.NAT, PeerNAT: rep.NAT,
	}
	i.Erase()
	return p, nil
}

// Erase drops the pairing secret and keys.
func (i *Inviter) Erase() {
	clear(i.secret[:])
	i.pairing.Erase()
}

// Joiner is the joiner's side: it opens an invite and produces the reply.
type Joiner struct {
	Invite     *bundle.Invite
	ReplyFrame []byte
	wgPriv     *ecdh.PrivateKey
}

// Join decrypts and validates the invite, builds the reply and derives the
// session keys. The reply frame must be sent back to the inviter.
func Join(secret *pqkex.Key, frame []byte, now time.Time, cands []bundle.Candidate, nat bundle.NATHint, flags uint8, opts bundle.Options) (*Joiner, Peer, error) {
	pairing := pqkex.NewPairing(secret)
	defer pairing.Erase()
	inv, ipt, err := bundle.OpenInvite(&pairing.A2B, frame, now, opts)
	if err != nil {
		return nil, Peer{}, bundleProblem(err, true)
	}
	priv, pub, err := newWGKey()
	if err != nil {
		return nil, Peer{}, err
	}
	rep := &bundle.Reply{SessionID: inv.SessionID, Created: now, WGPublic: pub, NAT: nat, Flags: flags, Candidates: cands}
	rframe, rpt, err := bundle.SealReply(&pairing.B2A, rep, rand.Reader, opts)
	if err != nil {
		return nil, Peer{}, ui.Internal("building the reply")
	}
	th0, psk0 := pairing.Finish(ipt, rpt)
	j := &Joiner{Invite: inv, ReplyFrame: rframe, wgPriv: priv}
	p := Peer{
		PSK0: psk0, TH0: th0, OwnWG: pub, PeerWG: inv.WGPublic,
		OwnWGPriv:      [32]byte(priv.Bytes()),
		PeerCandidates: inv.Candidates, ProbeDeadline: inv.Expires,
		OwnNAT: nat, PeerNAT: inv.NAT,
	}
	return j, p, nil
}

// bundleProblem maps a bundle error to the user-facing problem.
func bundleProblem(err error, invite bool) *ui.Problem {
	switch {
	case errors.Is(err, bundle.ErrDecrypt):
		if invite {
			return ui.WrongSecret
		}
		return ui.WrongReplyCode
	case errors.Is(err, bundle.ErrVersion):
		return ui.OtherVersion
	case errors.Is(err, bundle.ErrUnsupported):
		return ui.NeedsNewerVersion
	case errors.Is(err, bundle.ErrKind):
		return ui.WrongKind
	case errors.Is(err, bundle.ErrExpired):
		return ui.InviteExpired
	case errors.Is(err, bundle.ErrNotYetValid):
		return ui.ClockWrong
	case errors.Is(err, bundle.ErrSession):
		return ui.ReplyForOtherInvite
	}
	return ui.BadCode
}
