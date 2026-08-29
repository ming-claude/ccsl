package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	gojson "github.com/goccy/go-json"
	"github.com/ming-claude/ccsl/internal/fsatomic"
	"github.com/ming-claude/ccsl/presets"
	"github.com/ming-claude/ccsl/themes"
)

const (
	defaultPreset  = "standard"
	defaultTheme   = "catppuccin-block"
	defaultStyle   = "nerd-font"
	configDirName  = "ccsl"
	configFileName = "config.json"
)

// PresetConfig represents the parsed content of a preset JSON file.
type PresetConfig struct {
	Lines    [][]string `json:"lines"`
	Disabled []string   `json:"disabled"`
}

// ThemeConfig represents a theme file's content.
type ThemeConfig struct {
	Variant string `json:"variant"`
	// Extends names a theme to inherit colours from. A block variant is its
	// base theme plus a background per group, so it declares only the
	// backgrounds and lets the base supply every foreground.
	Extends   string                  `json:"extends"`
	Separator *string                 `json:"separator"`
	Colors    map[string]SegmentColor `json:"colors"`
}

// maxThemeDepth bounds the inheritance chain. Themes are embedded in the
// binary, so a cycle is a build defect; the bound just stops it recursing.
const maxThemeDepth = 4

// LoadTheme loads a theme by name from the embedded FS, resolving inheritance.
func LoadTheme(name string) (*ThemeConfig, error) {
	return loadTheme(name, 0)
}

func loadTheme(name string, depth int) (*ThemeConfig, error) {
	if depth > maxThemeDepth {
		return nil, fmt.Errorf("load theme %q: inheritance chain too deep", name)
	}

	data, err := themes.FS.ReadFile(name + ".json")
	if err != nil {
		return nil, fmt.Errorf("load theme %q: %w", name, err)
	}

	var theme ThemeConfig
	if err := gojson.Unmarshal(data, &theme); err != nil {
		return nil, fmt.Errorf("load theme %q: %w", name, err)
	}
	if theme.Extends == "" {
		return &theme, nil
	}

	base, err := loadTheme(theme.Extends, depth+1)
	if err != nil {
		return nil, fmt.Errorf("load theme %q: %w", name, err)
	}

	merged := make(map[string]SegmentColor, len(base.Colors)+len(theme.Colors))
	for g, c := range base.Colors {
		merged[g] = c
	}
	for g, c := range theme.Colors {
		// An inheriting theme overrides field by field, so declaring only a
		// background keeps the base foreground rather than blanking it.
		inherited := merged[g]
		if c.Fg != "" {
			inherited.Fg = c.Fg
		}
		if c.Bg != "" {
			inherited.Bg = c.Bg
		}
		merged[g] = inherited
	}
	theme.Colors = merged
	if theme.Separator == nil {
		theme.Separator = base.Separator
	}
	return &theme, nil
}

// ListThemes returns the names of all available built-in themes.
func ListThemes() []string {
	entries, err := themes.FS.ReadDir(".")
	if err != nil {
		return nil
	}
	var names []string
	for _, e := range entries {
		name := e.Name()
		if strings.HasSuffix(name, ".json") {
			names = append(names, strings.TrimSuffix(name, ".json"))
		}
	}
	return names
}

// LoadPreset loads a preset by name from the embedded FS.
// Returns lines (group name arrays) and a default disabled list.
func LoadPreset(name string) (*PresetConfig, error) {
	filename := name + ".json"
	data, err := presets.FS.ReadFile(filename)
	if err != nil {
		return nil, fmt.Errorf("load preset %q: %w", name, err)
	}

	var pc PresetConfig
	if err := gojson.Unmarshal(data, &pc); err != nil {
		return nil, fmt.Errorf("load preset %q: %w", name, err)
	}
	return &pc, nil
}

// configDir returns the path to the CCSL config directory (~/.claude/ccsl).
func configDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("get home dir: %w", err)
	}
	return filepath.Join(home, ".claude", configDirName), nil
}

// configPath returns the full path to the user config file.
func configPath() (string, error) {
	dir, err := configDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, configFileName), nil
}

// loadUserConfig reads ~/.claude/ccsl/config.json.
//
// It never fails the caller. A missing file is the normal first-run state, and
// a hand-edited file that no longer parses must not take the status line down
// with it — the whole row would vanish at exactly the moment the user is
// looking for the mistake. Both degrade to defaults, and the reason is
// reported so Resolve can put it in the debug record.
func loadUserConfig() (*UserConfig, string) {
	path, err := configPath()
	if err != nil {
		return nil, "no home directory: " + err.Error()
	}

	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, ""
		}
		return nil, "read " + path + ": " + err.Error()
	}

	var uc UserConfig
	if err := gojson.Unmarshal(data, &uc); err != nil {
		return nil, "parse " + path + ": " + err.Error()
	}
	return &uc, ""
}

// Load resolves the runtime configuration, falling back per field rather than
// failing: every stage of the status line must be total.
func Load() *Config {
	uc, problem := loadUserConfig()
	cfg := Resolve(uc)
	if problem != "" {
		cfg.Problems = append([]string{problem}, cfg.Problems...)
	}
	return cfg
}

