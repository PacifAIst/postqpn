// SPDX-License-Identifier: AGPL-3.0-only

package bundle

import (
	"crypto/subtle"
	"encoding/base32"
	"encoding/base64"
	"io"
	"net/url"
	"strings"
	"unicode"
)

// Text prefixes (docs/PROTOCOL.md section 5.8).
const (
	InviteTextPrefix = "PQN1-"
	ReplyTextPrefix  = "PQR1-"
	SecretTextLen    = 52
	fileNameRandLen  = 10
	linkKeyParam     = "k="
)

var (
	b32       = base32.StdEncoding.WithPadding(base32.NoPadding)
	b64       = base64.RawURLEncoding.Strict()
	b32Lower  = base32.NewEncoding("abcdefghijklmnopqrstuvwxyz234567").WithPadding(base32.NoPadding)
	maxCodeIn = 4096 // longest text we even try to parse
)

func equalConstantTime(a, b []byte) bool { return subtle.ConstantTimeCompare(a, b) == 1 }

// stripSpace removes every whitespace character: chat apps wrap long codes.
func stripSpace(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return -1
		}
		return r
	}, s)
}

// EncodeSecret prints the pairing secret as 52 upper-case base32 characters.
func EncodeSecret(s *[32]byte) string { return b32.EncodeToString(s[:]) }

// ParseSecret accepts the 52-character base32 secret in any letter case.
func ParseSecret(s string) ([32]byte, error) {
	var out [32]byte
	s = strings.ToUpper(stripSpace(s))
	if len(s) != SecretTextLen {
		return out, ErrFormat
	}
	b, err := b32.DecodeString(s)
	if err != nil || len(b) != 32 {
		return out, ErrFormat
	}
	copy(out[:], b)
	clear(b)
	return out, nil
}

// InviteText is the self-contained text invite: PQN1-<frame>.<secret>.
func InviteText(frame []byte, s *[32]byte) string {
	return InviteTextPrefix + b64.EncodeToString(frame) + "." + EncodeSecret(s)
}

// ParseInviteText splits and decodes a text invite.
func ParseInviteText(s string) (frame []byte, secret [32]byte, err error) {
	s = stripSpace(s)
	if len(s) > maxCodeIn || !strings.HasPrefix(s, InviteTextPrefix) {
		return nil, secret, ErrFormat
	}
	body, sec, ok := strings.Cut(s[len(InviteTextPrefix):], ".")
	if !ok {
		return nil, secret, ErrFormat
	}
	frame, err = b64.DecodeString(body)
	if err != nil || len(frame) != InviteFrameSize {
		return nil, secret, ErrFormat
	}
	secret, err = ParseSecret(sec)
	return frame, secret, err
}

// ReplyText is the reply code: PQR1-<frame>.
func ReplyText(frame []byte) string { return ReplyTextPrefix + b64.EncodeToString(frame) }

// ParseReplyText decodes a reply code.
func ParseReplyText(s string) ([]byte, error) {
	s = stripSpace(s)
	if len(s) > maxCodeIn || !strings.HasPrefix(s, ReplyTextPrefix) {
		return nil, ErrFormat
	}
	frame, err := b64.DecodeString(s[len(ReplyTextPrefix):])
	if err != nil || len(frame) != ReplyFrameSize {
		return nil, ErrFormat
	}
	return frame, nil
}

// NewFileName returns "invite-" + 10 random lower-case base32 characters +
// ".pqn" (50 random bits; independent of the secret and the session ID).
func NewFileName(rand io.Reader) (string, error) {
	var r [7]byte // 56 bits, encodes to 12 characters; we keep 10
	if _, err := io.ReadFull(rand, r[:]); err != nil {
		return "", err
	}
	return "invite-" + b32Lower.EncodeToString(r[:])[:fileNameRandLen] + ".pqn", nil
}

// Link joins the folder URL the file will be uploaded to, the file name and
// the secret: https://host/pq/invite-xxxxxxxxxx.pqn#k=SECRET.
func Link(folder, fileName string, s *[32]byte) (string, error) {
	u, err := url.Parse(strings.TrimSpace(folder))
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" || u.Fragment != "" {
		return "", ErrFormat
	}
	u.RawQuery = ""
	u = u.JoinPath(fileName)
	return u.String() + "#" + linkKeyParam + EncodeSecret(s), nil
}

// IsLink reports whether s looks like an invite link (as opposed to a text
// invite).
func IsLink(s string) bool {
	s = strings.TrimSpace(s)
	return strings.HasPrefix(s, "https://") || strings.HasPrefix(s, "http://")
}

// ParseLink returns the URL to fetch (with the fragment removed) and the
// pairing secret from the #k= fragment.
func ParseLink(link string) (fetchURL string, secret [32]byte, err error) {
	link = strings.TrimSpace(link)
	if len(link) > maxCodeIn {
		return "", secret, ErrFormat
	}
	u, err := url.Parse(link)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
		return "", secret, ErrFormat
	}
	frag := u.Fragment
	if !strings.HasPrefix(frag, linkKeyParam) {
		return "", secret, ErrFormat
	}
	secret, err = ParseSecret(frag[len(linkKeyParam):])
	if err != nil {
		return "", secret, err
	}
	u.Fragment, u.RawFragment = "", ""
	return u.String(), secret, nil
}
