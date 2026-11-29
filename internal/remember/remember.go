// SPDX-License-Identifier: MIT

// Package remember implements remembered devices (docs/PHASE4.md P5,
// docs/PROTOCOL.md section 8.7 and row P5): after a pairing in which both
// sides opted in (--remember), the server keeps a device record and the
// client a server record, and the client later reconnects without codes.
//
// The reconnect is two messages on the server's fixed UDP port:
//
//	RESUME  0x5E 0x01 ‖ tag 16 ‖ nonce_c 24 ‖ AEAD(ts u64 ‖ wg_c 32 ‖ flags 1)
//	RESUMED 0x5E 0x02 ‖ nonce_c 24 ‖ nonce_s 24 ‖ AEAD(wg_s 32 ‖ port u16 ‖ flags 1)
//
// sealed with XChaCha20-Poly1305 under a key derived from the device key
// K_dev, the header as associated data. The tag is derived from K_dev too
// (Tag), so it changes with every key update: an observer cannot link a
// device's reconnections by a fixed identifier (the record's ID never
// leaves the two devices). Both sides then derive the new session's psk_0
// from K_dev, both nonces and both fresh WireGuard keys, and run a normal
// session: the post-quantum pump starts at once. After that session's
// first epoch both derive the next key (Next); see store.go for how each
// side keeps it until the other has confirmed it.
package remember

import (
	"bytes"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"time"

	"golang.org/x/crypto/chacha20poly1305"
)

// Wire constants (PROTOCOL.md 8.7).
const (
	MsgType   = 0x5E // inside the control range, so the mux passes it on
	OpResume  = 0x01
	OpResumed = 0x02

	IDSize      = 16
	TagSize     = 16
	KeySize     = 32
	NonceSize   = chacha20poly1305.NonceSizeX // 24
	ResumeSize  = 2 + TagSize + NonceSize + 8 + 32 + 1 + chacha20poly1305.Overhead
	ResumedSize = 2 + NonceSize + NonceSize + 32 + 2 + 1 + chacha20poly1305.Overhead

	// DefaultPort is the server's fixed port for reconnects (postqpn serve).
	DefaultPort = 51900
	// MaxSkew is how far a RESUME's timestamp may be from the server's clock.
	MaxSkew = 2 * time.Minute
)

// Key is a 32-byte key.
type Key = [KeySize]byte

// ID identifies a remembered device on its server and names its record
// files on both sides. It is never sent: the wire carries a Tag.
type ID = [IDSize]byte

// Tag is what a RESUME carries instead of the device's ID: derived from the
// device key, so it changes whenever the key does.
type Tag = [TagSize]byte

var (
	ErrMalformed = errors.New("remember: malformed message")
	ErrAuth      = errors.New("remember: message not authentic")
	ErrSkew      = errors.New("remember: timestamp outside the allowed clock skew")
)

const (
	labelRemember = "postqpn v1 remember"
	labelKey      = "postqpn v1 remember key"
	labelID       = "postqpn v1 remember id"
	labelNext     = "postqpn v1 remember next"
	labelResume   = "postqpn v1 resume"
	labelAEAD     = "postqpn v1 resume aead"
	labelTag      = "postqpn v1 resume tag"
	labelPSK      = "postqpn v1 resume psk"
	labelTH       = "postqpn v1 resume th"
)

func extract(salt, ikm []byte) []byte {
	prk, err := hkdf.Extract(sha256.New, ikm, salt)
	if err != nil {
		panic("remember: hkdf.Extract: " + err.Error()) // unreachable with SHA-256
	}
	return prk
}

func expand(prk []byte, info []byte, n int) []byte {
	out, err := hkdf.Expand(sha256.New, prk, string(info), n)
	if err != nil {
		panic("remember: hkdf.Expand: " + err.Error()) // unreachable: n ≤ 32
	}
	return out
}

