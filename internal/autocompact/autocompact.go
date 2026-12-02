// Package autocompact resolves the auto-compact window Claude Code enforces.
//
// The statusline payload does not carry it: context_window.context_window_size
// is always the model's full window, even when CLAUDE_CODE_AUTO_COMPACT_WINDOW,
// the autoCompactWindow setting, or Claude Code's own "auto" choice caps the
// session well below it. Resolve mirrors Claude Code's precedence so the
// context segments can measure usage against the window the session actually
// compacts at.
package autocompact

import (
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	gojson "github.com/goccy/go-json"

	"github.com/ming-claude/ccsl/internal/claudedir"
)

const (
	// EnvWindow overrides every settings file, and applies even when
	// auto-compact is disabled (Claude Code then enforces it as a hard limit).
	EnvWindow = "CLAUDE_CODE_AUTO_COMPACT_WINDOW"

	// MinWindow is the smallest window Claude Code accepts; smaller env
	// values are raised to it.
	MinWindow = 100_000

	// AutoFlag is the feature flag through which Claude Code lowers "auto"
	// on 1M-context models (2.1.334+): {"windows": {"<model>": tokens,
	// "default": tokens}}. It is cached in the global config, never written
	// to settings.
	AutoFlag = "tengu_glimmering_blanket"

	// autoFlagMin and longContext bound what Claude Code accepts from
	// AutoFlag, and which models it applies to (native 1M windows only).
	autoFlagMin = 300_000
	longContext = 1_000_000
)

// Source names the input that decided the window.
type Source string

const (
	SourceEnv      Source = "env"
	SourceSettings Source = "settings"
	// SourceAuto is the window Claude Code picks for "auto" (or unset).
	SourceAuto Source = "auto"
)

// Window is a configured auto-compact window.
type Window struct {
	Tokens int    `json:"tokens"`
	Source Source `json:"source"`
}

// SettingsPaths lists the settings files Claude Code reads for a project,
// lowest precedence first: user, project, local. projectDir may be empty.
// Managed policy and --settings flag files are not visible to ccsl.
func SettingsPaths(projectDir string) []string {
	var paths []string
	if p, err := claudedir.SettingsPath(); err == nil {
		paths = append(paths, p)
	}
	if projectDir != "" {
		paths = append(paths,
			filepath.Join(projectDir, ".claude", "settings.json"),
			filepath.Join(projectDir, ".claude", "settings.local.json"),
		)
	}
	return paths
}

// Input is what Resolve reads besides the environment.
type Input struct {
	// Model is the payload's model.id.
	Model string
	// ModelWindow is the payload's context_window_size.
	ModelWindow int
	// ContextTokens is the payload's context_window.total_input_tokens.
	ContextTokens int
	// SettingsPaths are settings files, lowest precedence first (see
	// SettingsPaths); unreadable or malformed ones are skipped.
	SettingsPaths []string
	// GlobalConfigPath is Claude Code's .claude.json, which caches the
	// feature flag behind "auto".
	GlobalConfigPath string
}

// Resolve returns the auto-compact window in force for the session, or nil
// when it is the model's own window or ccsl cannot tell.
func Resolve(in Input) *Window {
	if n, ok := parseEnvSize(os.Getenv(EnvWindow)); ok {
		return &Window{Tokens: n, Source: SourceEnv}
	}
	if compactDisabledByEnv() {
		return nil
	}

	var (
		def     any
		byModel = map[string]any{}
		enabled = true
	)
	for _, path := range in.SettingsPaths {
		s, ok := readSettings(path)
		if !ok {
			continue
		}
		if s.AutoCompactEnabled != nil {
			enabled = *s.AutoCompactEnabled
		}
		// Within one file the exact canonical key beats alias spellings
		// (dated, [1m], Bedrock, Vertex) of the same model.
		fileByModel := map[string]any{}
		for key, ms := range s.ModelSettings {
			if ms.AutoCompactWindow == nil {
				continue
			}
			canon := CanonicalModel(key)
			if _, seen := fileByModel[canon]; key == canon || !seen {
				fileByModel[canon] = ms.AutoCompactWindow
			}
		}
		// A file that sets the top-level window replaces both the default
		// and every per-model window from lower-precedence files.
		if s.AutoCompactWindow != nil {
			def, byModel = s.AutoCompactWindow, fileByModel
			continue
		}
		for k, v := range fileByModel {
			byModel[k] = v
		}
	}
	if !enabled {
		return nil
	}

	v := def
	if mv, ok := byModel[CanonicalModel(in.Model)]; ok {
		v = mv
	}
	switch n := v.(type) {
	case float64:
		if n >= MinWindow && n <= math.MaxInt32 {
			return &Window{Tokens: int(n), Source: SourceSettings}
		}
		return nil // a value Claude Code would reject
	case nil, string: // unset or "auto"
		return resolveAuto(in)
	}
	return nil
}

