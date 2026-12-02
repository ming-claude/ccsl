package cmd

import (
	"context"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/ming-claude/ccsl/internal/claudedir"
	"github.com/ming-claude/ccsl/internal/config"
	"github.com/ming-claude/ccsl/internal/input"
	"github.com/ming-claude/ccsl/internal/pipeline"
	"github.com/ming-claude/ccsl/internal/render"
	"github.com/ming-claude/ccsl/internal/segment"
	"github.com/ming-claude/ccsl/internal/style"
)

// report writes the diagnostic. It remembers the first write error rather than
// making every one of several dozen lines check its own, and there is nothing
// useful to do about a failed write to a terminal anyway.
type report struct {
	w   io.Writer
	err error
}

func (r *report) printf(format string, args ...any) {
	if r.err != nil {
		return
	}
	_, r.err = fmt.Fprintf(r.w, format, args...)
}

func (r *report) line(s string) { r.printf("%s\n", s) }

// RunDoctor explains what this binary would render and why.
//
// Every failure path in the status line is silent by design: a segment with no
// data renders nothing, an unknown group is skipped, a bad config falls back.
// That is right for the status line and useless for working out why something
// is missing, so this is the counterpart that says all of it out loud.
//
// It reads a payload from stdin when one is piped, so it can explain a real
// invocation; otherwise it reports on the configuration alone.
func RunDoctor() {
	runDoctor(os.Stdout, func() (*input.StdinData, []byte, error) { return input.ReadStdin() })
}

// readPayload is injected so the report can be exercised without a real pipe.
type readPayload func() (*input.StdinData, []byte, error)

func runDoctor(out io.Writer, read readPayload) {
	r := &report{w: out}
	stdin, _, err := read()
	switch {
	case err != nil:
		r.printf("payload:  could not read stdin (%v)\n", err)
	case stdin == nil:
		r.line("payload:  none — pipe a Claude Code payload in to diagnose a real render")
		r.line("          e.g. ccsl doctor < ~/.claude/statusline-snapshot.json")
	default:
		r.printf("payload:  session %s, Claude Code %s\n", short(stdin.SessionID), or(stdin.Version, "unknown"))
	}

	settingsPath, _ := claudedir.SettingsPath()
	host := config.ReadHostSettings(settingsPath)
	reportHost(r, settingsPath, host)

	cfg := config.Load()
	reportConfig(r, cfg)

	termWidth := render.TerminalWidth(0, defaultTermWidth)
	contentWidth := render.ContentWidth(termWidth, host.Padding)
	r.printf("\nwidth:    terminal %d, usable %d (host frame 4, padding %d x2)\n",
		termWidth, contentWidth, host.Padding)
	if os.Getenv("COLUMNS") == "" {
		r.line("          COLUMNS is unset, so the width was probed. Claude Code sets it when it runs us.")
	}

	if stdin == nil {
		return
	}
	reportRender(r, stdin, cfg, host, termWidth, contentWidth)
}

func reportHost(r *report, settingsPath string, host config.HostSettings) {
	r.printf("\nsettings: %s\n", or(settingsPath, "unresolvable — no home directory"))
	r.printf("          update channel  %s\n", host.Channel)
	r.printf("          statusLine.padding  %d\n", host.Padding)
	if host.RefreshInterval > 0 {
		r.printf("          statusLine.refreshInterval  %ds\n", host.RefreshInterval)
	} else {
		r.line("          statusLine.refreshInterval  unset — time-based segments (clock,")
		r.line("            countdowns, projections) stand still while the session is idle,")
		r.line("            because Claude Code only re-runs the command when something happens")
	}
}

