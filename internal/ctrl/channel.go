// SPDX-License-Identifier: AGPL-3.0-only

package ctrl

import (
	"encoding/binary"
	"time"
)

// Timing constants from docs/PROTOCOL.md sections 7.2 and 7.4.
const (
	PrevGrace          = 30 * time.Second
	ReassemblyTimeout  = 5 * time.Second
	maxReassemblies    = 4
	maxReassembledSize = MaxFrags * MaxFragPayload
)

// Message is one complete, authenticated control message.
type Message struct {
	Type    byte
	Epoch   uint64 // key epoch it was authenticated under
	Body    []byte
	Newest  bool // the datagram carrying it had the highest counter seen so far in that key set
	Counter uint64
}

// Channel is one peer's view of the control channel: up to three key sets
// (prev, cur, next) and the fragment reassembly buffer.
// It is not safe for concurrent use; the session event loop owns it.
type Channel struct {
	initiator  bool
	prev       *KeySet
	cur        *KeySet
	next       *KeySet
	prevExpiry time.Time
	reasm      []*reassembly
}

// NewChannel starts a channel whose current key set is epoch.
func NewChannel(initiator bool, epoch uint64, i2r, r2i *[32]byte) *Channel {
	return &Channel{initiator: initiator, cur: NewKeySet(epoch, initiator, i2r, r2i)}
}

// CurrentEpoch is the epoch of the current key set.
func (c *Channel) CurrentEpoch() uint64 { return c.cur.epoch }

// HasNext reports whether a next key set exists.
func (c *Channel) HasNext() bool { return c.next != nil }

// AddNext creates the key set for epoch cur+1 (during a pump round).
func (c *Channel) AddNext(i2r, r2i *[32]byte) {
	if c.next != nil {
		c.next.erase()
	}
	c.next = NewKeySet(c.cur.epoch+1, c.initiator, i2r, r2i)
}

// Install moves next to current and current to prev (kept for PrevGrace).
func (c *Channel) Install(now time.Time) bool {
	if c.next == nil {
		return false
	}
	if c.prev != nil {
		c.prev.erase()
	}
	c.prev, c.cur, c.next = c.cur, c.next, nil
	c.prevExpiry = now.Add(PrevGrace)
	return true
}

// Seal encrypts a message under the key set of the given epoch (current or
// next) and returns the datagrams to send.
func (c *Channel) Seal(epoch uint64, typ byte, body []byte) ([][]byte, error) {
	ks := c.byEpoch(epoch)
	if ks == nil || ks == c.prev {
		return nil, ErrNoKeys
	}
	return ks.seal(typ, body)
}

// SealCurrent is Seal under the current epoch.
func (c *Channel) SealCurrent(typ byte, body []byte) ([][]byte, error) {
	return c.cur.seal(typ, body)
}

func (c *Channel) byEpoch(e uint64) *KeySet {
	for _, ks := range []*KeySet{c.cur, c.next, c.prev} {
		if ks != nil && ks.epoch == e {
			return ks
		}
	}
	return nil
}

// bySlot selects the key set whose low 16 epoch bits match the header.
func (c *Channel) bySlot(e16 uint16) *KeySet {
	for _, ks := range []*KeySet{c.cur, c.next, c.prev} {
		if ks != nil && uint16(ks.epoch) == e16 {
			return ks
		}
	}
	return nil
}

// Open authenticates one received datagram. It returns complete=false (and
// no error) for a fragment of a message that is not complete yet.
func (c *Channel) Open(d []byte, now time.Time) (m Message, complete bool, err error) {
	c.expire(now)
	h, err := ParseHeader(d)
	if err != nil {
		return Message{}, false, err
	}
	ks := c.bySlot(h.Epoch16)
	if ks == nil {
		return Message{}, false, ErrUnknownEpoch
	}
	pt, newest, err := ks.open(h, d)
	if err != nil {
		return Message{}, false, err
	}
	m = Message{Type: h.Type, Epoch: ks.epoch, Newest: newest, Counter: h.Counter}
	if h.Flags&FlagFrag == 0 {
		if err := CheckBodySize(h.Type, pt); err != nil {
			return Message{}, false, err
		}
		m.Body = pt
		return m, true, nil
	}
	body, done, err := c.reassemble(ks.epoch, h.Type, pt, now)
	if err != nil || !done {
		return Message{}, false, err
	}
	if err := CheckBodySize(h.Type, body); err != nil {
		return Message{}, false, err
	}
	m.Body = body
	return m, true, nil
}

func (c *Channel) expire(now time.Time) {
	if c.prev != nil && now.After(c.prevExpiry) {
		c.prev.erase()
		c.prev = nil
	}
	kept := c.reasm[:0]
	for _, r := range c.reasm {
		if now.Sub(r.start) <= ReassemblyTimeout {
			kept = append(kept, r)
		}
	}
	clear(c.reasm[len(kept):])
	c.reasm = kept
}

// Close erases every key set.
func (c *Channel) Close() {
	for _, ks := range []*KeySet{c.prev, c.cur, c.next} {
		if ks != nil {
			ks.erase()
		}
	}
	c.prev, c.next = nil, nil
	c.reasm = nil
}

type reassembly struct {
	epoch uint64
	typ   byte
	id    uint32
	count int
	got   int
	parts [MaxFrags][]byte
	start time.Time
}

// reassemble adds one authenticated fragment. Fragments are buffered only
// after they authenticate, so nobody without the keys can make us allocate.
func (c *Channel) reassemble(epoch uint64, typ byte, pt []byte, now time.Time) ([]byte, bool, error) {
	if len(pt) < FragHeaderSize {
		return nil, false, ErrMalformed
	}
	id := binary.LittleEndian.Uint32(pt[0:4])
	idx, count := int(pt[4]), int(pt[5])
	if count < 1 || count > MaxFrags || idx >= count {
		return nil, false, ErrMalformed
	}
	payload := pt[FragHeaderSize:]
	if count == 1 {
		return payload, true, nil
	}
	var r *reassembly
	for _, x := range c.reasm {
		if x.epoch == epoch && x.typ == typ && x.id == id {
			r = x
			break
		}
	}
	if r == nil {
		if len(c.reasm) >= maxReassemblies {
			c.reasm = c.reasm[1:] // evict the oldest
		}
		r = &reassembly{epoch: epoch, typ: typ, id: id, count: count, start: now}
		c.reasm = append(c.reasm, r)
	}
	if r.count != count {
		c.drop(r)
		return nil, false, ErrMalformed
	}
	if r.parts[idx] != nil {
		return nil, false, nil // duplicate fragment
	}
	r.parts[idx] = payload
	r.got++
	if r.got < r.count {
		return nil, false, nil
	}
	size := 0
	for i := 0; i < r.count; i++ {
		size += len(r.parts[i])
	}
	if size > maxReassembledSize {
		c.drop(r)
		return nil, false, ErrTooLarge
	}
	body := make([]byte, 0, size)
	for i := 0; i < r.count; i++ {
		body = append(body, r.parts[i]...)
	}
	c.drop(r)
	return body, true, nil
}

func (c *Channel) drop(r *reassembly) {
	for i, x := range c.reasm {
		if x == r {
			c.reasm = append(c.reasm[:i], c.reasm[i+1:]...)
			return
		}
	}
}
