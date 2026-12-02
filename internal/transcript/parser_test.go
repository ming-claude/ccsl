package transcript

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

// testdata/session.jsonl is a real Claude Code 2.1.246 transcript, cut to 90
// lines and redacted: absolute paths, prose, thinking, tool output and task
// text are replaced, one Bash command is replaced with CJK text, and the
// session id is rewritten. Every structural feature is the captured one —
// the repeated latch header, tool results inside user entries, one API
// response spread over several lines, a model fallback with two usage
// iterations, an out-of-order attachment and system entry, a plain-string
// message.content, an array tool_result.content, and the cost ledger.
//
// testdata/edge_cases.jsonl is built by hand, in the shape of real entries,
// for the four situations no local capture contains: a compaction boundary,
// a <synthetic> model, an interrupt sentinel, and a persisted progress record.
func testdataPath(name string) string {
	_, file, _, _ := runtime.Caller(0)
	return filepath.Join(filepath.Dir(file), "testdata", name)
}

// parseFixture parses a fixture with a home directory that holds no task list,
// so the result depends on the fixture alone.
func parseFixture(t *testing.T, name string) *TranscriptData {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("CLAUDE_CONFIG_DIR", "")

	data, err := Parse(testdataPath(name))
	if err != nil {
		t.Fatalf("Parse(%s): %v", name, err)
	}
	if data == nil {
		t.Fatalf("Parse(%s) returned nil", name)
	}
	return data
}

func mustTime(t *testing.T, s string) time.Time {
	t.Helper()
	ts, err := time.Parse(time.RFC3339, s)
	if err != nil {
		t.Fatalf("bad timestamp %q: %v", s, err)
	}
	return ts
}

// One API response is written as one line per content block, each repeating
// the same usage object. session.jsonl holds 40 assistant lines carrying 22
// distinct message ids; summing per line yields 1188 / 155545 / 1881436 /
// 13523730, three times the truth.
func TestUsageCountsEachResponseOnce(t *testing.T) {
	data := parseFixture(t, "session.jsonl")

	want := UsageStats{
		InputTokens:              376,
		OutputTokens:             50953,
		CacheCreationInputTokens: 770578,
		CacheReadInputTokens:     7087830,
		ThinkingTokens:           19834,
		Responses:                22,
	}
	if data.UsageStats != want {
		t.Errorf("UsageStats = %+v, want %+v", data.UsageStats, want)
	}
	if got := data.UsageStats.Total(); got != 7909737 {
		t.Errorf("Total() = %d, want 7909737", got)
	}
}

// Tool results live in user entries. A parser that reads only assistant
// entries never drains its pending set, so it reports every tool the session
// ever ran as still active and no tool as completed.
func TestToolResultsInUserEntriesCompleteTools(t *testing.T) {
	data := parseFixture(t, "session.jsonl")

	if data.CompletedTools != 18 {
		t.Errorf("CompletedTools = %d, want 18", data.CompletedTools)
	}
	wantStats := map[string]int{"Bash": 11, "Edit": 8, "Write": 1, "TaskCreate": 1, "TaskUpdate": 1, "Skill": 1}
	if !reflect.DeepEqual(data.ToolStats, wantStats) {
		t.Errorf("ToolStats = %v, want %v", data.ToolStats, wantStats)
	}

	// Newest first, and only the calls whose result never arrived.
	wantActive := []string{"Bash", "Skill", "TaskUpdate", "TaskCreate", "Bash"}
	var gotActive []string
	for _, ti := range data.ActiveTools {
		gotActive = append(gotActive, ti.Name)
	}
	if !reflect.DeepEqual(gotActive, wantActive) {
		t.Errorf("ActiveTools = %v, want %v", gotActive, wantActive)
	}

	if !reflect.DeepEqual(data.Skills, []string{"init"}) {
		t.Errorf("Skills = %v, want [init]", data.Skills)
	}
}

// The fixture mixes plain-string message.content, array tool_result.content,
// a fallback block and attachment entries. None of them may cost a line.
func TestEveryLineParses(t *testing.T) {
	data := parseFixture(t, "session.jsonl")

	if data.SkippedLines != 0 {
		t.Errorf("SkippedLines = %d, want 0", data.SkippedLines)
	}
	if data.SessionID != "f0e1d2c3-4b5a-6978-8899-aabbccddeeff" {
		t.Errorf("SessionID = %q", data.SessionID)
	}
}