// Initial derives the device id and the first device key from the pairing
// session's first post-quantum WireGuard PSK (epoch 1) and its transcript
// hash th_0. Both sides compute it when epoch 1 is installed, so the stored
// key never depends on the classical part alone.
func Initial(wgpsk1, th0 *Key) (ID, Key) {
	prk := extract([]byte(labelRemember), wgpsk1[:])
	var id ID
	var k Key
	copy(id[:], expand(prk, append([]byte(labelID), th0[:]...), IDSize))
	copy(k[:], expand(prk, append([]byte(labelKey), th0[:]...), KeySize))
	clear(prk)
	return id, k
}

// Next is the device key after a resumed session whose epoch-1 WireGuard
// PSK is wgpsk1.
func Next(k, wgpsk1 *Key) Key {
	prk := extract(k[:], wgpsk1[:])
	var n Key
	copy(n[:], expand(prk, []byte(labelNext), KeySize))
	clear(prk)
	return n
}

func aeadKey(k *Key) []byte {
	prk := extract([]byte(labelResume), k[:])
	out := expand(prk, []byte(labelAEAD), 32)
	clear(prk)
	return out
}

// TagOf is the tag of a RESUME made with key k: the server finds the device
// and the key by it. It changes with the key, and is separated from the
// AEAD key by its HKDF label.
func TagOf(k *Key) Tag {
	prk := extract([]byte(labelResume), k[:])
	var t Tag
	copy(t[:], expand(prk, []byte(labelTag), TagSize))
	clear(prk)
	return t
}

// Resume is a client's reconnect request.
type Resume struct {
	Tag   Tag
	Nonce [NonceSize]byte // nonce_c
	Time  time.Time
	WG    [32]byte // the client's fresh WireGuard public key
	Flags byte     // 0 (reserved)
	frame []byte
}

// Resumed is the server's answer.
type Resumed struct {
	ClientNonce [NonceSize]byte
	Nonce       [NonceSize]byte // nonce_s
	WG          [32]byte        // the server's fresh WireGuard public key
	Port        uint16          // the port of the server's session for this reconnect
	Flags       byte            // 0 (reserved)
	frame       []byte
}

// Frame returns the message as it was sent or received.
func (r *Resume) Frame() []byte  { return r.frame }
func (r *Resumed) Frame() []byte { return r.frame }

// SealResume builds a RESUME under key k with a fresh nonce.
func SealResume(k *Key, now time.Time, wg [32]byte) (*Resume, error) {
	r := &Resume{Tag: TagOf(k), Time: now, WG: wg}
	if _, err := rand.Read(r.Nonce[:]); err != nil {
		return nil, err
	}
	aead, err := chacha20poly1305.NewX(aeadKey(k))
	if err != nil {
		return nil, err
	}
	hdr := append([]byte{MsgType, OpResume}, r.Tag[:]...)
	hdr = append(hdr, r.Nonce[:]...)
	pt := binary.LittleEndian.AppendUint64(nil, uint64(now.Unix()))
	pt = append(pt, wg[:]...)
	pt = append(pt, 0)
	r.frame = aead.Seal(hdr, r.Nonce[:], pt, hdr)
	return r, nil
}

// ResumeTag reads the tag of a RESUME, so that the server can find the
// device and the key before opening it.
func ResumeTag(d []byte) (Tag, bool) {
	var t Tag
	if len(d) != ResumeSize || d[0] != MsgType || d[1] != OpResume {
		return t, false
	}
	copy(t[:], d[2:2+TagSize])
	return t, true
}

