package tui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	gojson "github.com/goccy/go-json"

	"github.com/ming-claude/ccsl/internal/config"
)

// statusLineOf parses the merged document and returns its statusLine object.
func statusLineOf(t *testing.T, out []byte) map[string]any {
	t.Helper()
	var doc map[string]any
	if err := gojson.Unmarshal(out, &doc); err != nil {
		t.Fatalf("result is not valid JSON: %v\n%s", err, out)
	}
	sl, ok := doc["statusLine"].(map[string]any)
	if !ok {
		t.Fatalf("statusLine is missing or not an object: %s", out)
	}
	return sl
}

func TestApplyStatusLine_WritesOurKeys(t *testing.T) {
	tests := []struct {
		name     string
		existing string
		opts     statusLineOpts
		want     map[string]any
		absent   []string
	}{
		{
			name:     "missing file",
			existing: "",
			opts:     statusLineOpts{command: "ccsl", refreshInterval: 5},
			want:     map[string]any{"type": "command", "command": "ccsl", "refreshInterval": float64(5)},
			absent:   []string{"hideVimModeIndicator"},
		},
		{
			name:     "whitespace-only file",
			existing: "\n\t \n",
			opts:     statusLineOpts{command: "ccsl"},
			want:     map[string]any{"type": "command", "command": "ccsl"},
			absent:   []string{"refreshInterval", "hideVimModeIndicator"},
		},
		{
			name:     "empty object",
			existing: `{}`,
			opts:     statusLineOpts{command: "ccsl", refreshInterval: 3, hideVimMode: true},
			want: map[string]any{
				"type": "command", "command": "ccsl",
				"refreshInterval": float64(3), "hideVimModeIndicator": true,
			},
		},
		{
			name:     "statusLine that is not an object",
			existing: `{"statusLine": "ccsl"}`,
			opts:     statusLineOpts{command: "ccsl"},
			want:     map[string]any{"type": "command", "command": "ccsl"},
		},
		{
			name:     "unset refreshInterval removes the key",
			existing: `{"statusLine":{"type":"command","command":"old","refreshInterval":9}}`,
			opts:     statusLineOpts{command: "ccsl"},
			want:     map[string]any{"type": "command", "command": "ccsl"},
			absent:   []string{"refreshInterval"},
		},
		{
			name:     "hideVimModeIndicator is cleared only when already present",
			existing: `{"statusLine":{"type":"command","command":"ccsl","hideVimModeIndicator":true}}`,
			opts:     statusLineOpts{command: "ccsl"},
			want:     map[string]any{"hideVimModeIndicator": false},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out, err := applyStatusLine([]byte(tt.existing), tt.opts)
			if err != nil {
				t.Fatalf("applyStatusLine: %v", err)
			}
			sl := statusLineOf(t, out)
			for k, want := range tt.want {
				if got := sl[k]; got != want {
					t.Errorf("statusLine[%q] = %#v, want %#v", k, got, want)
				}
			}
			for _, k := range tt.absent {
				if _, ok := sl[k]; ok {
					t.Errorf("statusLine[%q] should be absent, got %#v", k, sl[k])
				}
			}
		})
	}
}