// A turn that fell back to another model made two API calls, and the enclosing
// usage object mirrors only the second. Reading the top level alone loses the
// first call's tokens and understates the turn's context by ~96k.
func TestModelFallbackReadsEveryIteration(t *testing.T) {
	path := filterLines(t, "session.jsonl", "msg_011CeRDNHrz7uUpYxEeweNqN")
	t.Setenv("HOME", t.TempDir())
	t.Setenv("CLAUDE_CONFIG_DIR", "")

	data, err := Parse(path)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}

	// The four lines are one response: input 86, iterations 7050 + 5456 out,
	// 12613 + 338906 created, 438475 + 17371 read.
	want := UsageStats{
		InputTokens:              172,
		OutputTokens:             12506,
		CacheCreationInputTokens: 351519,
		CacheReadInputTokens:     455846,
		ThinkingTokens:           4883,
		Responses:                1,
	}
	if data.UsageStats != want {
		t.Errorf("UsageStats = %+v, want %+v", data.UsageStats, want)
	}

	// 86 + 12613 + 438475 + 7050, the pre-fallback call — not the 361819 the
	// top-level usage reports for the call that rewrote the cache.
	if got := data.LastTurn.ContextTokens(); got != 458224 {
		t.Errorf("LastTurn.ContextTokens() = %d, want 458224", got)
	}
	if data.LastTurn.Model != "claude-opus-4-8" {
		t.Errorf("LastTurn.Model = %q, want claude-opus-4-8", data.LastTurn.Model)
	}
}

func TestServedModelAndCacheTTL(t *testing.T) {
	data := parseFixture(t, "session.jsonl")

	if data.ServedModel != "claude-opus-4-8" {
		t.Errorf("ServedModel = %q, want claude-opus-4-8", data.ServedModel)
	}
	if data.CacheTTL != "1h" {
		t.Errorf("CacheTTL = %q, want 1h", data.CacheTTL)
	}
	if want := 381617; data.LastTurn.ContextTokens() != want {
		t.Errorf("LastTurn.ContextTokens() = %d, want %d", data.LastTurn.ContextTokens(), want)
	}
}

// Latch records are re-appended at every resume, so the live value is the last
// one in the file, not the first.
func TestPermissionModeTakesTheLastLatch(t *testing.T) {
	data := parseFixture(t, "session.jsonl")

	if data.PermissionMode != "bypassPermissions" {
		t.Errorf("PermissionMode = %q, want bypassPermissions (the first latch says auto)", data.PermissionMode)
	}
}

func TestCostStateLedger(t *testing.T) {
	data := parseFixture(t, "session.jsonl")

	if data.Cost == nil {
		t.Fatal("Cost = nil, want the latched ledger")
	}
	if data.Cost.TotalCostUSD != 3.3937170000000005 {
		t.Errorf("TotalCostUSD = %v", data.Cost.TotalCostUSD)
	}
	if data.Cost.TotalAPIDuration != 97152*time.Millisecond {
		t.Errorf("TotalAPIDuration = %v, want 97.152s", data.Cost.TotalAPIDuration)
	}
	if data.Cost.LinesAdded != 42 || data.Cost.LinesRemoved != 7 {
		t.Errorf("lines = +%d/-%d, want +42/-7", data.Cost.LinesAdded, data.Cost.LinesRemoved)
	}
	mu, ok := data.Cost.ModelUsage["claude-opus-5[1m]"]
	if !ok {
		t.Fatalf("ModelUsage = %v, want an entry for claude-opus-5[1m]", data.Cost.ModelUsage)
	}
	if mu.CacheReadInputTokens != 825790 || mu.CostUSD != 1.8650650000000002 {
		t.Errorf("ModelUsage = %+v", mu)
	}
}

// Timestamps run backwards: attachments carry their own creation time and
// system entries are appended retroactively. Times must come from the entries
// that own them, never from file position.
func TestTimesIgnoreFileOrder(t *testing.T) {
	data := parseFixture(t, "session.jsonl")

	// The newest assistant timestamp, though four assistant entries and a
	// retroactive api_error follow it in the file.
	if want := mustTime(t, "2026-08-26T10:45:54.987Z"); !data.LastResponseTime.Equal(want) {
		t.Errorf("LastResponseTime = %v, want %v", data.LastResponseTime, want)
	}
	// The cache anchor is the final user entry, which here is later than any
	// assistant entry — proof that neither can be inferred from the other.
	if want := mustTime(t, "2026-08-26T13:18:22.681Z"); !data.LastUserTime.Equal(want) {
		t.Errorf("LastUserTime = %v, want %v", data.LastUserTime, want)
	}
}

