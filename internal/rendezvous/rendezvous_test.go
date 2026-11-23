// SPDX-License-Identifier: AGPL-3.0-only

package rendezvous

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/PacifAIst/postqpn/internal/bundle"
)

func TestFetch(t *testing.T) {
	frame := bytes.Repeat([]byte{7}, bundle.InviteFrameSize)
	var sawFragment, sawUA bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sawFragment = sawFragment || r.URL.Fragment != "" || strings.Contains(r.RequestURI, "#")
		sawUA = r.Header.Get("User-Agent") == "postqpn/test"
		switch r.URL.Path {
		case "/pq/invite-ok.pqn":
			w.Write(frame)
		case "/pq/redirect":
			http.Redirect(w, r, "/pq/invite-ok.pqn", http.StatusFound)
		case "/pq/page":
			w.Write([]byte("<html>Welcome to my site</html>"))
		case "/pq/loop":
			http.Redirect(w, r, "/pq/loop", http.StatusFound)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	ctx := context.Background()

	got, err := Fetch(ctx, srv.URL+"/pq/invite-ok.pqn", "postqpn/test")
	if err != nil || !bytes.Equal(got, frame) || !sawUA {
		t.Fatalf("fetch: %v", err)
	}
	if _, err := Fetch(ctx, srv.URL+"/pq/redirect", "postqpn/test"); err != nil {
		t.Fatalf("one redirect: %v", err)
	}
	var fe *FetchError
	if _, err := Fetch(ctx, srv.URL+"/pq/missing.pqn", "postqpn/test"); !errors.As(err, &fe) || !strings.Contains(fe.Detail, "404") {
		t.Fatalf("404: %v", err)
	}
	if _, err := Fetch(ctx, srv.URL+"/pq/page", "postqpn/test"); !errors.As(err, &fe) || !strings.Contains(fe.Detail, "web page") {
		t.Fatalf("web page: %v", err)
	}
	if _, err := Fetch(ctx, srv.URL+"/pq/loop", "postqpn/test"); err == nil {
		t.Fatal("redirect loop accepted")
	}
	if _, err := Fetch(ctx, srv.URL+"/pq/invite-ok.pqn#k=SECRET", "postqpn/test"); err == nil {
		t.Fatal("a URL with a fragment must be refused")
	}
	if sawFragment {
		t.Fatal("a fragment reached the server")
	}
	if _, err := Fetch(ctx, "ftp://example.com/x", "postqpn/test"); !errors.As(err, &fe) {
		t.Fatal("ftp accepted")
	}
}

func TestWriteInvite(t *testing.T) {
	dir := t.TempDir()
	p, err := WriteInvite(dir, "invite-abc.pqn", []byte{1, 2, 3})
	if err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(p); !bytes.Equal(b, []byte{1, 2, 3}) {
		t.Fatal("content")
	}
	if _, err := WriteInvite(dir, "invite-abc.pqn", []byte{4}); err == nil {
		t.Fatal("overwrote an existing file")
	}
	if _, err := WriteInvite(dir, filepath.Join("..", "x.pqn"), []byte{4}); err == nil {
		t.Fatal("path traversal accepted")
	}
}
