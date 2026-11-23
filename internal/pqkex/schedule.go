// SPDX-License-Identifier: AGPL-3.0-only

package pqkex

import (
	"bytes"
	"crypto/hkdf"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/binary"
	"errors"
)

// Labels (docs/PROTOCOL.md section 4). Every label starts with
// "postqpn v1 ", which binds the protocol version into every key.
const (
	labelPairing      = "postqpn v1 pairing"
	labelBundleA2B    = "postqpn v1 bundle a2b"
	labelBundleB2A    = "postqpn v1 bundle b2a"
	labelPairingTH    = "postqpn v1 pairing transcript"
	labelPSK0         = "postqpn v1 psk 0"
	labelCtrlI2R      = "postqpn v1 ctrl i2r"
	labelCtrlR2I      = "postqpn v1 ctrl r2i"
	labelConfirm      = "postqpn v1 confirm"
	labelWGPSK        = "postqpn v1 wg psk"
	labelCommit       = "postqpn v1 commit"
	labelPumpInfo     = "postqpn v1 pump"
	labelPumpSS       = "postqpn v1 pump ss"
	labelPumpTH       = "postqpn v1 pump transcript"
	labelPSK          = "postqpn v1 psk"
	labelConfirmR     = "postqpn v1 confirm R"
	labelConfirmI     = "postqpn v1 confirm I"
	labelSafetyNumber = "postqpn v1 sas"
)

// Key is a 32-byte symmetric key or hash.
type Key = [32]byte

func extract(salt, ikm []byte) []byte {
	prk, err := hkdf.Extract(sha256.New, ikm, salt)
	if err != nil {
		// Unreachable: HKDF-Extract with SHA-256 cannot fail for these inputs.
		panic("pqkex: hkdf.Extract: " + err.Error())
	}
	return prk
}

func expand(prk []byte, info []byte, n int) []byte {
	out, err := hkdf.Expand(sha256.New, prk, string(info), n)
	if err != nil {
		// Unreachable: Expand fails only when n > 255*32; n is a constant ≤ 32.
		panic("pqkex: hkdf.Expand: " + err.Error())
	}
	return out
}

func expandKey(prk []byte, info ...[]byte) Key {
	var k Key
	copy(k[:], expand(prk, bytes.Join(info, nil), 32))
	return k
}

func u64le(v uint64) []byte { return binary.LittleEndian.AppendUint64(nil, v) }

func hashOf(parts ...[]byte) Key {
	h := sha256.New()
	for _, p := range parts {
		h.Write(p)
	}
	var k Key
	h.Sum(k[:0])
	return k
}

func mac(key *Key, parts ...[]byte) Key {
	m := hmac.New(sha256.New, key[:])
	for _, p := range parts {
		m.Write(p)
	}
	var k Key
	m.Sum(k[:0])
	return k
}

// Pairing holds the keys derived from the pairing secret S
// (docs/PROTOCOL.md section 4.1).
type Pairing struct {
	prk Key
	A2B Key // invite key (inviter → joiner)
	B2A Key // reply key (joiner → inviter)
}

// NewPairing derives the pairing keys from S.
func NewPairing(secret *Key) *Pairing {
	p := &Pairing{}
	copy(p.prk[:], extract([]byte(labelPairing), secret[:]))
	p.A2B = expandKey(p.prk[:], []byte(labelBundleA2B))
	p.B2A = expandKey(p.prk[:], []byte(labelBundleB2A))
	return p
}

// Finish computes the pairing transcript th_0 and psk_0 from the decrypted,
// padded invite and reply plaintexts (docs/PROTOCOL.md section 4.2).
func (p *Pairing) Finish(invitePT, replyPT []byte) (th0, psk0 Key) {
	th0 = hashOf([]byte(labelPairingTH), invitePT, replyPT)
	psk0 = expandKey(p.prk[:], []byte(labelPSK0), th0[:])
	return th0, psk0
}

