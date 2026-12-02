package autocompact

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

// hermetic clears every env input Resolve reads.
func hermetic(t *testing.T) {
	t.Helper()
	t.Setenv(EnvWindow, "")
	t.Setenv("DISABLE_AUTO_COMPACT", "")
	t.Setenv("DISABLE_COMPACT", "")
	t.Setenv("CLAUDE_CODE_REMOTE", "")
	t.Setenv("CLAUDE_AUTOCOMPACT_PCT_OVERRIDE", "")
}

func writeSettings(t *testing.T, dir, name, body string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestParseEnvSize(t *testing.T) {
	tests := []struct {
		in     string
		want   int
		wantOK bool
	}{
		{"500000", 500000, true},
		{"500k", 500000, true},
		{"500K", 500000, true},
		{" 1m ", 1000000, true},
		{"0.75m", 750000, true},
		{"500", MinWindow, true}, // no bare-thousands shorthand for the env var
		{"50k", MinWindow, true},
		{"", 0, false},
		{"auto", 0, false},
		{"0", 0, false},
		{"-5k", 0, false},
	}
	for _, tt := range tests {
		got, ok := parseEnvSize(tt.in)
		if got != tt.want || ok != tt.wantOK {
			t.Errorf("parseEnvSize(%q) = %d, %v; want %d, %v", tt.in, got, ok, tt.want, tt.wantOK)
		}
	}
}

func TestCanonicalModel(t *testing.T) {
	for in, want := range map[string]string{
		"claude-opus-5-5":                        "claude-opus-5-5",
		"claude-sonnet-5[1m]":                    "claude-sonnet-5",
		"Claude-Opus-5-5":                        "claude-opus-5-5",
		"claude-opus-5-5-20261001":               "claude-opus-5-5",
		"claude-opus-5-5@20261001":               "claude-opus-5-5",
		"us.anthropic.claude-opus-5-5-v1:0":      "claude-opus-5-5",
		"anthropic.claude-haiku-5-5-20261001-v1": "claude-haiku-5-5",
	} {
		if got := CanonicalModel(in); got != want {
			t.Errorf("CanonicalModel(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestResolve(t *testing.T) {
	const model = "claude-opus-5-5"
	tests := []struct {
		name  string
		env   map[string]string
		files []string // settings bodies, lowest precedence first
		want  *Window
	}{
		{
			name: "nothing configured",
			want: nil,
		},
		{
			name:  "top-level setting",
			files: []string{`{"autoCompactWindow": 500000}`},
			want:  &Window{500000, SourceSettings},
		},
		{
			name:  "auto falls back to the payload",
			files: []string{`{"autoCompactWindow": "auto"}`},
			want:  nil,
		},
		{
			name:  "below minimum is rejected",
			files: []string{`{"autoCompactWindow": 50000}`},
			want:  nil,
		},
		{
			name: "per-model beats top-level in the same file",
			files: []string{`{"autoCompactWindow": 500000,
				"modelSettings": {"claude-opus-5-5": {"autoCompactWindow": 300000}}}`},
			want: &Window{300000, SourceSettings},
		},
		{
			name: "per-model auto overrides a numeric top-level",
			files: []string{`{"autoCompactWindow": 500000,
				"modelSettings": {"claude-opus-5-5": {"autoCompactWindow": "auto"}}}`},
			want: nil,
		},
		{
			name: "per-model matches alias spellings",
			files: []string{`{"modelSettings": {
				"claude-opus-5-5[1m]": {"autoCompactWindow": 400000}}}`},
			want: &Window{400000, SourceSettings},
		},
		{
			name: "exact key beats alias in one file",
			files: []string{`{"modelSettings": {
				"claude-opus-5-5-20261001": {"autoCompactWindow": 400000},
				"claude-opus-5-5": {"autoCompactWindow": 600000}}}`},
			want: &Window{600000, SourceSettings},
		},
		{
			name:  "other model's window does not apply",
			files: []string{`{"modelSettings": {"claude-sonnet-5": {"autoCompactWindow": 400000}}}`},
			want:  nil,
		},
		{
			name: "higher file's top-level resets lower per-model",
			files: []string{
				`{"modelSettings": {"claude-opus-5-5": {"autoCompactWindow": 300000}}}`,
				`{"autoCompactWindow": 700000}`,
			},
			want: &Window{700000, SourceSettings},
		},
		{
			name: "higher file's per-model merges over lower top-level",
			files: []string{
				`{"autoCompactWindow": 700000}`,
				`{"modelSettings": {"claude-opus-5-5": {"autoCompactWindow": 300000}}}`,
			},
			want: &Window{300000, SourceSettings},
		},
		{
			name:  "local overrides user",
			files: []string{`{"autoCompactWindow": 500000}`, `{}`, `{"autoCompactWindow": 200000}`},
			want:  &Window{200000, SourceSettings},
		},
		{
			name:  "malformed file is skipped",
			files: []string{`{"autoCompactWindow": 500000}`, `{not json`},
			want:  &Window{500000, SourceSettings},
		},
		{
			name:  "env beats settings",
			env:   map[string]string{EnvWindow: "250k"},
			files: []string{`{"autoCompactWindow": 500000}`},
			want:  &Window{250000, SourceEnv},
		},
		{
			name:  "auto-compact disabled in settings",
			files: []string{`{"autoCompactWindow": 500000}`, `{"autoCompactEnabled": false}`},
			want:  nil,
		},
		{
			name:  "auto-compact disabled by env",
			env:   map[string]string{"DISABLE_AUTO_COMPACT": "1"},
			files: []string{`{"autoCompactWindow": 500000}`},
			want:  nil,
		},
		{
			name:  "env window still enforced when auto-compact is off",
			env:   map[string]string{EnvWindow: "300000", "DISABLE_COMPACT": "true"},
			files: []string{`{"autoCompactEnabled": false}`},
			want:  &Window{300000, SourceEnv},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			hermetic(t)
			for k, v := range tt.env {
				t.Setenv(k, v)
			}
			dir := t.TempDir()
			var paths []string
			for i, body := range tt.files {
				paths = append(paths, writeSettings(t, dir, fmt.Sprintf("%d.json", i), body))
			}
			paths = append(paths, filepath.Join(dir, "missing.json"))

			got := Resolve(Input{Model: model, ModelWindow: 1_000_000, SettingsPaths: paths})
			switch {
			case got == nil && tt.want == nil:
			case got == nil || tt.want == nil || *got != *tt.want:
				t.Errorf("Resolve() = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestSettingsPaths(t *testing.T) {
	cfg := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", cfg)

	got := SettingsPaths("/proj")
	want := []string{
		filepath.Join(cfg, "settings.json"),
		"/proj/.claude/settings.json",
		"/proj/.claude/settings.local.json",
	}
	if len(got) != len(want) {
		t.Fatalf("SettingsPaths() = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("SettingsPaths()[%d] = %q, want %q", i, got[i], want[i])
		}
	}

	if got := SettingsPaths(""); len(got) != 1 {
		t.Errorf("SettingsPaths(\"\") = %v, want only the user file", got)
	}
}

// autoFlag is a global config caching the "auto" feature flag the way Claude
// Code 2.1.334 does.
const autoFlag = `{"numStartups": 3,
	"cachedGrowthBookFeatures": {"other": true, "tengu_glimmering_blanket": {
		"hostPercent": 92,
		"windows": {"claude-opus-5-5": 400000, "claude-sonnet-5": 600000, "default": 500000}}}}`

func TestResolve_Auto(t *testing.T) {
	tests := []struct {
		name     string
		env      map[string]string
		settings string
		global   string
		in       Input
		want     *Window
	}{
		{
			name:   "unset on a 1M model takes the flag's window",
			global: autoFlag,
			in:     Input{Model: "claude-opus-5-5", ModelWindow: 1_000_000, ContextTokens: 150_000},
			want:   &Window{400000, SourceAuto},
		},
		{
			name:     "explicit auto behaves the same",
			settings: `{"autoCompactWindow": "auto"}`,
			global:   autoFlag,
			in:       Input{Model: "claude-opus-5-5[1m]", ModelWindow: 1_000_000},
			want:     &Window{400000, SourceAuto},
		},
		{
			name:   "model missing from the flag uses its default",
			global: autoFlag,
			in:     Input{Model: "claude-haiku-5-5", ModelWindow: 1_000_000},
			want:   &Window{500000, SourceAuto},
		},
		{
			name:     "a numeric setting beats the flag",
			settings: `{"modelSettings": {"claude-opus-5-5": {"autoCompactWindow": 1000000}}}`,
			global:   autoFlag,
			in:       Input{Model: "claude-opus-5-5", ModelWindow: 1_000_000},
			want:     &Window{1000000, SourceSettings},
		},
		{
			name:   "context past the lowered window keeps the full one",
			global: autoFlag,
			in:     Input{Model: "claude-opus-5-5", ModelWindow: 1_000_000, ContextTokens: 450_000},
			want:   nil,
		},
		{
			name:   "only native 1M models are lowered",
			global: autoFlag,
			in:     Input{Model: "claude-opus-5-5", ModelWindow: 200_000},
			want:   nil,
		},
		{
			name: "falls back to cachedFeatureFlags",
			global: `{"cachedFeatureFlags": {"tengu_glimmering_blanket":
				{"windows": {"claude-opus-5-5": 350000}}}}`,
			in:   Input{Model: "claude-opus-5-5", ModelWindow: 1_000_000},
			want: &Window{350000, SourceAuto},
		},
		{
			name: "cachedGrowthBookFeatures wins even without the flag",
			global: `{"cachedGrowthBookFeatures": {},
				"cachedFeatureFlags": {"tengu_glimmering_blanket": {"windows": {"default": 400000}}}}`,
			in:   Input{Model: "claude-opus-5-5", ModelWindow: 1_000_000},
			want: nil,
		},
		{
			name:   "flag value below Claude Code's floor is ignored",
			global: `{"cachedGrowthBookFeatures": {"tengu_glimmering_blanket": {"windows": {"default": 200000}}}}`,
			in:     Input{Model: "claude-opus-5-5", ModelWindow: 1_000_000},
			want:   nil,
		},
		{
			name:   "no flag cached",
			global: `{"cachedGrowthBookFeatures": {"other": 1}}`,
			in:     Input{Model: "claude-opus-5-5", ModelWindow: 1_000_000},
			want:   nil,
		},
		{
			name:     "auto-compact off",
			settings: `{"autoCompactEnabled": false}`,
			global:   autoFlag,
			in:       Input{Model: "claude-opus-5-5", ModelWindow: 1_000_000},
			want:     nil,
		},
		{
			name:   "percentage override switches the lowering off",
			env:    map[string]string{"CLAUDE_AUTOCOMPACT_PCT_OVERRIDE": "80"},
			global: autoFlag,
			in:     Input{Model: "claude-opus-5-5", ModelWindow: 1_000_000},
			want:   nil,
		},
		{
			name:   "remote sessions are not modelled",
			env:    map[string]string{"CLAUDE_CODE_REMOTE": "1"},
			global: autoFlag,
			in:     Input{Model: "claude-opus-5-5", ModelWindow: 1_000_000},
			want:   nil,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			hermetic(t)
			for k, v := range tt.env {
				t.Setenv(k, v)
			}
			dir := t.TempDir()
			in := tt.in
			if tt.settings != "" {
				in.SettingsPaths = []string{writeSettings(t, dir, "settings.json", tt.settings)}
			}
			in.GlobalConfigPath = writeSettings(t, dir, ".claude.json", tt.global)

			got := Resolve(in)
			switch {
			case got == nil && tt.want == nil:
			case got == nil || tt.want == nil || *got != *tt.want:
				t.Errorf("Resolve() = %+v, want %+v", got, tt.want)
			}
		})
	}
}