// The last two entries of edge_cases.jsonl are a <synthetic> one, carrying the
// newest timestamp in the file, and an interrupt sentinel, carrying a stale
// copy of an earlier usage object. Neither describes an API response, so the
// turn before them is the one that answered.
func TestServedModelSkipsSyntheticAndInterrupts(t *testing.T) {
	data := parseFixture(t, "edge_cases.jsonl")

	if data.ServedModel != "claude-haiku-4-5" {
		t.Errorf("ServedModel = %q, want claude-haiku-4-5", data.ServedModel)
	}
	if want := 98150; data.LastTurn.ContextTokens() != want {
		t.Errorf("LastTurn.ContextTokens() = %d, want %d (the last real turn)", data.LastTurn.ContextTokens(), want)
	}
	if data.CacheTTL != "1h" {
		t.Errorf("CacheTTL = %q, want 1h", data.CacheTTL)
	}
	// 09:03 is neither the last line's time (09:02:30) nor the newest in the
	// file (09:05, on the synthetic entry).
	if want := mustTime(t, "2026-08-27T09:03:00.000Z"); !data.LastResponseTime.Equal(want) {
		t.Errorf("LastResponseTime = %v, want %v", data.LastResponseTime, want)
	}
}

func TestCompactionBoundaries(t *testing.T) {
	data := parseFixture(t, "edge_cases.jsonl")

	want := CompactionStats{
		Total:  2,
		Manual: 1,
		Auto:   1,
		// cumulativeDroppedTokens is cumulative; the boundaries must not be summed.
		ReclaimedTokens: 210000,
		Last:            mustTime(t, "2026-08-27T09:04:00.000Z"),
	}
	if data.Compactions != want {
		t.Errorf("Compactions = %+v, want %+v", data.Compactions, want)
	}
}

// progress records are filtered out before Claude Code persists them and no
// real transcript contains one. The fixture carries one anyway, with its own
// usage object, to prove nothing routes on it.
func TestProgressRecordsContributeNothing(t *testing.T) {
	data := parseFixture(t, "edge_cases.jsonl")

	want := UsageStats{
		InputTokens:              210,
		OutputTokens:             960,
		CacheCreationInputTokens: 8000,
		CacheReadInputTokens:     281000,
		ThinkingTokens:           400,
		Responses:                4,
	}
	if data.UsageStats != want {
		t.Errorf("UsageStats = %+v, want %+v", data.UsageStats, want)
	}
	if data.PermissionMode != "plan" {
		t.Errorf("PermissionMode = %q, want plan", data.PermissionMode)
	}
}

// A tool label is cut by display width on a rune boundary. Cutting bytes
// leaves invalid UTF-8, which the terminal shows as a replacement character
// and the width budget then measures wrongly.
func TestToolContextCutsOnRuneBoundaries(t *testing.T) {
	data := parseFixture(t, "session.jsonl")

	if len(data.ActiveTools) == 0 {
		t.Fatal("no active tools")
	}
	got := data.ActiveTools[0].Context
	const full = "检查所有容器的健康状态并汇总输出到日志文件里面去然后重启服务"

	if !utf8.ValidString(got) {
		t.Fatalf("Context = %q is not valid UTF-8", got)
	}
	if !strings.HasSuffix(got, "…") {
		t.Errorf("Context = %q, want a truncated form of the command", got)
	}
	if !strings.HasPrefix(full, strings.TrimSuffix(got, "…")) {
		t.Errorf("Context = %q is not a prefix of %q", got, full)
	}
	if w := width(got); w > contextWidth {
		t.Errorf("width(%q) = %d, want <= %d", got, w, contextWidth)
	}
}

func TestClip(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{"short", "go test ./...", "go test ./..."},
		{"trimmed", "  make check\n", "make check"},
		{"exactly at the limit", strings.Repeat("a", contextWidth), strings.Repeat("a", contextWidth)},
		{"ascii", strings.Repeat("a", contextWidth+10), strings.Repeat("a", contextWidth-1) + "…"},
		{"wide runes", strings.Repeat("检", 40), strings.Repeat("检", (contextWidth-1)/2) + "…"},
		{"empty", "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := clip(tt.in)
			if got != tt.want {
				t.Errorf("clip(%q) = %q, want %q", tt.in, got, tt.want)
			}
			if w := width(got); w > contextWidth {
				t.Errorf("width(%q) = %d, want <= %d", got, w, contextWidth)
			}
		})
	}
}