// resolveAuto mirrors the window Claude Code picks for "auto": on a native
// 1M model it lowers the window to AutoFlag's value for the model. A session
// whose context already outgrew that window keeps the full one, since Claude
// Code only lowers a session that still fits.
//
// Claude Code also arms the lowering per session, so a session that started
// large before the flag arrived may stay on 1M below the lowered size; the
// statusline cannot observe that state.
func resolveAuto(in Input) *Window {
	if in.ModelWindow != longContext || truthy(os.Getenv("CLAUDE_CODE_REMOTE")) {
		return nil
	}
	if pct, err := strconv.ParseFloat(strings.TrimSpace(os.Getenv("CLAUDE_AUTOCOMPACT_PCT_OVERRIDE")), 64); err == nil && pct > 0 {
		return nil // a percentage override switches the lowering off locally
	}
	n := autoFlagWindow(in.GlobalConfigPath, CanonicalModel(in.Model))
	if n == 0 || n >= in.ModelWindow || in.ContextTokens >= n {
		return nil
	}
	return &Window{Tokens: n, Source: SourceAuto}
}

// autoFlagWindow reads AutoFlag's window for model from the global config's
// feature cache (cachedGrowthBookFeatures, else cachedFeatureFlags, as Claude
// Code does), or 0 when absent or out of range.
func autoFlagWindow(globalConfigPath, model string) int {
	if globalConfigPath == "" {
		return 0
	}
	data, err := os.ReadFile(globalConfigPath)
	if err != nil {
		return 0
	}
	var cfg struct {
		GrowthBook   map[string]gojson.RawMessage `json:"cachedGrowthBookFeatures"`
		FeatureFlags map[string]gojson.RawMessage `json:"cachedFeatureFlags"`
	}
	if err := gojson.Unmarshal(data, &cfg); err != nil {
		return 0
	}
	features := cfg.GrowthBook
	if features == nil {
		features = cfg.FeatureFlags
	}
	var flag struct {
		Windows map[string]any `json:"windows"`
	}
	if raw, ok := features[AutoFlag]; !ok || gojson.Unmarshal(raw, &flag) != nil {
		return 0
	}
	v, ok := flag.Windows[model]
	if !ok {
		v = flag.Windows["default"]
	}
	if f, ok := v.(float64); ok && f >= autoFlagMin && f <= longContext {
		return int(f)
	}
	return 0
}

type settingsFile struct {
	AutoCompactEnabled *bool `json:"autoCompactEnabled"`
	AutoCompactWindow  any   `json:"autoCompactWindow"`
	ModelSettings      map[string]struct {
		AutoCompactWindow any `json:"autoCompactWindow"`
	} `json:"modelSettings"`
}

func readSettings(path string) (settingsFile, bool) {
	var s settingsFile
	data, err := os.ReadFile(path)
	if err != nil {
		return s, false
	}
	if err := gojson.Unmarshal(data, &s); err != nil {
		return s, false
	}
	return s, true
}

// parseEnvSize parses CLAUDE_CODE_AUTO_COMPACT_WINDOW the way Claude Code
// does: a token count with an optional k/m suffix ("500k", "1m", "500000").
// Values below MinWindow are raised to it; unusable values are ignored.
func parseEnvSize(raw string) (int, bool) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return 0, false
	}
	mult := 1.0
	switch s[len(s)-1] {
	case 'k', 'K':
		mult, s = 1e3, s[:len(s)-1]
	case 'm', 'M':
		mult, s = 1e6, s[:len(s)-1]
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0, false
	}
	n := math.Round(f * mult)
	if math.IsNaN(n) || n < 1 || n > math.MaxInt32 {
		return 0, false
	}
	return max(int(n), MinWindow), true
}

// compactDisabledByEnv reports whether DISABLE_AUTO_COMPACT or DISABLE_COMPACT
// turns auto-compact off, which makes the settings window inert.
func compactDisabledByEnv() bool {
	return truthy(os.Getenv("DISABLE_AUTO_COMPACT")) || truthy(os.Getenv("DISABLE_COMPACT"))
}

func truthy(v string) bool {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "1", "true", "yes", "on":
		return true
	}
	return false
}

var (
	bedrockPrefix = regexp.MustCompile(`^(?:[a-z]{2,6}\.)?anthropic\.`)
	bedrockSuffix = regexp.MustCompile(`-v\d+(?::\d+)?$`)
	dateSuffix    = regexp.MustCompile(`-\d{8}$`)
)

// CanonicalModel folds the spellings Claude Code treats as one modelSettings
// key: "[1m]", Bedrock ("us.anthropic.…-v1:0"), Vertex ("…@20250101") and
// dated ("…-20250101") variants all map to the bare model name.
func CanonicalModel(id string) string {
	s := strings.ToLower(strings.TrimSpace(id))
	s = strings.TrimSuffix(s, "[1m]")
	if i := strings.IndexByte(s, '@'); i >= 0 {
		s = s[:i]
	}
	s = bedrockPrefix.ReplaceAllString(s, "")
	s = bedrockSuffix.ReplaceAllString(s, "")
	return dateSuffix.ReplaceAllString(s, "")
}
