// SPDX-License-Identifier: MIT

package mobile

import (
	"errors"
	"os"
	"testing"
	"time"

	"golang.zx2c4.com/wireguard/tun"
)

// fakeTUN is the "real" device Android would hand over.
type fakeTUN struct {
	in     chan []byte
	events chan tun.Event
	wrote  int
}

func (f *fakeTUN) File() *os.File { return nil }
func (f *fakeTUN) Read(bufs [][]byte, sizes []int, offset int) (int, error) {
	p, ok := <-f.in
	if !ok {
		return 0, os.ErrClosed
	}
	sizes[0] = copy(bufs[0][offset:], p)
	return 1, nil
}
func (f *fakeTUN) Write(bufs [][]byte, offset int) (int, error) {
	f.wrote += len(bufs)
	return len(bufs), nil
}
func (f *fakeTUN) MTU() (int, error)        { return 1280, nil }
func (f *fakeTUN) Name() (string, error)    { return "tun0", nil }
func (f *fakeTUN) Events() <-chan tun.Event { return f.events }
func (f *fakeTUN) Close() error             { close(f.in); close(f.events); return nil }
func (f *fakeTUN) BatchSize() int           { return 1 }

// TestDeferredTUN: before Android hands over the interface, writes are
// dropped and reads wait; afterwards both go to the real device, its events
// come through, and Close closes it.
func TestDeferredTUN(t *testing.T) {
	d := newDeferredTUN()
	if n, err := d.Write([][]byte{make([]byte, 20)}, 0); n != 1 || err != nil {
		t.Fatalf("write before the interface: %d %v", n, err)
	}
	got := make(chan int, 1)
	go func() {
		bufs, sizes := [][]byte{make([]byte, 64)}, []int{0}
		d.Read(bufs, sizes, 0)
		got <- sizes[0]
	}()
	select {
	case <-got:
		t.Fatal("read returned before the interface existed")
	case <-time.After(50 * time.Millisecond):
	}
	f := &fakeTUN{in: make(chan []byte, 1), events: make(chan tun.Event, 1)}
	f.events <- tun.EventUp
	d.set(f)
	f.in <- []byte("packet")
	if n := <-got; n != 6 {
		t.Fatalf("read %d bytes", n)
	}
	if e := <-d.Events(); e != tun.EventUp {
		t.Fatalf("event %v", e)
	}
	d.Write([][]byte{make([]byte, 20)}, 0)
	if f.wrote != 1 {
		t.Fatalf("writes reaching the device: %d", f.wrote)
	}
	d.Close()
	if _, err := d.Read([][]byte{make([]byte, 8)}, []int{0}, 0); !errors.Is(err, os.ErrClosed) {
		t.Fatalf("read after Close: %v", err)
	}
}

// TestDeferredTUNCloseUnblocks: closing before Android hands over the
// interface releases a waiting read (the session ended early).
func TestDeferredTUNCloseUnblocks(t *testing.T) {
	d := newDeferredTUN()
	done := make(chan error, 1)
	go func() {
		_, err := d.Read([][]byte{make([]byte, 8)}, []int{0}, 0)
		done <- err
	}()
	d.Close()
	select {
	case err := <-done:
		if !errors.Is(err, os.ErrClosed) {
			t.Fatalf("read: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Close did not release the read")
	}
}

// TestDeferredTUNEventsEnd: closing the device closes its event channel,
// with and without a real interface. WireGuard's event worker runs until
// then; it used to stay behind, with its device, after every reconnect.
func TestDeferredTUNEventsEnd(t *testing.T) {
	for _, established := range []bool{false, true} {
		d := newDeferredTUN()
		if established {
			d.set(&fakeTUN{in: make(chan []byte, 1), events: make(chan tun.Event, 1)})
		}
		d.Close()
		select {
		case _, open := <-d.Events():
			if open {
				t.Fatal("unexpected event")
			}
		case <-time.After(2 * time.Second):
			t.Fatalf("established %v: the event channel stays open after Close", established)
		}
	}
}
