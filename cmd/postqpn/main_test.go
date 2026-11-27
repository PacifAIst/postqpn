// SPDX-License-Identifier: MIT

package main

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/PacifAIst/postqpn/internal/ui"
)

type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuffer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

func waitFor(t *testing.T, buf *syncBuffer, re *regexp.Regexp) string {
	t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		if m := re.FindString(buf.String()); m != "" {
			return m
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %v in:\n%s", re, buf.String())
	return ""
}

var (
	reInvite = regexp.MustCompile(`PQN1-[A-Za-z0-9_-]+\.[A-Z2-7]{52}`)
	reReply  = regexp.MustCompile(`PQR1-[A-Za-z0-9_-]{360}`)
	reLink   = regexp.MustCompile(`http://127\.0\.0\.1:\d+/pq/invite-[a-z2-7]{10}\.pqn#k=[A-Z2-7]{52}`)
	reSafety = regexp.MustCompile(`Safety number: (\d{3} \d{3})`)
)

var loopbackArgs = []string{"--loopback", "--no-stun", "--no-tunnel", "--exit-after-pings", "3"}

// TestLiveRealAddresses pairs two sessions on this machine without the
// loopback shortcut: real STUN servers, real interface addresses. Opt-in,
// because it needs the Internet: POSTQPN_LIVE=1 go test ./cmd/postqpn -run Live -v
func TestLiveRealAddresses(t *testing.T) {
	if os.Getenv("POSTQPN_LIVE") != "1" {
		t.Skip("set POSTQPN_LIVE=1 to run against real STUN servers and interfaces")
	}
	isolateStatusDir(t)
	a, b, ca, cb := pairProcesses(t, []string{"--no-tunnel", "--exit-after-pings", "3"}, []string{"--text"}, func(s string) string { return s })
	checkPair(t, a, b, ca, cb)
	t.Logf("path chosen: %s", regexp.MustCompile(`Direct path found \(([^)]+)\)`).FindStringSubmatch(a)[1])
	t.Logf("network verdict: %s", regexp.MustCompile(`(?m)^. (Your (?:network|device).*)$`).FindStringSubmatch(a)[1])
}

// isolateStatusDir points the status sockets at a fresh directory with a
// short path (Unix socket paths are limited to about 104 bytes, and
// t.TempDir() is too long on macOS).
func isolateStatusDir(t *testing.T) {
	d, err := os.MkdirTemp("", "pqc")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(d) })
	t.Setenv("XDG_RUNTIME_DIR", d)
	t.Setenv("LOCALAPPDATA", d)
}

// pairProcesses runs the inviter and the joiner like two terminals would,
// carrying the codes between them, and returns both outputs and exit codes.
// pasteReply, if given, turns the reply code into what is typed into the
// inviter (by default: a stray line, then the code wrapped over two lines).
func pairProcesses(t *testing.T, common, inviteArgs []string, joinArg func(inviterOut string) string, pasteReply ...func(reply string) string) (string, string, ui.Code, ui.Code) {
	t.Helper()
	inR, inW := io.Pipe()
	var outA, outB, errA, errB syncBuffer
	codeA, codeB := make(chan ui.Code, 1), make(chan ui.Code, 1)
	go func() { codeA <- run(append(append([]string{"invite"}, common...), inviteArgs...), inR, &outA, &errA) }()

	link := joinArg(waitFor(t, &outA, regexp.MustCompile(`(PQN1-[A-Za-z0-9_-]+\.[A-Z2-7]{52}|http://127\.0\.0\.1:\d+/pq/invite-[a-z2-7]{10}\.pqn#k=[A-Z2-7]{52})`)))
	go func() {
		codeB <- run(append(append([]string{"join"}, common...), link), strings.NewReader(""), &outB, &errB)
	}()

	reply := waitFor(t, &outB, reReply)
	// Paste the reply code the way a chat app might deliver it: wrapped.
	paste := "hello?\n" + reply[:100] + "\n" + reply[100:] + "\n"
	if len(pasteReply) > 0 {
		paste = pasteReply[0](reply)
	}
	io.WriteString(inW, paste)

	waitFor(t, &outA, regexp.MustCompile(`Post-quantum key established`))
	var st bytes.Buffer
	if c := run([]string{"status"}, nil, &st, io.Discard); c != 0 || !strings.Contains(st.String(), "State:") {
		t.Errorf("postqpn status while connected (code %d):\n%s", c, st.String())
	}

	var ca, cb ui.Code
	select {
	case ca = <-codeA:
	case <-time.After(30 * time.Second):
		t.Fatalf("inviter did not finish:\n%s\n%s", outA.String(), errA.String())
	}
	select {
	case cb = <-codeB:
	case <-time.After(10 * time.Second):
		t.Fatalf("joiner did not finish:\n%s\n%s", outB.String(), errB.String())
	}
	inW.Close()
	return outA.String() + errA.String(), outB.String() + errB.String(), ca, cb
}

