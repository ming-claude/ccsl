package cmd

import (
	"os"
	"time"

	"github.com/ming-claude/ccsl/internal/config"
	"github.com/ming-claude/ccsl/internal/debug"
	"github.com/ming-claude/ccsl/internal/subagent"
)

// RunSubagentStatusline renders the rows Claude Code's agent panel shows while
// subagents are running: it reads one JSON payload naming every live task from
// stdin and answers with NDJSON, one {"id","content"} object per row it should
// replace.
//
// Like the status line it reports no error and the caller must exit 0, but the
// stakes are higher: a non-zero exit, a run past the host's 5 s timeout or a
// malformed line makes Claude Code drop the whole decoration map, so every row
// in the panel reverts to its default and not just the one that failed. Every
// failure below therefore degrades into fewer rows, never into an exit code.
//
// The work is local — parse, format, write — so the 5 s budget is never in
// play. It must stay that way: the host does not cancel an in-flight run, it
// skips the next tick, so a slow answer both starves the panel and leaks a
// process every five seconds.
func RunSubagentStatusline() {
	started := time.Now()
	rec := debug.Start()
	defer rec.Flush()

	// A panic still leaves the debug record on disk and still exits cleanly.
	defer func() {
		if r := recover(); r != nil {
			rec.Panicked(r)
		}
	}()

	// Reading a terminal here would hang until the user typed EOF: the payload
	// only ever arrives on a pipe.
	if stat, err := os.Stdin.Stat(); err != nil || stat.Mode()&os.ModeCharDevice != 0 {
		return
	}

	in, raw, err := subagent.Parse(os.Stdin)
	if err != nil || in == nil || len(in.Tasks) == 0 {
		return
	}

	cfg := config.Load()
	debug.SetEnabled(cfg.Debug)
	rec.Input(raw, cfg)

	rows := subagent.Rows(in, cfg, time.Now())

	// Stdout is the only channel we have; a failed write has nowhere to go.
	_ = subagent.Encode(os.Stdout, rows)

	contents := make([]string, len(rows))
	for i, row := range rows {
		contents[i] = row.Content
	}
	rec.Result(&debug.ResultInfo{
		TermWidth:    in.Columns,
		ContentWidth: subagent.Budget(in.Columns),
		OutputLines:  contents,
		DurationMs:   time.Since(started).Milliseconds(),
	})
}
