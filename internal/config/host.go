package config

import (
	"os"

	gojson "github.com/goccy/go-json"
)

// HostSettings holds the parts of Claude Code's own settings.json
// that change how we render. It is read once per invocation and passed along,
// rather than opened separately by each consumer.
type HostSettings struct {
	// Channel is the npm dist-tag the user's Claude Code follows, so an
	// upgrade hint compares against the release they would actually get.
	Channel string

	// Padding is statusLine.padding: extra columns Claude Code puts on each
	// side of our output, which come out of the width we may fill.
	Padding int

	// RefreshInterval is statusLine.refreshInterval in seconds, zero when
	// unset. Without it Claude Code only re-runs us on events, so anything
	// time-based — a clock, a countdown — stands still while the session is
	// idle. Knowing the value lets us say so instead of rendering a stale one.
	RefreshInterval int
}

// DefaultChannel is what an unconfigured Claude Code follows.
const DefaultChannel = "latest"

// ReadHostSettings reads Claude Code's user settings.json at settingsPath
// (claudedir.SettingsPath). Every field falls back to its default: this file
// belongs to Claude Code, and we must not fail because it holds something we
// did not expect. An empty path yields the defaults.
func ReadHostSettings(settingsPath string) HostSettings {
	hs := HostSettings{Channel: DefaultChannel}
	if settingsPath == "" {
		return hs
	}

	data, err := os.ReadFile(settingsPath)
	if err != nil {
		return hs
	}

	var settings struct {
		AutoUpdatesChannel string `json:"autoUpdatesChannel"`
		StatusLine         struct {
			// Claude Code's schema types padding as a plain number, with no
			// integer or minimum constraint, so a float or a negative value
			// reaches us intact.
			Padding         float64 `json:"padding"`
			RefreshInterval float64 `json:"refreshInterval"`
		} `json:"statusLine"`
	}
	if err := gojson.Unmarshal(data, &settings); err != nil {
		return hs
	}

	if settings.AutoUpdatesChannel != "" {
		hs.Channel = settings.AutoUpdatesChannel
	}
	if p := settings.StatusLine.Padding; p > 0 {
		hs.Padding = int(p)
	}
	// Claude Code clamps refreshInterval to a minimum of 1 second and drops
	// anything smaller, so values below that are not in force.
	if r := settings.StatusLine.RefreshInterval; r >= 1 {
		hs.RefreshInterval = int(r)
	}
	return hs
}
