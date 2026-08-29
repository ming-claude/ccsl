package transcript

import (
	"bufio"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	gojson "github.com/goccy/go-json"
	"github.com/mattn/go-runewidth"
)

const (
	// maxLine bounds one JSONL line. Claude Code's own reader frames at 1 MiB
	// initial / 5 MiB max; the largest line seen in a real transcript is a
	// 466 KB tool result. A line past the bound is dropped on its own — never
	// by abandoning the parse, because the oversize line stays in the
	// append-only file and would blank the status line for the rest of the
	// session.
	maxLine = 5 << 20

	// readBuf is the reader's window. Longer lines are stitched together by
	// lineReader, so it only trades syscalls for memory.
	readBuf = 64 << 10

	// contextWidth caps the tool detail a segment may show. It is cut on rune
	// boundaries by display width, not by bytes: a Bash command can be CJK or
	// hold emoji, and half a rune both corrupts the terminal and confuses the
	// width budget, which skips the replacement character it produces.
	contextWidth = 48
)

// widthCond measures the same way in every locale. go-runewidth's default
// condition reads EastAsianWidth from the environment, which would make a tool
// label's measured length depend on the user's LANG.
var widthCond = &runewidth.Condition{EastAsianWidth: false, StrictEmojiNeutral: true}

// syntheticModel marks entries Claude Code fabricated locally rather than
// receiving from the API; their usage describes no API call.
const syntheticModel = "<synthetic>"

// interruptSentinels are the assistant texts Claude Code writes in place of a
// response that never happened. An entry opening with one of them carries a
// stale usage object copied from the interrupted request.
var interruptSentinels = map[string]bool{
	"[Request interrupted by user]":              true,
	"[Request interrupted by user for tool use]": true,
	"No response requested.":                     true,
	"The user doesn't want to take this action right now. STOP what you are doing and wait for the user to tell you how to proceed.": true,
}

// Parse reads a session transcript and derives the state the status line
// shows. A missing file yields (nil, nil); any other failure still returns
// everything parsed so far, so a damaged tail degrades to slightly stale data
// instead of an empty status line.
//
// The whole file is read. The turn-scoped fields — served model, cache TTL,
// permission mode, the cost ledger, the live tool — only need the tail, and a
// last-wins scan from EOF would answer them from a few kilobytes; but the
// session totals need every assistant entry, and the only window that always
// holds them all is the file. So the pass is made cheap instead of short:
// nothing outside the decode structs is materialised, which leaves the
// multi-hundred-kilobyte tool-result bodies as bytes the decoder walks past.
// Measured at 7 ms on the largest transcript observed (5.1 MB, 856 lines).
func Parse(path string) (data *TranscriptData, retErr error) {
	f, err := os.Open(path)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	defer func() {
		if cErr := f.Close(); cErr != nil && retErr == nil {
			retErr = cErr
		}
	}()

	p := newParser()
	err = p.scan(f)
	data = p.finish()
	return data, err
}

// parser accumulates state across one pass of a transcript.
type parser struct {
	data *TranscriptData

	pending      map[string]ToolInfo // tool_use id → tool, until its result lands
	pendingOrder []string
	seen         map[string]bool // message.id of every response already counted
}

func newParser() *parser {
	return &parser{
		data:    &TranscriptData{ToolStats: make(map[string]int)},
		pending: make(map[string]ToolInfo),
		seen:    make(map[string]bool),
	}
}

func (p *parser) scan(r io.Reader) error {
	lr := &lineReader{r: bufio.NewReaderSize(r, readBuf), buf: make([]byte, 0, readBuf)}

	for {
		line, oversize, err := lr.next()

		if oversize {
			p.data.SkippedLines++
		} else if len(line) > 0 {
			p.line(line)
		}

		if err != nil {
			if errors.Is(err, io.EOF) {
				return nil
			}
			return err
		}
	}
}

func (p *parser) line(line []byte) {
	var e entry
	if err := gojson.Unmarshal(line, &e); err != nil {
		p.data.SkippedLines++
		return
	}

	// Every conversation entry and most latch records name the session.
	if e.SessionID != "" {
		p.data.SessionID = e.SessionID
	}

	switch e.Type {
	case "assistant":
		p.assistant(&e)
	case "user":
		p.user(&e)
	case "system":
		if e.Subtype == "compact_boundary" {
			p.compaction(line, &e)
		}
	case "permission-mode":
		// Latch records repeat: Claude Code re-appends the whole header block
		// at every resume, so the live value is the last occurrence in the
		// file. Overwriting as the scan moves forward answers the same
		// question as scanning back from EOF for the first hit.
		if e.PermissionMode != "" {
			p.data.PermissionMode = e.PermissionMode
		}
	case "cost-state":
		p.costState(line)
	}
}