// An oversize line is a tool result, and a damaged line is a crashed write.
// Either one costs itself; both together must not cost the parse, because the
// line stays in the append-only file for the rest of the session.
func TestOversizeAndDamagedLinesCostOnlyThemselves(t *testing.T) {
	clean := parseFixture(t, "session.jsonl")

	src, err := os.ReadFile(testdataPath("session.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	lines := bytes.Split(bytes.TrimSuffix(src, []byte("\n")), []byte("\n"))

	huge := []byte(`{"type":"user","message":{"role":"user","content":[{"type":"tool_result",` +
		`"tool_use_id":"toolu_x","content":"` + strings.Repeat("A", 6<<20) + `"}]}}`)
	damaged := lines[20][:len(lines[20])/2]

	var buf bytes.Buffer
	for i, l := range lines {
		buf.Write(l)
		buf.WriteByte('\n')
		if i == 30 {
			buf.Write(huge)
			buf.WriteByte('\n')
			buf.Write(damaged)
			buf.WriteByte('\n')
		}
	}
	path := filepath.Join(t.TempDir(), "damaged.jsonl")
	if err := os.WriteFile(path, buf.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}

	t.Setenv("HOME", t.TempDir())
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	got, err := Parse(path)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if got.SkippedLines != 2 {
		t.Errorf("SkippedLines = %d, want 2", got.SkippedLines)
	}
	got.SkippedLines = 0
	if !reflect.DeepEqual(got, clean) {
		t.Errorf("damaged parse lost data:\n got %+v\nwant %+v", got, clean)
	}
}

// A 466 KB tool result is ordinary; it must be parsed, not skipped, because it
// is what completes a tool call.
func TestLongLineIsParsed(t *testing.T) {
	line := `{"type":"assistant","timestamp":"2026-08-27T09:00:00.000Z","sessionId":"s",` +
		`"message":{"id":"msg_1","model":"claude-opus-4-8","role":"assistant","content":[` +
		`{"type":"tool_use","id":"toolu_1","name":"Write","input":{"file_path":"/tmp/x/big.txt","content":"` +
		strings.Repeat("B", 800<<10) + `"}}],"usage":{"input_tokens":5,"output_tokens":7,` +
		`"cache_creation_input_tokens":0,"cache_read_input_tokens":0}}}`

	path := filepath.Join(t.TempDir(), "long.jsonl")
	if err := os.WriteFile(path, []byte(line+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	t.Setenv("HOME", t.TempDir())
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	data, err := Parse(path)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if data.SkippedLines != 0 {
		t.Errorf("SkippedLines = %d, want 0", data.SkippedLines)
	}
	if data.ToolStats["Write"] != 1 {
		t.Errorf("ToolStats = %v, want one Write", data.ToolStats)
	}
	if len(data.ActiveTools) != 1 || data.ActiveTools[0].Context != "x/big.txt" {
		t.Errorf("ActiveTools = %+v", data.ActiveTools)
	}
}

func TestParseMissingFile(t *testing.T) {
	data, err := Parse(filepath.Join(t.TempDir(), "absent.jsonl"))
	if err != nil {
		t.Errorf("err = %v, want nil", err)
	}
	if data != nil {
		t.Errorf("data = %+v, want nil", data)
	}
}

func TestParseEmptyFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "empty.jsonl")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", t.TempDir())
	t.Setenv("CLAUDE_CONFIG_DIR", "")

	data, err := Parse(path)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if data == nil || data.ServedModel != "" || len(data.ActiveTools) != 0 {
		t.Errorf("data = %+v, want an empty result", data)
	}
}

// filterLines writes the lines of a fixture that mention needle to a temp file.
func filterLines(t *testing.T, fixture, needle string) string {
	t.Helper()
	src, err := os.ReadFile(testdataPath(fixture))
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	for _, l := range bytes.Split(src, []byte("\n")) {
		if bytes.Contains(l, []byte(needle)) {
			buf.Write(l)
			buf.WriteByte('\n')
		}
	}
	path := filepath.Join(t.TempDir(), "filtered.jsonl")
	if err := os.WriteFile(path, buf.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}