func checkPair(t *testing.T, a, b string, ca, cb ui.Code) {
	t.Helper()
	ok := func(c ui.Code) bool { return c == ui.CodeOK || c == ui.CodePeerClosed }
	if !ok(ca) || !ok(cb) || (ca != 0 && cb != 0) {
		t.Fatalf("exit codes %d and %d\n--- inviter\n%s\n--- joiner\n%s", ca, cb, a, b)
	}
	for _, out := range []string{a, b} {
		for _, want := range []string{"Direct path found", "Waiting for post-quantum key exchange", "Post-quantum key established", "Encrypted ping"} {
			if !strings.Contains(out, want) {
				t.Fatalf("missing %q in:\n%s", want, out)
			}
		}
	}
	sa, sb := reSafety.FindStringSubmatch(a), reSafety.FindStringSubmatch(b)
	if sa == nil || sb == nil || sa[1] != sb[1] {
		t.Fatalf("safety numbers differ: %v %v", sa, sb)
	}
	if !strings.Contains(a, "That does not look like a reply code") {
		t.Fatal("garbage before the reply code was not explained")
	}
}

func TestInviteJoinText(t *testing.T) {
	isolateStatusDir(t)
	a, b, ca, cb := pairProcesses(t, loopbackArgs, []string{"--text"}, func(s string) string {
		if !reInvite.MatchString(s) {
			t.Fatalf("not a text invite: %q", s)
		}
		return s
	})
	checkPair(t, a, b, ca, cb)
}

// TestInviteJoinMessengerCodes: owner test T3. Codes sent through a
// messenger as code arrive with ``` around them: the invite on the join
// command line, and the reply pasted into the inviter, here wrapped over
// two lines. A complete but damaged reply is reported at once (it used to
// make the inviter wait silently), and the good paste after it still pairs.
func TestInviteJoinMessengerCodes(t *testing.T) {
	isolateStatusDir(t)
	a, b, ca, cb := pairProcesses(t, loopbackArgs, []string{"--text"}, func(s string) string {
		return "```" + s + "```"
	}, func(reply string) string {
		damaged := reply[:100] + "!" + reply[101:]
		return "hello?\n" + damaged + "\n```" + reply[:100] + "\n" + reply[100:] + "```\n"
	})
	checkPair(t, a, b, ca, cb)
	if !strings.Contains(a, "That reply code could not be read") {
		t.Fatalf("the damaged reply code was not reported:\n%s", a)
	}
}

func TestInviteJoinFileOverHTTP(t *testing.T) {
	isolateStatusDir(t)
	dir := t.TempDir()
	var sawFragment bool
	fs := http.StripPrefix("/pq/", http.FileServer(http.Dir(dir)))
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sawFragment = sawFragment || strings.Contains(r.RequestURI, "#") || strings.Contains(r.RequestURI, "k=")
		fs.ServeHTTP(w, r)
	}))
	defer srv.Close()
	a, b, ca, cb := pairProcesses(t, loopbackArgs, []string{"--url", srv.URL + "/pq/", "--dir", dir}, func(s string) string {
		if !reLink.MatchString(s) {
			t.Fatalf("not a link: %q", s)
		}
		return s
	})
	checkPair(t, a, b, ca, cb)
	if sawFragment {
		t.Fatal("the secret fragment reached the web server")
	}
	files, _ := filepath.Glob(filepath.Join(dir, "invite-*.pqn"))
	if len(files) != 1 {
		t.Fatalf("invite files: %v", files)
	}
	if b, _ := os.ReadFile(files[0]); len(b) != 558 {
		t.Fatalf("invite file is %d bytes", len(b))
	}
}

func TestUsageErrors(t *testing.T) {
	for _, args := range [][]string{
		{"nope"}, {"join"}, {"join", "a", "b"}, {"invite", "--expires", "2h"},
		{"invite", "--text", "--url", "https://x/"}, {"invite", "--stun", "x:1", "--no-stun"},
		{"invite", "--overlay", "10.0.0.1/24"}, {"invite", "--overlay", "fd00::/64"}, {"join", "--overlay", "10.9.0.0/31", "x"},
		{"invite", "--overlay", "10.9.0.0/24", "--no-tunnel"},
	} {
		var out bytes.Buffer
		if c := run(args, strings.NewReader(""), io.Discard, &out); c != ui.CodeUsage || !strings.Contains(out.String(), "What you can do") {
			t.Errorf("%v: code %d, output %q", args, c, out.String())
		}
	}
	var out bytes.Buffer
	if c := run([]string{"join", "--no-stun", "PQR1-abc"}, nil, io.Discard, &out); c != ui.CodeBadCode {
		t.Errorf("reply code given to join: %d %s", c, out.String())
	}
}

