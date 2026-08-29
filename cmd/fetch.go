package cmd

import (
	"context"
	"fmt"
	"path/filepath"
	"sync"
	"time"

	"github.com/ming-claude/ccsl/internal/config"
	gitpkg "github.com/ming-claude/ccsl/internal/git"
	"github.com/ming-claude/ccsl/internal/input"
	"github.com/ming-claude/ccsl/internal/npm"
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
	home string,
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
			client := &npm.VersionClient{
				CacheDir: filepath.Join(home, ".claude", "ccsl", "cache"),
			}
			info, err := client.Check(ctx, stdin.Version, host.Channel)
			c.with(func(d *fetchData) { d.Npm = info })
			return err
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
