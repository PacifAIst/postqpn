// SPDX-License-Identifier: AGPL-3.0-only

package rendezvous

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"time"

	"github.com/PacifAIst/postqpn/internal/bundle"
)

// Limits for fetching an invite (docs/PROTOCOL.md section 5.8).
const (
	FetchTimeout = 10 * time.Second
	MaxRedirects = 3
	maxBody      = 4096
)

// FetchError explains a failed download in words a user can act on. It
// carries the host name only, never the link's #k= fragment.
type FetchError struct {
	Host   string
	Detail string
}

func (e *FetchError) Error() string {
	return fmt.Sprintf("fetching invite from %s: %s", e.Host, e.Detail)
}

// Fetch downloads an invite file. The URL must already have its fragment
// removed (bundle.ParseLink does that); Fetch refuses one that still has it.
func Fetch(ctx context.Context, rawURL, userAgent string) ([]byte, error) {
	u, err := url.Parse(rawURL)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
		return nil, &FetchError{Host: "?", Detail: "not an http(s) link"}
	}
	if u.Fragment != "" || u.RawFragment != "" {
		return nil, errors.New("rendezvous: refusing to fetch a URL that still carries its fragment")
	}
	host := u.Hostname()
	client := &http.Client{
		Timeout:   FetchTimeout,
		Transport: http.DefaultTransport.(*http.Transport).Clone(),
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) > MaxRedirects {
				return errors.New("too many redirects")
			}
			if req.URL.Scheme != "https" && req.URL.Scheme != "http" {
				return errors.New("redirect to a non-http link")
			}
			return nil
		},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, &FetchError{Host: host, Detail: "bad link"}
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Cache-Control", "no-cache")
	resp, err := client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, &FetchError{Host: host, Detail: "could not connect or the server did not answer in time"}
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		detail := fmt.Sprintf("the server answered HTTP %d %s", resp.StatusCode, http.StatusText(resp.StatusCode))
		if resp.StatusCode == http.StatusNotFound {
			detail += ": the file is not there (already deleted, not uploaded yet, or a typo in the link)"
		}
		return nil, &FetchError{Host: host, Detail: detail}
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBody+1))
	if err != nil {
		return nil, &FetchError{Host: host, Detail: "the download was interrupted"}
	}
	if len(body) != bundle.InviteFrameSize {
		return nil, &FetchError{Host: host, Detail: fmt.Sprintf("got %d bytes, but an invite file is exactly %d bytes (is that a web page instead of the file?)", len(body), bundle.InviteFrameSize)}
	}
	return body, nil
}

// WriteInvite writes the invite frame to dir/name, refusing to overwrite.
// The file holds only ciphertext.
func WriteInvite(dir, name string, frame []byte) (string, error) {
	if filepath.Base(name) != name {
		return "", errors.New("rendezvous: bad file name")
	}
	p := filepath.Join(dir, name)
	f, err := os.OpenFile(p, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return "", err
	}
	if _, err := f.Write(frame); err != nil {
		f.Close()
		os.Remove(p)
		return "", err
	}
	return p, f.Close()
}
