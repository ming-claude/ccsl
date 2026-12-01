// Package autocompact resolves the auto-compact window Claude Code enforces.
//
// The statusline payload does not carry it: context_window.context_window_size
// is always the model's full window, even when CLAUDE_CODE_AUTO_COMPACT_WINDOW
// or the autoCompactWindow setting caps the session well below it. Resolve
// mirrors Claude Code's precedence so the context segments can measure usage
// against the window the session actually compacts at.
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
)

// Source names the input that decided the window.
type Source string

const (
	SourceEnv      Source = "env"
	SourceSettings Source = "settings"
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

// Resolve returns the auto-compact window configured for model, or nil when
// none is: unset or "auto" leaves Claude Code on a server-tuned default that
// ccsl cannot see. settingsPaths are ordered lowest precedence first;
// unreadable or malformed files are skipped.
func Resolve(model string, settingsPaths []string) *Window {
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
	for _, path := range settingsPaths {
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
	if mv, ok := byModel[CanonicalModel(model)]; ok {
		v = mv
	}
	if n, ok := v.(float64); ok && n >= MinWindow && n <= math.MaxInt32 {
		return &Window{Tokens: int(n), Source: SourceSettings}
	}
	return nil // "auto", unset, or a value Claude Code would reject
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