func (p *parser) assistant(e *entry) {
	// One API response is written as many lines, one per content block, each
	// repeating the identical usage object. Counting a response once is the
	// difference between real token totals and totals inflated several fold.
	if e.Message.Usage != nil && !p.seen[e.Message.ID] {
		if e.Message.ID != "" {
			p.seen[e.Message.ID] = true
		}
		p.addUsage(e.Message.Usage)
	}

	// Only entries that describe a real API response can date one or say which
	// model answered: a locally fabricated entry carries the newest timestamp
	// in the file without any request having been made.
	if usable(e) {
		if ts, ok := parseTime(e.Timestamp); ok && ts.After(p.data.LastResponseTime) {
			p.data.LastResponseTime = ts
		}
		p.data.ServedModel = e.Message.Model
		p.data.LastTurn = turnUsage(e)
		p.data.CacheTTL = cacheTTL(e.Message.Usage)
	}

	for i := range e.Message.Content {
		b := &e.Message.Content[i]
		if b.Type != "tool_use" {
			continue
		}
		p.data.ToolStats[b.Name]++
		if b.Name == "Skill" && b.Input.Skill != "" {
			p.data.Skills = append(p.data.Skills, b.Input.Skill)
		}
		p.pending[b.ID] = ToolInfo{ID: b.ID, Name: b.Name, Context: toolContext(b)}
		p.pendingOrder = append(p.pendingOrder, b.ID)
	}
}

func (p *parser) user(e *entry) {
	if ts, ok := parseTime(e.Timestamp); ok {
		p.data.LastUserTime = ts
	}
	if e.PermissionMode != "" {
		p.data.PermissionMode = e.PermissionMode
	}

	// Tool results are user entries, not assistant ones — this is what drains
	// the active-tool list.
	for i := range e.Message.Content {
		b := &e.Message.Content[i]
		if b.Type != "tool_result" {
			continue
		}
		if _, ok := p.pending[b.ToolUseID]; ok {
			delete(p.pending, b.ToolUseID)
			p.data.CompletedTools++
		}
	}
}

func (p *parser) compaction(line []byte, e *entry) {
	var c compactEntry
	if err := gojson.Unmarshal(line, &c); err != nil {
		return
	}
	m := &c.CompactMetadata

	p.data.Compactions.Total++
	switch m.Trigger {
	case "auto":
		p.data.Compactions.Auto++
	default:
		p.data.Compactions.Manual++
	}

	dropped := m.CumulativeDroppedTokens
	if dropped == 0 && m.PreTokens > m.PostTokens {
		dropped = m.PreTokens - m.PostTokens
	}
	if dropped > p.data.Compactions.ReclaimedTokens {
		p.data.Compactions.ReclaimedTokens = dropped
	}
	if ts, ok := parseTime(e.Timestamp); ok {
		p.data.Compactions.Last = ts
	}
}

func (p *parser) costState(line []byte) {
	var c costEntry
	if err := gojson.Unmarshal(line, &c); err != nil {
		return
	}
	cs := &CostState{
		TotalCostUSD:      c.TotalCostUSD,
		TotalAPIDuration:  time.Duration(c.TotalAPIDuration) * time.Millisecond,
		TotalToolDuration: time.Duration(c.TotalToolDuration) * time.Millisecond,
		TotalDuration:     time.Duration(c.TotalDuration) * time.Millisecond,
		LinesAdded:        c.TotalLinesAdded,
		LinesRemoved:      c.TotalLinesRemoved,
	}
	if c.StartTime > 0 {
		cs.StartTime = time.UnixMilli(c.StartTime)
	}
	if len(c.ModelUsage) > 0 {
		cs.ModelUsage = make(map[string]ModelUsage, len(c.ModelUsage))
		for model, u := range c.ModelUsage {
			cs.ModelUsage[model] = ModelUsage(u)
		}
	}
	p.data.Cost = cs
}

// addUsage folds one API response into the session totals. A turn that fell
// back to another model made several API calls, and the enclosing usage object
// reports only the last of them, so the iterations are summed instead.
func (p *parser) addUsage(u *usage) {
	s := &p.data.UsageStats
	s.Responses++

	if len(u.Iterations) > 1 {
		for _, it := range u.Iterations {
			s.InputTokens += it.InputTokens
			s.OutputTokens += it.OutputTokens
			s.CacheCreationInputTokens += it.CacheCreationInputTokens
			s.CacheReadInputTokens += it.CacheReadInputTokens
		}
	} else {
		s.InputTokens += u.InputTokens
		s.OutputTokens += u.OutputTokens
		s.CacheCreationInputTokens += u.CacheCreationInputTokens
		s.CacheReadInputTokens += u.CacheReadInputTokens
	}

	if u.OutputTokensDetails != nil {
		s.ThinkingTokens += u.OutputTokensDetails.ThinkingTokens
	}
}

func (p *parser) finish() *TranscriptData {
	// Newest first, so a segment showing one active tool shows the current one.
	for i := len(p.pendingOrder) - 1; i >= 0; i-- {
		if ti, ok := p.pending[p.pendingOrder[i]]; ok {
			p.data.ActiveTools = append(p.data.ActiveTools, ti)
		}
	}

	p.data.Tasks = ReadTasks(p.data.SessionID)
	for _, t := range p.data.Tasks {
		if t.Status == "completed" {
			p.data.TasksDone++
		}
	}
	return p.data
}