func reportConfig(r *report, cfg *config.Config) {
	r.printf("\nconfig:   preset %s, theme %s, style %s\n", cfg.Preset, cfg.Theme, cfg.Style)
	for _, p := range cfg.Problems {
		r.printf("          ! %s\n", p)
	}
	if len(cfg.Disabled) > 0 {
		keys := make([]string, 0, len(cfg.Disabled))
		for k := range cfg.Disabled {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		r.printf("          disabled: %s\n", strings.Join(keys, " "))
	}
}

// reportRender renders the payload and accounts for every group in the layout:
// what it produced, or the reason it produced nothing.
func reportRender(r *report, stdin *input.StdinData, cfg *config.Config, host config.HostSettings, termWidth, contentWidth int) {
	registry := segment.DefaultRegistry()
	needs := registry.Needs(cfg.Lines, cfg.Disabled)

	ctx, cancel := context.WithTimeout(context.Background(), fetchBudget)
	defer cancel()

	start := time.Now()
	data := fetch(ctx, stdin, needs, host)
	fetchMs := time.Since(start).Milliseconds()

	r.printf("\nfetch:    %dms total\n", fetchMs)
	if len(data.Timings) == 0 {
		r.line("          nothing fetched — no group in this layout needs external data")
	}
	names := make([]string, 0, len(data.Timings))
	for n := range data.Timings {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		if reason, bad := data.Failures[n]; bad {
			r.printf("          %-12s %4dms  FAILED: %s\n", n, data.Timings[n], reason)
		} else {
			r.printf("          %-12s %4dms\n", n, data.Timings[n])
		}
	}
	if reason, bad := data.Failures["fetch"]; bad {
		r.printf("          ! %s (budget %s)\n", reason, fetchBudget)
	}
	if _, asked := data.Timings["auto_compact"]; asked {
		if w := data.AutoCompact; w != nil {
			r.printf("          context measured against the auto-compact window: %d tokens (%s)\n", w.Tokens, w.Source)
		} else {
			r.line("          no auto-compact window below the model's: context uses the payload's window")
		}
	}

	styleMode := segment.StyleMode(cfg.Style)
	renderCtx := data.renderContext(stdin, cfg, styleMode, termWidth)

	r.line("\ngroups:")
	for i, line := range cfg.Lines {
		r.printf("  line %d\n", i+1)
		for _, name := range line {
			reportGroup(r, registry, renderCtx, cfg, name)
		}
	}

	sep := cfg.Separator
	if !cfg.SeparatorSet && sep == "" {
		sep = style.DefaultSeparator(styleMode)
	}
	elements := pipeline.BuildElements(cfg.Lines, registry, renderCtx, cfg, styleMode)
	lines, _ := render.RenderAllLines(elements, sep, contentWidth)

	r.printf("\noutput:   %d line(s)\n", len(lines))
	for _, l := range lines {
		r.printf("%s\n", l)
		r.printf("          ^ %d columns\n", render.DisplayWidth(l))
	}
}

func reportGroup(r *report, registry *segment.Registry, ctx *segment.RenderContext, cfg *config.Config, name string) {
	if cfg.Disabled[name] {
		r.printf("    %-16s disabled\n", name)
		return
	}
	g := registry.Get(name)
	if g == nil {
		r.printf("    %-16s NOT A GROUP — check the spelling in your preset or config\n", name)
		return
	}
	if out := g.Render(ctx); out != nil {
		r.printf("    %-16s %q\n", name, out.Primary)
		return
	}

	// A group renders nothing when all of its children do, so name the
	// children and let the user see which data source is missing.
	var silent []string
	for _, c := range g.Children() {
		if cfg.Disabled[name+"."+c.Key] {
			silent = append(silent, c.Key+"(off)")
			continue
		}
		silent = append(silent, c.Key+"(no data)")
	}
	if len(silent) == 0 {
		r.printf("    %-16s nothing to show\n", name)
		return
	}
	r.printf("    %-16s nothing to show: %s\n", name, strings.Join(silent, " "))
}

func short(s string) string {
	if len(s) > 8 {
		return s[:8]
	}
	return or(s, "unknown")
}

func or(s, fallback string) string {
	if s == "" {
		return fallback
	}
	return s
}
