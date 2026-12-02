package cmd

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/ming-claude/ccsl/internal/autocompact"
	"github.com/ming-claude/ccsl/internal/claudedir"
	"github.com/ming-claude/ccsl/internal/config"
	gitpkg "github.com/ming-claude/ccsl/internal/git"
	"github.com/ming-claude/ccsl/internal/input"
	"github.com/ming-claude/ccsl/internal/npm"
	"github.com/ming-claude/ccsl/internal/ratelimit"
	"github.com/ming-claude/ccsl/internal/segment"
	"github.com/ming-claude/ccsl/internal/transcript"
)

// fetchData is everything the external lookups produced. It is a plain value
// taken under the collector's lock, because the fetch stage can return on its
// deadline while a slow goroutine is still writing.
type fetchData struct {
	Git        *gitpkg.GitData
	Transcript *transcript.TranscriptData
	Npm        *npm.VersionInfo
	MemoryPct  string
	Subagents  transcript.SubagentStats

	// AutoCompact is the auto-compact window capping the session, nil when
	// the model's own window stands. RateLimits is the remembered resets_at
	// per rate-limit window.
	AutoCompact *autocompact.Window
	RateLimits  *ratelimit.Memory

	// Timings and Failures explain the result: which sources were consulted,
	// how long each took, and why a value is missing. A segment that renders
	// nothing is indistinguishable from one that was never asked, so without
	// this the debug log cannot answer "where did my git branch go".
	Timings  map[string]int64
	Failures map[string]string
}

// collector accumulates fetch results under a lock.
type collector struct {
	mu   sync.Mutex
	data fetchData
}

func newCollector() *collector {
	return &collector{data: fetchData{
		Timings:  make(map[string]int64),
		Failures: make(map[string]string),
	}}
}

func (c *collector) with(fn func(*fetchData)) {
	c.mu.Lock()
	defer c.mu.Unlock()
	fn(&c.data)
}

// snapshot copies the results collected so far. Anything still in flight is
// simply absent, which is exactly how a segment should see a slow source.
func (c *collector) snapshot() fetchData {
	c.mu.Lock()
	defer c.mu.Unlock()

	out := c.data
	out.Timings = make(map[string]int64, len(c.data.Timings))
	for k, v := range c.data.Timings {
		out.Timings[k] = v
	}
	out.Failures = make(map[string]string, len(c.data.Failures))
	for k, v := range c.data.Failures {
		out.Failures[k] = v
	}
	return out
}

