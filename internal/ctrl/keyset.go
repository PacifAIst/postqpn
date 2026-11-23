// SPDX-License-Identifier: AGPL-3.0-only

package ctrl

import (
	"crypto/cipher"
	"encoding/binary"

	"golang.org/x/crypto/chacha20poly1305"
)

// KeySet holds the two direction keys of one epoch, the send counter, the
// next fragment message ID and the receive replay window
// (docs/PROTOCOL.md section 7.2). It keeps its counters for its whole life,
// including when it moves from the "next" slot to "current".
type KeySet struct {
	epoch   uint64
	sendKey [32]byte
	recvKey [32]byte
	send    cipher.AEAD
	recv    cipher.AEAD
	sendCtr uint64
	msgID   uint32
	window  Window
}

// NewKeySet builds the key set for epoch. initiator selects which of the two
// direction keys is used for sending (I sends with i2r).
func NewKeySet(epoch uint64, initiator bool, i2r, r2i *[32]byte) *KeySet {
	k := &KeySet{epoch: epoch}
	if initiator {
		k.sendKey, k.recvKey = *i2r, *r2i
	} else {
		k.sendKey, k.recvKey = *r2i, *i2r
	}
	// chacha20poly1305.New only fails for a wrong key length, which the
	// [32]byte type rules out.
	k.send, _ = chacha20poly1305.New(k.sendKey[:])
	k.recv, _ = chacha20poly1305.New(k.recvKey[:])
	return k
}

// Epoch returns the key epoch of this set.
func (k *KeySet) Epoch() uint64 { return k.epoch }

// SetCounter sets the next send counter. Only tests and test-vector
// generation use it.
func (k *KeySet) SetCounter(c uint64) { k.sendCtr = c }

// SetMsgID sets the next fragment message ID (tests and vectors only).
func (k *KeySet) SetMsgID(id uint32) { k.msgID = id }

// sealOne builds one datagram: header ‖ ChaCha20-Poly1305(plaintext), with the
// header as AAD and the counter as nonce.
func (k *KeySet) sealOne(typ, flags byte, plaintext []byte) ([]byte, error) {
	if len(plaintext) > MaxPlaintext {
		return nil, ErrTooLarge
	}
	if k.sendCtr >= CounterLimit {
		return nil, ErrCounterLimit
	}
	h := Header{Type: typ, Flags: flags, Epoch16: uint16(k.epoch), Counter: k.sendCtr}
	k.sendCtr++
	out := make([]byte, HeaderSize, HeaderSize+len(plaintext)+TagSize)
	h.put(out)
	return k.send.Seal(out, nonce(h.Counter), plaintext, out[:HeaderSize]), nil
}

// Seal turns one message into datagrams under this key set. The session
// uses Channel.Seal; this exists for test vectors.
func (k *KeySet) Seal(typ byte, body []byte) ([][]byte, error) { return k.seal(typ, body) }

// seal turns one message into one or more datagrams, fragmenting the types
// that always use fragment framing (docs/PROTOCOL.md section 7.4).
func (k *KeySet) seal(typ byte, body []byte) ([][]byte, error) {
	if !knownType(typ) {
		return nil, ErrMalformed
	}
	if err := CheckBodySize(typ, body); err != nil {
		return nil, err
	}
	if !fragmented(typ) {
		d, err := k.sealOne(typ, 0, body)
		if err != nil {
			return nil, err
		}
		return [][]byte{d}, nil
	}
	count := (len(body) + MaxFragPayload - 1) / MaxFragPayload
	if count == 0 {
		count = 1
	}
	if count > MaxFrags {
		return nil, ErrTooLarge
	}
	id := k.msgID
	k.msgID++
	out := make([][]byte, 0, count)
	pt := make([]byte, 0, MaxPlaintext)
	for i := 0; i < count; i++ {
		end := min((i+1)*MaxFragPayload, len(body))
		pt = pt[:FragHeaderSize]
		binary.LittleEndian.PutUint32(pt[0:4], id)
		pt[4] = byte(i)
		pt[5] = byte(count)
		pt = append(pt, body[i*MaxFragPayload:end]...)
		d, err := k.sealOne(typ, FlagFrag, pt)
		if err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, nil
}

// open authenticates and decrypts one datagram whose header has already been
// parsed, then applies the replay window. The window is updated only after
// the tag verifies.
func (k *KeySet) open(h Header, d []byte) (plaintext []byte, newest bool, err error) {
	pt, err := k.recv.Open(nil, nonce(h.Counter), d[HeaderSize:], d[:HeaderSize])
	if err != nil {
		return nil, false, ErrAuth
	}
	ok, newest := k.window.Accept(h.Counter)
	if !ok {
		return nil, false, ErrReplay
	}
	return pt, newest, nil
}

// erase overwrites the raw key bytes. The AEAD objects keep their own copy
// inside x/crypto, which Go gives us no way to wipe (best effort,
// docs/PROTOCOL.md section 11).
func (k *KeySet) erase() {
	clear(k.sendKey[:])
	clear(k.recvKey[:])
	k.send, k.recv = nil, nil
}
