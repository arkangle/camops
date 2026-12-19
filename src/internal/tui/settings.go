package tui

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// settings are the choices the web UI keeps in localStorage, kept in
// $XDG_CONFIG_HOME/camops/camtui.json.
type settings struct {
	StatusRate     int  `json:"status_rate_ms"` // 0: off
	AtemRate       int  `json:"atem_rate_ms"`   // 0: off
	Confirm        bool `json:"confirm"`        // ask before store / clear
	IncludePresets bool `json:"include_presets"`
	FullPresets    bool `json:"full_presets"`
}

func settingsPath() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "camops", "camtui.json")
}

// loadSettings reads the saved settings; defaults match the web UI's.
func loadSettings() settings {
	s := settings{Confirm: true}
	if p := settingsPath(); p != "" {
		if b, err := os.ReadFile(p); err == nil {
			_ = json.Unmarshal(b, &s)
		}
	}
	return s
}

// save writes the settings; failures are ignored (they only last the session).
func (s settings) save() {
	p := settingsPath()
	if p == "" {
		return
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return
	}
	if b, err := json.MarshalIndent(s, "", "  "); err == nil {
		_ = os.WriteFile(p, append(b, '\n'), 0o644)
	}
}