// fetch runs the external lookups the configured layout actually reads, and
// returns once they finish or the budget expires.
//
// Each lookup gets its own recover: a panic in one costs that value, not the
// whole status line. None of them can fail the render — a source that errors
// leaves its field zero and the segments reading it render nothing.
func fetch(
	ctx context.Context,
	stdin *input.StdinData,
	needs map[segment.DataNeed]bool,
	host config.HostSettings,
) fetchData {
	c := newCollector()
	var wg sync.WaitGroup

	run := func(name string, fn func() error) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			start := time.Now()
			var err error
			defer func() {
				if r := recover(); r != nil {
					err = fmt.Errorf("panic: %v", r)
				}
				c.with(func(d *fetchData) {
					d.Timings[name] = time.Since(start).Milliseconds()
					if err != nil {
						d.Failures[name] = err.Error()
					}
				})
			}()
			err = fn()
		}()
	}

	if needs[segment.NeedGit] {
		if dir := stdin.Dir(); dir != "" {
			run("git", func() error {
				data, err := gitpkg.GetData(ctx, dir)
				c.with(func(d *fetchData) { d.Git = data })
				return err
			})
		}
	}

	if needs[segment.NeedTranscript] && stdin.TranscriptPath != "" {
		run("transcript", func() error {
			data, err := transcript.Parse(stdin.TranscriptPath)
			if err != nil {
				return err
			}
			c.with(func(d *fetchData) { d.Transcript = data })
			return nil
		})
	}

	if needs[segment.NeedSubagents] && stdin.TranscriptPath != "" {
		run("subagents", func() error {
			st := transcript.ReadSubagents(stdin.TranscriptPath)
			c.with(func(d *fetchData) { d.Subagents = st })
			return nil
		})
	}

	if needs[segment.NeedNpm] && stdin.Version != "" {
		run("npm", func() error {
			cacheDir, err := claudedir.Path("ccsl", "cache")
			if err != nil {
				return err
			}
			client := &npm.VersionClient{CacheDir: cacheDir}
			info, err := client.Check(ctx, stdin.Version, host.Channel)
			c.with(func(d *fetchData) { d.Npm = info })
			return err
		})
	}

	if needs[segment.NeedAutoCompact] {
		run("auto_compact", func() error {
			win := autocompact.Resolve(autoCompactInput(stdin))
			c.with(func(d *fetchData) { d.AutoCompact = win })
			return nil
		})
	}

	if needs[segment.NeedRateLimitMemory] {
		run("rate_limits", func() error {
			path, err := claudedir.Path("ccsl", "cache", ratelimit.FileName)
			if err != nil {
				return err
			}
			m := ratelimit.Observe(path, stdin.RateLimits, time.Now())
			c.with(func(d *fetchData) { d.RateLimits = &m })
			return nil
		})
	}

	if needs[segment.NeedMemory] {
		run("memory", func() error {
			pct := fetchMemoryPct(ctx)
			c.with(func(d *fetchData) { d.MemoryPct = pct })
			return nil
		})
	}

	done := make(chan struct{})
	go func() {
		wg.Wait()
		close(done)
	}()

	select {
	case <-done:
	case <-ctx.Done():
		// The budget is a ceiling on the stage, not on any one lookup. The
		// stragglers keep running until the process exits; their writes land
		// under the lock and are simply not in the snapshot we take now.
		c.with(func(d *fetchData) { d.Failures["fetch"] = "budget exceeded" })
	}

	return c.snapshot()
}

// autoCompactInput gathers what autocompact.Resolve reads from the payload,
// plus the settings files of the session's project and Claude Code's global
// config, where the "auto" window's feature flag is cached.
func autoCompactInput(stdin *input.StdinData) autocompact.Input {
	var in autocompact.Input
	if stdin.Model != nil {
		in.Model = stdin.Model.ID
	}
	if cw := stdin.ContextWindow; cw != nil {
		in.ModelWindow = cw.ContextWindowSize
		// current_usage is null before the first response and after /compact;
		// total_input_tokens then still carries the last request's input side.
		if n, ok := cw.InputTokens(); ok {
			in.ContextTokens = n
		} else {
			in.ContextTokens = cw.TotalInputTokens
		}
	}
	projectDir := stdin.Dir()
	if stdin.Workspace != nil && stdin.Workspace.ProjectDir != "" {
		projectDir = stdin.Workspace.ProjectDir
	}
	in.SettingsPaths = autocompact.SettingsPaths(projectDir)
	in.GlobalConfigPath, _ = claudedir.GlobalConfigPath()
	return in
}

// renderContext assembles the segments' view of this run: the payload, what
// the fetch stage produced, and the resolved configuration.
func (d fetchData) renderContext(stdin *input.StdinData, cfg *config.Config, style segment.StyleMode, termWidth int) *segment.RenderContext {
	return &segment.RenderContext{
		Stdin:           stdin,
		Transcript:      d.Transcript,
		Git:             d.Git,
		NpmVersion:      d.Npm,
		AutoCompact:     d.AutoCompact,
		RateLimitMemory: d.RateLimits,
		MemoryPct:       d.MemoryPct,
		Subagents:       d.Subagents,
		Style:           style,
		Disabled:        cfg.Disabled,
		TermWidth:       termWidth,
	}
}
