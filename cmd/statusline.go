package cmd

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/ming-claude/ccsl/internal/config"
	"github.com/ming-claude/ccsl/internal/debug"
	"github.com/ming-claude/ccsl/internal/input"
	"github.com/ming-claude/ccsl/internal/pipeline"
	"github.com/ming-claude/ccsl/internal/render"
	"github.com/ming-claude/ccsl/internal/segment"
	"github.com/ming-claude/ccsl/internal/snapshot"
	"github.com/ming-claude/ccsl/internal/style"
)

// fetchBudget bounds the whole fetch stage. Claude Code has no timeout of its
// own — it cancels an in-flight status line only when the next trigger fires —
// so this is the deadline that keeps a hung lookup from stalling the row at
// its previous value.
const fetchBudget = 900 * time.Millisecond

// defaultTermWidth is assumed when neither COLUMNS nor an ioctl answers.
const defaultTermWidth = 120

// RunStatusline is the whole status line path: read the payload, fetch what
// the configured layout needs, render, write.
//
// It reports no error, and the caller must exit 0 regardless. Claude Code
// discards our stdout entirely on a non-zero exit and renders a blank row, so
// every failure below has to degrade into a shorter line instead.
func RunStatusline() {
	started := time.Now()
	rec := debug.Start()
	defer rec.Flush()

	// A panic still leaves the debug record on disk and still exits cleanly.
	defer func() {
		if r := recover(); r != nil {
			rec.Panicked(r)
		}
	}()

	stdin, raw, err := input.ReadStdin()
	if err != nil || stdin == nil {
		// No payload on stdin means we were not run by Claude Code.
		return
	}

	cfg := config.Load()
	debug.SetEnabled(cfg.Debug)
	rec.Input(raw, cfg)

	home, _ := os.UserHomeDir()
	host := config.ReadHostSettings(home)

	registry := segment.DefaultRegistry()
	needs := registry.Needs(cfg.Lines, cfg.Disabled)

	ctx, cancel := context.WithTimeout(context.Background(), fetchBudget)
	defer cancel()
	data := fetch(ctx, stdin, needs, home, host)

	styleMode := segment.StyleMode(cfg.Style)
	sep := cfg.Separator
	if !cfg.SeparatorSet && sep == "" {
		sep = style.DefaultSeparator(styleMode)
	}

	termWidth := render.TerminalWidth(0, defaultTermWidth)
	contentWidth := render.ContentWidth(termWidth, host.Padding)

	renderCtx := &segment.RenderContext{
		Stdin:      stdin,
		Transcript: data.Transcript,
		Git:        data.Git,
		NpmVersion: data.Npm,
		MemoryPct:  data.MemoryPct,
		Subagents:  data.Subagents,
		Style:      styleMode,
		Disabled:   cfg.Disabled,
		TermWidth:  termWidth,
	}

	elements := pipeline.BuildElements(cfg.Lines, registry, renderCtx, cfg, styleMode)
	lines, diagram := render.RenderAllLines(elements, sep, contentWidth)

	rec.Result(&debug.ResultInfo{
		TermWidth:    termWidth,
		ContentWidth: contentWidth,
		HostPadding:  host.Padding,
		Timings:      data.Timings,
		Failures:     data.Failures,
		Git:          data.Git,
		Npm:          data.Npm,
		MemoryPct:    data.MemoryPct,
		Subagents:    data.Subagents,
		Transcript:   data.Transcript,
		SmartAlign:   diagram,
		OutputLines:  lines,
		DurationMs:   time.Since(started).Milliseconds(),
	})

	if len(lines) > 0 {
		fmt.Println(strings.Join(lines, "\n"))
	}

	if cfg.Snapshot {
		// Best effort: an external tool missing an update must never cost the
		// user their status line.
		_ = snapshot.Write(raw)
	}
}
