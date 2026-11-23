// SPDX-License-Identifier: AGPL-3.0-only

package ctrl

// Window is a sliding anti-replay window of WindowSize packets, in the style
// of RFC 6479: a ring of 64-bit blocks with one spare block, so moving the
// window forward clears whole blocks instead of shifting bits.
type Window struct {
	last uint64 // highest counter accepted so far
	any  bool   // whether anything was accepted yet
	ring [ringBlocks]uint64
}

const (
	blockBits  = 64
	ringBlocks = 33 // 32 usable blocks + 1 spare
	// WindowSize is the number of counters behind the newest one that are
	// still accepted (docs/PROTOCOL.md section 7.3).
	WindowSize = (ringBlocks - 1) * blockBits // 2048
)

// Accept records counter c and reports whether it is new (not a replay and
// not older than the window). It must be called only after the packet's tag
// has been verified. newest reports whether c is higher than every counter
// accepted before (used for roaming, docs/PROTOCOL.md section 7.5).
func (w *Window) Accept(c uint64) (ok, newest bool) {
	if c >= CounterLimit {
		return false, false
	}
	block := c / blockBits
	if !w.any || c > w.last {
		if w.any {
			cur := w.last / blockBits
			diff := block - cur
			if diff > ringBlocks {
				diff = ringBlocks
			}
			for i := uint64(1); i <= diff; i++ {
				w.ring[(cur+i)%ringBlocks] = 0
			}
		}
		w.last = c
		w.any = true
		newest = true
	} else if w.last-c >= WindowSize {
		return false, false
	}
	idx := block % ringBlocks
	bit := uint64(1) << (c % blockBits)
	if w.ring[idx]&bit != 0 {
		return false, false
	}
	w.ring[idx] |= bit
	return true, newest
}