// usable reports whether an assistant entry describes a real API response, by
// the same rule Claude Code applies when it sizes the context window.
func usable(e *entry) bool {
	if e.Message.Usage == nil || e.Message.Model == syntheticModel {
		return false
	}
	if len(e.Message.Content) > 0 {
		first := &e.Message.Content[0]
		if first.Type == "text" && interruptSentinels[first.Text] {
			return false
		}
	}
	return true
}

// turnUsage describes a single turn. Where a turn fell back to another model,
// the iteration with the largest context is the honest one: the enclosing
// usage mirrors the last call, whose cache had just been rewritten and which
// therefore reports far less context than the conversation actually holds.
func turnUsage(e *entry) TurnUsage {
	u := e.Message.Usage
	t := TurnUsage{
		Model:                    e.Message.Model,
		InputTokens:              u.InputTokens,
		OutputTokens:             u.OutputTokens,
		CacheCreationInputTokens: u.CacheCreationInputTokens,
		CacheReadInputTokens:     u.CacheReadInputTokens,
	}
	if u.OutputTokensDetails != nil {
		t.ThinkingTokens = u.OutputTokensDetails.ThinkingTokens
	}
	if ts, ok := parseTime(e.Timestamp); ok {
		t.Time = ts
	}

	if len(u.Iterations) > 1 {
		best := t
		for _, it := range u.Iterations {
			c := TurnUsage{
				Model:                    it.Model,
				Time:                     t.Time,
				InputTokens:              it.InputTokens,
				OutputTokens:             it.OutputTokens,
				CacheCreationInputTokens: it.CacheCreationInputTokens,
				CacheReadInputTokens:     it.CacheReadInputTokens,
				ThinkingTokens:           t.ThinkingTokens,
			}
			if c.ContextTokens() > best.ContextTokens() {
				best = c
			}
		}
		best.Model = e.Message.Model // the model that ultimately answered
		t = best
	}
	return t
}

// cacheTTL reports the lifetime of the prompt cache the turn wrote.
func cacheTTL(u *usage) string {
	if u == nil || u.CacheCreation == nil {
		return ""
	}
	switch {
	case u.CacheCreation.Ephemeral1h > 0:
		return "1h"
	case u.CacheCreation.Ephemeral5m > 0:
		return "5m"
	}
	return ""
}

// toolContext is the short label describing what a tool call is working on.
func toolContext(b *block) string {
	in := &b.Input
	switch b.Name {
	case "Bash", "Monitor":
		return clip(in.Command)
	case "Read", "Write", "Edit", "NotebookEdit":
		return clip(lastPathComponents(in.FilePath, 2))
	case "Grep", "Glob":
		return clip(in.Pattern)
	case "WebFetch":
		return clip(in.URL)
	case "WebSearch", "ToolSearch":
		return clip(in.Query)
	case "Skill":
		return clip(in.Skill)
	case "TaskCreate":
		return clip(in.Subject)
	case "Workflow":
		// Never the script, which is a whole JavaScript program.
		return clip(in.Description)
	}
	return ""
}

// clip cuts text to contextWidth display columns, never inside a rune.
func clip(s string) string {
	s = strings.TrimSpace(s)
	if s == "" || width(s) <= contextWidth {
		return s
	}
	w := 0
	for i, r := range s {
		rw := widthCond.RuneWidth(r)
		if w+rw > contextWidth-1 { // leave a column for the ellipsis
			return s[:i] + "…"
		}
		w += rw
	}
	return s
}

func width(s string) int { return widthCond.StringWidth(s) }

// lastPathComponents keeps the tail of a path, which is the part that
// identifies a file on a status line.
func lastPathComponents(p string, n int) string {
	parts := strings.Split(filepath.ToSlash(p), "/")
	if len(parts) <= n {
		return p
	}
	return strings.Join(parts[len(parts)-n:], "/")
}

func parseTime(s string) (time.Time, bool) {
	if s == "" {
		return time.Time{}, false
	}
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		return time.Time{}, false
	}
	return t, true
}

// lineReader hands out one line at a time, reusing a single buffer across the
// file. bufio.Scanner cannot do this job: its token limit is fatal to the whole
// scan, and a transcript that trips it stays tripped for the rest of the
// session.
type lineReader struct {
	r   *bufio.Reader
	buf []byte
}

// next reads one line, growing the buffer as needed. A line longer than
// maxLine is consumed and reported rather than returned, so one oversize tool
// result costs its own line and nothing else. The returned slice is valid
// until the next call.
func (lr *lineReader) next() (line []byte, oversize bool, err error) {
	lr.buf = lr.buf[:0]
	for {
		chunk, err := lr.r.ReadSlice('\n')
		if len(lr.buf)+len(chunk) > maxLine {
			oversize = true
		}
		if !oversize {
			lr.buf = append(lr.buf, chunk...)
		}
		if errors.Is(err, bufio.ErrBufferFull) {
			continue
		}
		return trimEOL(lr.buf), oversize, err
	}
}

func trimEOL(b []byte) []byte {
	if n := len(b); n > 0 && b[n-1] == '\n' {
		b = b[:n-1]
	}
	if n := len(b); n > 0 && b[n-1] == '\r' {
		b = b[:n-1]
	}
	return b
}