// TestNoTunnelTestBuild: the dist/phase2 binaries (-X main.testBuild=no-tunnel)
// say so in their version line and refuse --overlay.
func TestNoTunnelTestBuild(t *testing.T) {
	old := testBuild
	testBuild = "no-tunnel"
	defer func() { testBuild = old }()
	var out bytes.Buffer
	if c := run([]string{"version"}, nil, &out, io.Discard); c != ui.CodeOK || !strings.Contains(out.String(), "test build without the tunnel") {
		t.Fatalf("version: %d %q", c, out.String())
	}
	out.Reset()
	if c := run([]string{"invite", "--text", "--overlay", "10.123.0.0/24"}, strings.NewReader(""), io.Discard, &out); c != ui.CodeUsage || !strings.Contains(out.String(), "test build has no tunnel") {
		t.Fatalf("--overlay: %d %q", c, out.String())
	}
	f := netFlags{}
	o, err := f.options(ui.NewPrinter(io.Discard))
	if err != nil || !o.NoTunnel {
		t.Fatalf("test build did not force --no-tunnel: %v %+v", err, o.NoTunnel)
	}
}

// TestDownCommand: `postqpn down` stops a running session through the local
// socket; both sides end.
func TestDownCommand(t *testing.T) {
	isolateStatusDir(t)
	inR, inW := io.Pipe()
	defer inW.Close()
	var outA, outB syncBuffer
	codeA, codeB := make(chan ui.Code, 1), make(chan ui.Code, 1)
	args := []string{"--loopback", "--no-stun", "--no-tunnel"}
	go func() { codeA <- run(append([]string{"invite", "--text"}, args...), inR, &outA, &outA) }()
	code := waitFor(t, &outA, reInvite)
	go func() {
		codeB <- run(append(append([]string{"join"}, args...), code), strings.NewReader(""), &outB, &outB)
	}()
	io.WriteString(inW, waitFor(t, &outB, reReply)+"\n")
	waitFor(t, &outA, regexp.MustCompile(`Post-quantum key established`))
	waitFor(t, &outB, regexp.MustCompile(`Post-quantum key established`))
	// status --report (docs/OWNER_TASKS.md T3/T4): the redacted file has the
	// status fields.
	rep := filepath.Join(t.TempDir(), "status.txt")
	var st bytes.Buffer
	if c := run([]string{"status", "--report", rep}, nil, &st, io.Discard); c != 0 {
		t.Fatalf("status --report: code %d, %q", c, st.String())
	}
	if b, err := os.ReadFile(rep); err != nil || !strings.Contains(string(b), "Post-quantum:   epoch") || !strings.Contains(string(b), "Command: postqpn status") {
		t.Fatalf("status report: %v\n%s", err, b)
	}
	var d bytes.Buffer
	if c := run([]string{"down"}, nil, &d, io.Discard); c != 0 || !strings.Contains(d.String(), "Stopped the session in process") {
		t.Fatalf("down: code %d, %q", c, d.String())
	}
	for _, ch := range []chan ui.Code{codeA, codeB} {
		select {
		case c := <-ch:
			if c != ui.CodeOK && c != ui.CodePeerClosed {
				t.Fatalf("exit code %d", c)
			}
		case <-time.After(10 * time.Second):
			t.Fatalf("a session did not end after postqpn down\n%s\n%s", outA.String(), outB.String())
		}
	}
	// Nothing runs any more, and there is no daemon: one plain-English line,
	// exit code 12.
	t.Setenv("POSTQPN_CONTROL", noDaemonEndpoint(t))
	var none bytes.Buffer
	if c := run([]string{"down"}, nil, io.Discard, &none); c != ui.CodeDaemon || !strings.Contains(none.String(), "daemon isn't running") {
		t.Fatalf("second down: exit %d, %q", c, none.String())
	}
}

// TestReportFileIsRedacted: --report writes the whole transcript, including
// the final problem and exit code, without codes or secrets.
func TestReportFileIsRedacted(t *testing.T) {
	isolateStatusDir(t)
	dir := t.TempDir()
	rep := filepath.Join(dir, "report.txt")
	var out bytes.Buffer
	code := run([]string{"invite", "--text", "--loopback", "--no-stun", "--no-tunnel", "--expires", "1m", "--report", rep},
		strings.NewReader(""), &out, &out)
	if code != ui.CodeUsage { // stdin closes at once: "input closed" (usage)
		t.Fatalf("code %d\n%s", code, out.String())
	}
	b, err := os.ReadFile(rep)
	if err != nil {
		t.Fatal(err)
	}
	r := string(b)
	inv := reInvite.FindString(out.String())
	if inv == "" || strings.Contains(r, inv[5:40]) || !strings.Contains(r, "PQN1-[redacted invite code]") {
		t.Fatalf("invite code not redacted:\n%s", r)
	}
	for _, want := range []string{"Version: postqpn", "Command: postqpn invite", "(exit code 2)", "(report ends)"} {
		if !strings.Contains(r, want) {
			t.Fatalf("report lacks %q:\n%s", want, r)
		}
	}
}
