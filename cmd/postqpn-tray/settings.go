// SPDX-License-Identifier: MIT

package main

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// Settings are the panel's switches, kept next to the remembered servers
// (tray-settings.json) so that a start with Windows connects the same way.
// "Start with Windows" is not stored here: the scheduled task is the truth.
type Settings struct {
	UseVPN     bool `json:"use_vpn"`
	Remember   bool `json:"remember"`
	KillSwitch bool `json:"kill_switch"`
}

// DefaultSettings: every switch on, as the Android app starts.
func DefaultSettings() Settings { return Settings{UseVPN: true, Remember: true, KillSwitch: true} }

// LoadSettings reads the file; missing or damaged, the defaults.
func LoadSettings(path string) Settings {
	s := DefaultSettings()
	if b, err := os.ReadFile(path); err == nil {
		var read Settings
		if json.Unmarshal(b, &read) == nil {
			s = read
		}
	}
	return s
}

// Save writes the file through a temporary one.
func (s Settings) Save(path string) error {
	b, err := json.Marshal(s)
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
