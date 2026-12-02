// Package debug writes an opt-in diagnostic record for one status line run.
//
// The status line's failure mode is silence: a segment with no data renders
// nothing, and so does a segment that crashed. This log is the only way to
// tell those apart, which is why the record is opened at the start of a run
// and flushed by a deferred call — the runs worth diagnosing are exactly the
// ones that panic or return early, and a log written only on the success path
// would miss all of them.
package debug

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	gojson "github.com/goccy/go-json"

	"github.com/ming-claude/ccsl/internal/autocompact"
	"github.com/ming-claude/ccsl/internal/claudedir"
	"github.com/ming-claude/ccsl/internal/config"
	gitpkg "github.com/ming-claude/ccsl/internal/git"
	"github.com/ming-claude/ccsl/internal/npm"
	"github.com/ming-claude/ccsl/internal/ratelimit"
	"github.com/ming-claude/ccsl/internal/render"
	"github.com/ming-claude/ccsl/internal/transcript"
)

// maxLogBytes caps the log. Claude Code runs the status line on every
// assistant message, every mode change and on a refresh timer, and an entry
// carries the whole payload, so a user who leaves debug on would otherwise
// write megabytes a day into their home directory forever. Past the cap the
// file is rotated to a single .1 sibling.
const maxLogBytes = 4 << 20

// logPath is resolved lazily from Claude Code's config directory.
var (
	logPath  string
	pathOnce sync.Once

	enabled atomic.Bool
)

func initPaths() {
	pathOnce.Do(func() {
		dir, err := claudedir.Path("ccsl")
		if err != nil {
			// Fallback: use a dot-dir in the current working directory.
			dir = filepath.Join(".", ".claude", "ccsl")
		}
		logPath = filepath.Join(dir, "debug.jsonl")
	})
}

// SetEnabled sets the debug mode flag, normally once the config is loaded.
func SetEnabled(on bool) { enabled.Store(on) }

// Enabled reports whether debug mode is active.
func Enabled() bool { return enabled.Load() }

// Entry is one run's record.
type Entry struct {
	Timestamp string `json:"ts"`

	// Panic and Problems explain a run that produced nothing useful.
	Panic    string   `json:"panic,omitempty"`
	Problems []string `json:"config_problems,omitempty"`

	TermWidth    int `json:"term_width"`
	ContentWidth int `json:"content_width"`
	HostPadding  int `json:"host_padding"`

	ConfigStyle  string          `json:"config_style,omitempty"`
	ConfigPreset string          `json:"config_preset,omitempty"`
	ConfigTheme  string          `json:"config_theme,omitempty"`
	ConfigLines  int             `json:"config_lines"`
	ColorLevel   int             `json:"color_level"`
	Disabled     map[string]bool `json:"disabled,omitempty"`

	Stdin gojson.RawMessage `json:"stdin,omitempty"`

	// FetchMs and FetchErrors say which sources were consulted, how long each
	// took and why one is missing. Without them a vanished segment is
	// indistinguishable from one that was never asked for.
	FetchMs     map[string]int64  `json:"fetch_ms,omitempty"`
	FetchErrors map[string]string `json:"fetch_errors,omitempty"`

	Git         *gitpkg.GitData            `json:"git,omitempty"`
	Transcript  *transcript.TranscriptData `json:"transcript,omitempty"`
	NpmVersion  *npm.VersionInfo           `json:"npm_version,omitempty"`
	AutoCompact *autocompact.Window        `json:"auto_compact,omitempty"`
	RateLimits  *ratelimit.Memory          `json:"rate_limit_memory,omitempty"`
	MemoryPct   string                     `json:"memory_pct,omitempty"`
	Subagents   *transcript.SubagentStats  `json:"subagents,omitempty"`

	SmartAlign  *render.AlignDiagram `json:"smart_align,omitempty"`
	OutputLines []string             `json:"output_lines,omitempty"`
	DurationMs  int64                `json:"duration_ms"`
}

// ResultInfo is everything known once a run has rendered.
type ResultInfo struct {
	TermWidth    int
	ContentWidth int
	HostPadding  int
	Timings      map[string]int64
	Failures     map[string]string
	Git          *gitpkg.GitData
	Npm          *npm.VersionInfo
	AutoCompact  *autocompact.Window
	RateLimits   *ratelimit.Memory
	MemoryPct    string
	Subagents    transcript.SubagentStats
	Transcript   *transcript.TranscriptData
	SmartAlign   *render.AlignDiagram
	OutputLines  []string
	DurationMs   int64
}

// Record accumulates one run's entry. Every method is safe to call before
// debug mode is known to be on: nothing is written unless it is on at Flush.
type Record struct {
	entry Entry
}

// Start opens a record for the current run.
func Start() *Record {
	return &Record{entry: Entry{Timestamp: time.Now().UTC().Format(time.RFC3339Nano)}}
}

// Input records the raw payload and the resolved configuration.
func (r *Record) Input(raw []byte, cfg *config.Config) {
	r.entry.Stdin = raw
	if cfg == nil {
		return
	}
	r.entry.ConfigStyle = cfg.Style
	r.entry.ConfigPreset = cfg.Preset
	r.entry.ConfigTheme = cfg.Theme
	r.entry.ConfigLines = len(cfg.Lines)
	r.entry.Disabled = cfg.Disabled
	r.entry.Problems = cfg.Problems
	r.entry.ColorLevel = int(config.DetectColorLevel())
}

// Result records everything the run produced.
func (r *Record) Result(info *ResultInfo) {
	r.entry.TermWidth = info.TermWidth
	r.entry.ContentWidth = info.ContentWidth
	r.entry.HostPadding = info.HostPadding
	r.entry.FetchMs = info.Timings
	r.entry.FetchErrors = info.Failures
	r.entry.Git = info.Git
	r.entry.NpmVersion = info.Npm
	r.entry.AutoCompact = info.AutoCompact
	r.entry.RateLimits = info.RateLimits
	r.entry.MemoryPct = info.MemoryPct
	r.entry.Transcript = info.Transcript
	r.entry.SmartAlign = info.SmartAlign
	r.entry.OutputLines = info.OutputLines
	r.entry.DurationMs = info.DurationMs
	if info.Subagents.Total() > 0 {
		s := info.Subagents
		r.entry.Subagents = &s
	}
}

// Panicked records a recovered panic so the run leaves a trace.
func (r *Record) Panicked(v any) {
	r.entry.Panic = fmt.Sprint(v)
}

// Flush writes the record, if debug mode is on. It is meant to be deferred,
// so that a panic or an early return still produces the entry.
func (r *Record) Flush() {
	if !Enabled() {
		return
	}
	initPaths()

	data, err := gojson.Marshal(&r.entry)
	if err != nil {
		return
	}
	// The newline joins the record in one write: two writes let a concurrent
	// process interleave between them and corrupt the JSONL.
	data = append(data, '\n')

	if err := os.MkdirAll(filepath.Dir(logPath), 0o700); err != nil {
		return
	}
	rotate(len(data))

	f, err := os.OpenFile(logPath, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return
	}
	defer func() { _ = f.Close() }()
	_, _ = f.Write(data)
}

// rotate moves the log aside once it would pass the cap, keeping one
// generation. Several sessions may reach this at the same moment; the loser of
// the rename simply appends to the fresh file.
func rotate(incoming int) {
	fi, err := os.Stat(logPath)
	if err != nil || fi.Size()+int64(incoming) <= maxLogBytes {
		return
	}
	_ = os.Rename(logPath, logPath+".1")
}