// LoadWithUserConfig returns both the resolved Config and the raw UserConfig
// the TUI edits and saves.
func LoadWithUserConfig() (*Config, *UserConfig) {
	uc, problem := loadUserConfig()
	if uc == nil {
		uc = &UserConfig{}
	}
	cfg := Resolve(uc)
	if problem != "" {
		cfg.Problems = append([]string{problem}, cfg.Problems...)
	}
	return cfg, uc
}

// Resolve builds a runtime Config from a UserConfig, substituting defaults for
// anything missing or unusable. It cannot fail: a status line that renders the
// default layout is useful, one that renders nothing is not. Whatever it had to
// substitute is recorded in Config.Problems for the debug log.
func Resolve(uc *UserConfig) *Config {
	if uc == nil {
		uc = &UserConfig{}
	}
	var problems []string

	presetName := uc.Preset
	if presetName == "" {
		presetName = defaultPreset
	}
	themeName := uc.Theme
	if themeName == "" {
		themeName = defaultTheme
	}
	style := uc.Style
	if style == "" {
		style = defaultStyle
	}

	preset, err := LoadPreset(presetName)
	if err != nil {
		problems = append(problems, fmt.Sprintf("preset %q not found, using %q", presetName, defaultPreset))
		presetName = defaultPreset
		preset, err = LoadPreset(defaultPreset)
		if err != nil {
			// The default preset is embedded in the binary, so this is a build
			// defect rather than a user one. Carry on with an empty layout so
			// the process still exits 0.
			problems = append(problems, "built-in default preset is unreadable: "+err.Error())
			preset = &PresetConfig{}
		}
	}

	theme, err := LoadTheme(themeName)
	if err != nil {
		problems = append(problems, fmt.Sprintf("theme %q not found, using %q", themeName, defaultTheme))
		themeName = defaultTheme
		theme, err = LoadTheme(defaultTheme)
		if err != nil {
			problems = append(problems, "built-in default theme is unreadable: "+err.Error())
			theme = &ThemeConfig{}
		}
	}

	colorLevel := DetectColorLevel()

	// Claude Code re-renders our ANSI through its own colour pipeline, which
	// downgrades RGB backgrounds when the terminal does not report truecolor.
	// A block theme then paints unusable near-black blocks, so fall back to the
	// same theme without them.
	if colorLevel < ColorLevelTruecolor && theme.Variant == "block" {
		if plain := strings.TrimSuffix(themeName, "-block"); plain != themeName {
			if nb, err := LoadTheme(plain); err == nil {
				theme = nb
				themeName = plain
			} else {
				problems = append(problems, fmt.Sprintf("theme %q has no non-block variant to downgrade to", themeName))
			}
		}
	}

	// The disabled set is the union of the preset's own defaults and the
	// user's choices; the preset half is what the TUI must show as already off.
	disabled := make(map[string]bool, len(preset.Disabled)+len(uc.DisabledSegments))
	presetDisabled := make(map[string]bool, len(preset.Disabled))
	for _, s := range preset.Disabled {
		disabled[s] = true
		presetDisabled[s] = true
	}
	for _, s := range uc.DisabledSegments {
		disabled[s] = true
	}

	// A user layout replaces the preset's entirely; presets are starting points.
	lines := preset.Lines
	if len(uc.Lines) > 0 {
		lines = uc.Lines
	}

	// NO_COLOR and TERM=dumb are honoured by dropping the palette outright.
	// Detecting the level and then emitting truecolor anyway, which is what
	// happened before, makes the detection worse than useless.
	noColor := colorLevel == ColorLevelNone

	var separator string
	var separatorSet bool
	if theme.Separator != nil {
		separator = *theme.Separator
		separatorSet = true
	}

	return &Config{
		Preset:         presetName,
		Theme:          themeName,
		Style:          style,
		Lines:          lines,
		Disabled:       disabled,
		PresetDisabled: presetDisabled,
		ThemeColors:    theme.Colors,
		Separator:      separator,
		SeparatorSet:   separatorSet,
		NoColor:        noColor,
		Debug:          uc.Debug,
		Snapshot:       uc.Snapshot,
		Problems:       problems,
	}
}

// fallbackColor is used for a group the theme says nothing about. A new group
// then renders in a plain but legible style instead of an unstyled block, and
// TestRegistryInvariants reports the gap at test time.
var fallbackColor = SegmentColor{Fg: "#b0b0b0"}

// ColorFor returns the theme's colour for a group, or a neutral default. It
// returns nothing at all when colour is switched off.
func (c *Config) ColorFor(group string) SegmentColor {
	if c.NoColor {
		return SegmentColor{}
	}
	if col, ok := c.ThemeColors[group]; ok && !col.IsZero() {
		return col
	}
	return fallbackColor
}

// Save writes the UserConfig to ~/.claude/ccsl/config.json.
func Save(uc *UserConfig) error {
	data, err := gojson.MarshalIndent(uc, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal config: %w", err)
	}
	data = append(data, '\n')

	path, err := configPath()
	if err != nil {
		return err
	}
	return fsatomic.Write(path, data, 0o644, 0o755)
}
