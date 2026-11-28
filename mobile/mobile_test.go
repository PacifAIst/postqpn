// SPDX-License-Identifier: MIT

package mobile

import (
	"strings"
	"sync"
	"testing"

	"github.com/PacifAIst/postqpn/internal/ui"
)

type fakeListener struct {
	mu    sync.Mutex
	lines []string
	reply string
	code  int
	text  string
	done  bool
}

func (f *fakeListener) Line(s string)  { f.mu.Lock(); f.lines = append(f.lines, s); f.mu.Unlock() }
func (f *fakeListener) Reply(s string) { f.mu.Lock(); f.reply = s; f.mu.Unlock() }
func (f *fakeListener) Done(c int, t string) {
	f.mu.Lock()
	f.code, f.text, f.done = c, t, true
	f.mu.Unlock()
}

// TestLineWriter: output becomes one call per line, and the reply code is
// spotted wherever it appears in a line.
func TestLineWriter(t *testing.T) {
	f := &fakeListener{}
	w := &lineWriter{l: f}
	w.Write([]byte("✔ Invite decrypted.\r\n  PQR1-abc_DEF-123\n"))
	w.Write([]byte("partial"))
	w.flush()
	if len(f.lines) != 3 || f.lines[0] != "✔ Invite decrypted." || f.lines[2] != "partial" || f.reply != "PQR1-abc_DEF-123" {
		t.Fatalf("lines %q, reply %q", f.lines, f.reply)
	}
}

// TestJoinBadCode: a malformed code ends at once with the command line's
// bad-code exit code and its plain-English message, and no reply code.
func TestJoinBadCode(t *testing.T) {
	f := &fakeListener{}
	Join("PQN1-not-a-code", f)
	if !f.done || f.code != int(ui.CodeBadCode) || f.reply != "" || !strings.Contains(strings.ToLower(f.text), "code") {
		t.Fatalf("done %v, code %d, text %q, reply %q", f.done, f.code, f.text, f.reply)
	}
}