// Erase overwrites the pairing keys.
func (p *Pairing) Erase() {
	clear(p.prk[:])
	clear(p.A2B[:])
	clear(p.B2A[:])
}

// EpochKeys are the keys derived from one chain key psk_n
// (docs/PROTOCOL.md section 4.3).
type EpochKeys struct {
	I2R     Key // control packets sent by the pump initiator
	R2I     Key // control packets sent by the pump responder
	Confirm Key // pump key confirmation
	WGPSK   Key // WireGuard preshared_key (Phase 3)
}

// DeriveEpochKeys expands psk_n, used directly as the HKDF-Expand PRK
// (RFC 5869 section 3.3: it is already a uniformly random key).
func DeriveEpochKeys(psk *Key) EpochKeys {
	return EpochKeys{
		I2R:     expandKey(psk[:], []byte(labelCtrlI2R)),
		R2I:     expandKey(psk[:], []byte(labelCtrlR2I)),
		Confirm: expandKey(psk[:], []byte(labelConfirm)),
		WGPSK:   expandKey(psk[:], []byte(labelWGPSK)),
	}
}

// Erase overwrites the keys.
func (e *EpochKeys) Erase() {
	clear(e.I2R[:])
	clear(e.R2I[:])
	clear(e.Confirm[:])
	clear(e.WGPSK[:])
}

// Role is the pump role of a peer.
type Role uint8

// Pump roles.
const (
	Initiator Role = 1
	Responder Role = 2
)

func (r Role) String() string {
	if r == Initiator {
		return "initiator"
	}
	return "responder"
}

// ErrSameKey means both peers presented the same WireGuard public key.
var ErrSameKey = errors.New("pqkex: both peers have the same WireGuard key")

// RoleFor returns this peer's role: the bytewise-lower WireGuard static
// public key is the initiator (docs/PROTOCOL.md section 4.3).
func RoleFor(own, peer *Key) (Role, error) {
	switch bytes.Compare(own[:], peer[:]) {
	case -1:
		return Initiator, nil
	case 1:
		return Responder, nil
	}
	return 0, ErrSameKey
}

// Round derivations (docs/PROTOCOL.md section 4.4). They are separate
// functions so the test vectors can check every intermediate value.

func commitTo(nonce *Key) Key { return hashOf([]byte(labelCommit), nonce[:]) }

func pumpInfo(n uint64, th *Key) []byte {
	return bytes.Join([][]byte{[]byte(labelPumpInfo), u64le(n), th[:]}, nil)
}

func nextTranscript(th *Key, n uint64, commit *Key, ek, enc []byte) Key {
	return hashOf([]byte(labelPumpTH), th[:], u64le(n), commit[:], ek, enc)
}

func nextPSK(psk *Key, ss []byte, thNext *Key) Key {
	prk := extract(psk[:], ss)
	defer clear(prk)
	return expandKey(prk, []byte(labelPSK), thNext[:])
}

func confirmR(kconf, thNext *Key) Key { return mac(kconf, []byte(labelConfirmR), thNext[:]) }

func confirmI(kconf, thNext, nonce *Key) Key {
	return mac(kconf, []byte(labelConfirmI), thNext[:], nonce[:])
}

// SafetyNumber is the 6-digit number both users compare after round 0
// (docs/PROTOCOL.md section 10).
type SafetyNumber uint32

// String formats the number as two groups of three digits, e.g. "042 917".
func (s SafetyNumber) String() string {
	v := uint32(s)
	b := []byte("000 000")
	for i := 6; i >= 0; i-- {
		if i == 3 {
			continue
		}
		b[i] = byte('0' + v%10)
		v /= 10
	}
	return string(b)
}

func safetyNumber(th1, nonce *Key) SafetyNumber {
	prk := extract([]byte(labelSafetyNumber), append(th1[:len(th1):len(th1)], nonce[:]...))
	defer clear(prk)
	out := expand(prk, []byte(labelSafetyNumber), 8)
	return SafetyNumber(binary.LittleEndian.Uint64(out) % 1_000_000)
}