// The file Claude Code boots from is not ours to rewrite: everything we were
// not asked to change has to come out the other side unchanged.
func TestApplyStatusLine_KeepsEverythingElse(t *testing.T) {
	existing := `{
  "model": "opus",
  "permissions": {"allow": ["Bash(git diff:*)"], "deny": []},
  "env": {"BIG": 9007199254740993},
  "statusLine": {
    "type": "command",
    "command": "old-statusline",
    "padding": 2,
    "hideVimModeIndicator": true
  }
}`

	out, err := applyStatusLine([]byte(existing), statusLineOpts{command: "ccsl", refreshInterval: 5, hideVimMode: true})
	if err != nil {
		t.Fatalf("applyStatusLine: %v", err)
	}

	var doc map[string]gojson.RawMessage
	if err := gojson.Unmarshal(out, &doc); err != nil {
		t.Fatalf("result is not valid JSON: %v\n%s", err, out)
	}
	if got := string(doc["model"]); got != `"opus"` {
		t.Errorf("model = %s, want \"opus\"", got)
	}
	if got := string(doc["permissions"]); !strings.Contains(got, `"Bash(git diff:*)"`) {
		t.Errorf("permissions was rewritten: %s", got)
	}
	// A number wide enough to lose its low bits through float64.
	if got := string(doc["env"]); !strings.Contains(got, "9007199254740993") {
		t.Errorf("large integer did not survive: %s", got)
	}

	sl := statusLineOf(t, out)
	if sl["padding"] != float64(2) {
		t.Errorf("padding = %#v, want 2 — the install flow must not drop host settings", sl["padding"])
	}
	if sl["command"] != "ccsl" {
		t.Errorf("command = %#v, want ccsl", sl["command"])
	}
	if sl["refreshInterval"] != float64(5) {
		t.Errorf("refreshInterval = %#v, want 5", sl["refreshInterval"])
	}
	if sl["hideVimModeIndicator"] != true {
		t.Errorf("hideVimModeIndicator = %#v, want true", sl["hideVimModeIndicator"])
	}
}

// A settings file we cannot parse is one we must not overwrite.
func TestApplyStatusLine_InvalidJSON(t *testing.T) {
	if _, err := applyStatusLine([]byte(`{"statusLine": `), statusLineOpts{command: "ccsl"}); err == nil {
		t.Fatal("expected an error for an unparseable settings file")
	}
}

func TestRendersVimMode(t *testing.T) {
	tests := []struct {
		name string
		cfg  *config.Config
		want bool
	}{
		{name: "nil config", cfg: nil, want: false},
		{
			name: "layout without env",
			cfg:  &config.Config{Lines: [][]string{{"model", "git"}}},
			want: false,
		},
		{
			name: "env on a line",
			cfg:  &config.Config{Lines: [][]string{{"model"}, {"env"}}},
			want: true,
		},
		{
			name: "env group disabled",
			cfg:  &config.Config{Lines: [][]string{{"env"}}, Disabled: map[string]bool{"env": true}},
			want: false,
		},
		{
			name: "vim mode child disabled",
			cfg:  &config.Config{Lines: [][]string{{"env"}}, Disabled: map[string]bool{"env.vim_mode": true}},
			want: false,
		},
		{
			name: "unknown group",
			cfg:  &config.Config{Lines: [][]string{{"not-a-group"}}},
			want: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := rendersVimMode(tt.cfg); got != tt.want {
				t.Errorf("rendersVimMode = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestInstallView_DoInstallWritesTheFile(t *testing.T) {
	target := filepath.Join(t.TempDir(), "claude", "settings.json")
	v := &installView{
		targetFile:  target,
		command:     "ccsl",
		setRefresh:  true,
		refreshSecs: 5,
	}

	// The directory does not exist yet: a first install must create it.
	if err := v.doInstall(); err != nil {
		t.Fatalf("doInstall: %v", err)
	}
	data, err := os.ReadFile(target)
	if err != nil {
		t.Fatalf("read back: %v", err)
	}
	if sl := statusLineOf(t, data); sl["command"] != "ccsl" || sl["refreshInterval"] != float64(5) {
		t.Errorf("statusLine = %#v", sl)
	}
	info, err := os.Stat(target)
	if err != nil {
		t.Fatalf("stat: %v", err)
	}
	if info.Mode().Perm() != 0o644 {
		t.Errorf("mode = %v, want 0644", info.Mode().Perm())
	}

	// A second install merges into what the first one wrote.
	v.setRefresh = false
	v.hideVim = true
	if err := v.doInstall(); err != nil {
		t.Fatalf("second doInstall: %v", err)
	}
	data, err = os.ReadFile(target)
	if err != nil {
		t.Fatalf("read back: %v", err)
	}
	sl := statusLineOf(t, data)
	if _, ok := sl["refreshInterval"]; ok {
		t.Errorf("refreshInterval should have been removed, got %#v", sl["refreshInterval"])
	}
	if sl["hideVimModeIndicator"] != true {
		t.Errorf("hideVimModeIndicator = %#v, want true", sl["hideVimModeIndicator"])
	}
}
