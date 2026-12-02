package config

import (
	gojson "github.com/goccy/go-json"
)

// UserConfig is the serialized user configuration stored on disk.
type UserConfig struct {
	Preset           string   `json:"preset"`
	Theme            string   `json:"theme"`
	Style            string   `json:"style"`
	DisabledSegments []string `json:"disabled_segments"`
	// Lines overrides the preset's layout entirely: one array of group names
	// per status line row. Without it the preset decides, which leaves no way
	// to place a group the preset's author did not think of.
	Lines [][]string `json:"lines,omitempty"`
	Debug bool       `json:"debug,omitempty"`
	// Snapshot enables mirroring the raw Claude Code statusline payload to
	// <claude dir>/statusline-snapshot.json for external tools. Off by default.
	Snapshot bool `json:"snapshot,omitempty"`
}

// Config is the resolved runtime configuration, built from a UserConfig plus a
// preset and a theme. It is read-only at render time.
type Config struct {
	Preset       string
	Theme        string
	Style        string
	Lines        [][]string              // group names per row
	Disabled     map[string]bool         // preset defaults unioned with the user's choices
	ThemeColors  map[string]SegmentColor // keyed by group name; read via ColorFor
	Separator    string                  // from theme
	SeparatorSet bool                    // true when the theme specifies a separator
	Debug        bool
	Snapshot     bool

	// NoColor is set when NO_COLOR or TERM=dumb is in force. Segments still
	// render; they simply carry no colour.
	NoColor bool

	// PresetDisabled is the preset's half of Disabled. The config TUI needs it
	// to show why a child is off, since toggling a preset-disabled child in the
	// user list would otherwise look like it did nothing.
	PresetDisabled map[string]bool

	// Problems records anything that had to be substituted while resolving —
	// an unparseable config file, a missing theme. Resolution never fails, so
	// this is the only trace of it.
	Problems []string
}

// SegmentColor is a group's colour in a theme. It accepts two JSON forms:
//   - a string, setting the foreground only: "#61afef"
//   - an object: {"fg": "#98d885", "bg": "#2d4530"}
//
// A segment that colours itself by meaning — a PR badge keyed to its review
// state — returns its colour from Render instead, since that choice depends on
// the value rather than on the theme.
type SegmentColor struct {
	Fg string `json:"fg,omitempty"`
	Bg string `json:"bg,omitempty"`
}

// IsZero reports whether the color is empty (no fg or bg set).
func (c SegmentColor) IsZero() bool {
	return c.Fg == "" && c.Bg == ""
}

func (c SegmentColor) MarshalJSON() ([]byte, error) {
	if c.Bg == "" {
		return gojson.Marshal(c.Fg)
	}
	type alias SegmentColor
	return gojson.Marshal(alias(c))
}

func (c *SegmentColor) UnmarshalJSON(data []byte) error {
	// Try string first (fg-only shorthand).
	var s string
	if err := gojson.Unmarshal(data, &s); err == nil {
		c.Fg = s
		c.Bg = ""
		return nil
	}
	type alias SegmentColor
	var a alias
	if err := gojson.Unmarshal(data, &a); err != nil {
		return err
	}
	*c = SegmentColor(a)
	return nil
}
