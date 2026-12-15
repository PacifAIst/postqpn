// SPDX-License-Identifier: MIT

// Package daemon is `postqpn daemon` and its client (docs/PHASE4.md item
// B). The daemon holds sessions and tunnels; the unprivileged CLI talks to
// it over the local control socket (internal/control) with newline-
// delimited JSON.
//
// Properties that must hold (owner, 2026-11-26): the daemon never touches
// files (the API carries no paths; requests are decoded strictly), keys
// stay in the daemon's memory, the socket is local only, a missing daemon
// fails at once with one line, and several clients may talk to one daemon.
package daemon

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"io"
)

// Request is one line from the CLI. The first line of a connection names
// the operation; during an invite or join the CLI may send more lines
// ("line", "eof", "written", "cancel").
type Request struct {
	Op     string      `json:"op"`               // invite, join, status, down; then line, eof, written, cancel
	ASCII  bool        `json:"ascii,omitempty"`  // the CLI's console has no UTF-8
	Net    *NetOptions `json:"net,omitempty"`    // invite, join
	TTL    int         `json:"ttl,omitempty"`    // invite: lifetime in seconds
	Text   bool        `json:"text,omitempty"`   // invite: print a PQN1 code instead of a file
	Folder string      `json:"folder,omitempty"` // invite: the web folder URL for the printed link (a URL, never a path)
	Frame  []byte      `json:"frame,omitempty"`  // join: the invite frame the CLI loaded
	Secret []byte      `json:"secret,omitempty"` // join: the pairing secret (32 bytes)
	Line   string      `json:"line,omitempty"`   // line: one line the user typed (the reply code)
	Err    string      `json:"err,omitempty"`    // written: why the CLI could not write the invite file
}

// NetOptions are the invite/join flags that reach the daemon.
type NetOptions struct {
	STUN      []string `json:"stun,omitempty"` // empty: no STUN
	NoLAN     bool     `json:"no_lan,omitempty"`
	Port      uint16   `json:"port,omitempty"`
	NoTunnel  bool     `json:"no_tunnel,omitempty"`
	Overlay   string   `json:"overlay,omitempty"`
	NoPortMap bool     `json:"no_port_mapping,omitempty"`
	Relay     string   `json:"relay,omitempty"`         // invite --relay, resolved by the CLI to ip:port
	RelayKey  []byte   `json:"relay_key,omitempty"`     // the key the CLI read from --relay-key-file (the daemon reads no files)
	OfferExit bool     `json:"offer_exit,omitempty"`    // --offer-exit (Linux; the CLI printed the warning)
	WantExit  bool     `json:"exit_via_peer,omitempty"` // --exit-via-peer
	NoQR      bool     `json:"no_qr,omitempty"`         // invite --no-qr (absent: draw the QR code)
}

// Event is one line from the daemon.
type Event struct {
	Ev    string   `json:"ev"`              // out, file, detached, problem, done, status, down
	Text  string   `json:"text,omitempty"`  // out: text exactly as the CLI would print it
	Name  string   `json:"name,omitempty"`  // file: the invite file's name
	Frame []byte   `json:"frame,omitempty"` // file: its bytes, for the CLI to write
	What  string   `json:"what,omitempty"`  // problem
	Do    string   `json:"do,omitempty"`    // problem
	Code  int      `json:"code,omitempty"`  // problem: the exit code
	Texts []string `json:"texts,omitempty"` // status: one text per session
	Count int      `json:"count,omitempty"` // down: sessions stopped
}

// maxLine bounds one protocol line (an invite frame in base64 is under 1 KB).
const maxLine = 64 << 10

var errLineTooLong = errors.New("daemon: line too long")

// readLine reads one newline-terminated line of at most maxLine bytes.
func readLine(r *bufio.Reader) ([]byte, error) {
	var buf []byte
	for {
		part, err := r.ReadSlice('\n')
		buf = append(buf, part...)
		if len(buf) > maxLine {
			return nil, errLineTooLong
		}
		if err == bufio.ErrBufferFull {
			continue
		}
		if err != nil {
			if err == io.EOF && len(buf) > 0 {
				return nil, io.ErrUnexpectedEOF
			}
			return nil, err
		}
		return buf, nil
	}
}

// decodeStrict decodes one line, refusing unknown fields: nothing that is
// not in the API (a file path, say) can be smuggled in.
func decodeStrict(line []byte, v any) error {
	d := json.NewDecoder(bytes.NewReader(line))
	d.DisallowUnknownFields()
	if err := d.Decode(v); err != nil {
		return err
	}
	if d.More() {
		return errors.New("daemon: trailing data")
	}
	return nil
}