// OpenResume authenticates a RESUME with the device key k and checks its
// timestamp against now.
func OpenResume(k *Key, d []byte, now time.Time) (*Resume, error) {
	tag, ok := ResumeTag(d)
	if !ok {
		return nil, ErrMalformed
	}
	aead, err := chacha20poly1305.NewX(aeadKey(k))
	if err != nil {
		return nil, err
	}
	hdrLen := 2 + TagSize + NonceSize
	pt, err := aead.Open(nil, d[2+TagSize:hdrLen], d[hdrLen:], d[:hdrLen])
	if err != nil {
		return nil, ErrAuth
	}
	if pt[40] != 0 {
		return nil, ErrMalformed
	}
	r := &Resume{Tag: tag, Time: time.Unix(int64(binary.LittleEndian.Uint64(pt[:8])), 0), frame: bytes.Clone(d)}
	copy(r.Nonce[:], d[2+TagSize:hdrLen])
	copy(r.WG[:], pt[8:40])
	if d := now.Sub(r.Time); d > MaxSkew || d < -MaxSkew {
		return nil, ErrSkew
	}
	return r, nil
}

// SealResumed builds the answer to req.
func SealResumed(k *Key, req *Resume, wg [32]byte, port uint16) (*Resumed, error) {
	r := &Resumed{ClientNonce: req.Nonce, WG: wg, Port: port}
	if _, err := rand.Read(r.Nonce[:]); err != nil {
		return nil, err
	}
	aead, err := chacha20poly1305.NewX(aeadKey(k))
	if err != nil {
		return nil, err
	}
	hdr := append([]byte{MsgType, OpResumed}, req.Nonce[:]...)
	hdr = append(hdr, r.Nonce[:]...)
	pt := append(wg[:len(wg):len(wg)], 0, 0, 0)
	binary.LittleEndian.PutUint16(pt[32:], port)
	r.frame = aead.Seal(hdr, r.Nonce[:], pt, hdr)
	return r, nil
}

// IsMsg reports whether d is a RESUME or RESUMED (first byte 0x5E).
func IsMsg(d []byte) bool { return len(d) >= 2 && d[0] == MsgType }

// IsResumed reports whether d looks like a RESUMED.
func IsResumed(d []byte) bool {
	return len(d) == ResumedSize && d[0] == MsgType && d[1] == OpResumed
}

// OpenResumed authenticates the server's answer to req.
func OpenResumed(k *Key, req *Resume, d []byte) (*Resumed, error) {
	if !IsResumed(d) {
		return nil, ErrMalformed
	}
	hdrLen := 2 + 2*NonceSize
	if !bytes.Equal(d[2:2+NonceSize], req.Nonce[:]) {
		return nil, ErrAuth // an answer to another request
	}
	aead, err := chacha20poly1305.NewX(aeadKey(k))
	if err != nil {
		return nil, err
	}
	pt, err := aead.Open(nil, d[2+NonceSize:hdrLen], d[hdrLen:], d[:hdrLen])
	if err != nil {
		return nil, ErrAuth
	}
	if pt[34] != 0 {
		return nil, ErrMalformed
	}
	r := &Resumed{ClientNonce: req.Nonce, Port: binary.LittleEndian.Uint16(pt[32:34]), frame: bytes.Clone(d)}
	copy(r.Nonce[:], d[2+NonceSize:hdrLen])
	copy(r.WG[:], pt[:32])
	if r.Port == 0 {
		return nil, ErrMalformed
	}
	return r, nil
}

// SessionKeys derives the resumed session's psk_0 and th_0 from the device
// key and both messages (which carry both nonces and both WireGuard keys).
func SessionKeys(k *Key, req *Resume, resp *Resumed) (psk0, th0 Key) {
	info := append([]byte(labelPSK), req.Nonce[:]...)
	info = append(info, resp.Nonce[:]...)
	info = append(info, req.WG[:]...)
	info = append(info, resp.WG[:]...)
	prk := extract([]byte(labelPSK), k[:])
	copy(psk0[:], expand(prk, info, KeySize))
	clear(prk)
	h := sha256.New()
	h.Write([]byte(labelTH))
	h.Write(req.frame)
	h.Write(resp.frame)
	copy(th0[:], h.Sum(nil))
	return psk0, th0
}
