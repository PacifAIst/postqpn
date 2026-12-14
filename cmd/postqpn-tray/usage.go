// SPDX-License-Identifier: MIT

package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"time"
)

// Usage is the data that went through the tunnel today and this month, both
// directions together, as the Android app shows it. It is kept in a small
// file next to the remembered servers, so it survives restarts.
type Usage struct {
	Day        string `json:"day"` // 2006-01-02, local time
	DayBytes   uint64 `json:"day_bytes"`
	Month      string `json:"month"` // 2006-01
	MonthBytes uint64 `json:"month_bytes"`
}

// Add counts n bytes at now, starting a new day or month when it changed.
func (u *Usage) Add(n uint64, now time.Time) {
	day, month := now.Format("2006-01-02"), now.Format("2006-01")
	if u.Day != day {
		u.Day, u.DayBytes = day, 0
	}
	if u.Month != month {
		u.Month, u.MonthBytes = month, 0
	}
	u.DayBytes += n
	u.MonthBytes += n
}

// Today and ThisMonth are the totals for now's day and month.
func (u Usage) Today(now time.Time) uint64 {
	if u.Day != now.Format("2006-01-02") {
		return 0
	}
	return u.DayBytes
}

func (u Usage) ThisMonth(now time.Time) uint64 {
	if u.Month != now.Format("2006-01") {
		return 0
	}
	return u.MonthBytes
}

// LoadUsage reads the usage file; a missing or damaged file is a fresh start.
func LoadUsage(path string) Usage {
	var u Usage
	if b, err := os.ReadFile(path); err == nil {
		_ = json.Unmarshal(b, &u)
	}
	return u
}

// Save writes the usage file (through a temporary file, so a crash never
// leaves half a file).
func (u Usage) Save(path string) error {
	b, err := json.Marshal(u)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// HumanBytes prints a byte count the way the Android app does: B, kB, MB, GB.
func HumanBytes(n uint64) string {
	const k = 1000
	switch {
	case n < k:
		return itoa(n) + " B"
	case n < k*k:
		return oneDecimal(float64(n)/k) + " kB"
	case n < k*k*k:
		return oneDecimal(float64(n)/(k*k)) + " MB"
	}
	return oneDecimal(float64(n)/(k*k*k)) + " GB"
}

// HumanRate prints bytes per second as bit/s, as speed tests do.
func HumanRate(bytesPerSecond uint64) string {
	bits := float64(bytesPerSecond) * 8
	switch {
	case bits < 1000:
		return oneDecimal(bits) + " bit/s"
	case bits < 1e6:
		return oneDecimal(bits/1e3) + " kbit/s"
	case bits < 1e9:
		return oneDecimal(bits/1e6) + " Mbit/s"
	}
	return oneDecimal(bits/1e9) + " Gbit/s"
}

func oneDecimal(f float64) string {
	tenths := uint64(f*10 + 0.5)
	return itoa(tenths/10) + "." + itoa(tenths%10)
}

func itoa(n uint64) string {
	if n == 0 {
		return "0"
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}
