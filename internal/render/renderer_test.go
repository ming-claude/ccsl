package render

import (
	"strings"
	"testing"
)

func TestRenderLine_Basic(t *testing.T) {
	elems := []RenderedElement{
		{Primary: "branch-main"},
		{Primary: "v1.2.3"},
	}
	got := RenderLine(elems, " | ", 0)
	if got == "" {
		t.Fatal("expected non-empty output")
	}
	if !strings.Contains(got, "branch-main") {
		t.Errorf("output %q missing 'branch-main'", got)
	}
	if !strings.Contains(got, "v1.2.3") {
		t.Errorf("output %q missing 'v1.2.3'", got)
	}
}

func TestRenderLine_WithSeparator(t *testing.T) {
	elems := []RenderedElement{
		{Primary: "left"},
		{Primary: "right"},
	}
	got := RenderLine(elems, " | ", 0)
	if !strings.Contains(got, " | ") {
		t.Errorf("output %q missing separator ' | '", got)
	}
}

func TestRenderLine_CustomSeparator(t *testing.T) {
	elems := []RenderedElement{
		{Primary: "aaa", SeparatorAfter: " -> "},
		{Primary: "bbb"},
		{Primary: "ccc"},
	}
	got := RenderLine(elems, " | ", 0)
	if !strings.Contains(got, " -> ") {
		t.Errorf("output %q missing custom separator ' -> '", got)
	}
	// The separator between bbb and ccc should be the default.
	// Strip the first part up to bbb to check.
	idx := strings.Index(got, "bbb")
	if idx < 0 {
		t.Fatalf("output %q missing 'bbb'", got)
	}
	rest := got[idx+len("bbb"):]
	if !strings.HasPrefix(rest, " | ") {
		t.Errorf("after 'bbb', expected default separator ' | ' but got %q", rest)
	}
}

func TestRenderLine_WidthBudget_Truncation(t *testing.T) {
	elems := []RenderedElement{
		{Primary: "short", Priority: 5},
		{Primary: "this-is-a-very-long-value-that-should-be-truncated", IsVariable: true, MinWidth: 8, Priority: 5},
	}
	// "short | this-is-a-very-long-value-that-should-be-truncated" = 5 + 3 + 50 = 58 display width
	got := RenderLine(elems, " | ", 30)
	stripped := StripANSI(got)
	w := DisplayWidth(stripped)
	if w > 30 {
		t.Errorf("display width %d exceeds budget 30, output: %q", w, stripped)
	}
	if !strings.Contains(stripped, "short") {
		t.Errorf("non-variable element 'short' should still be present, got: %q", stripped)
	}
	if !strings.Contains(stripped, "…") {
		t.Errorf("expected truncation ellipsis in output, got: %q", stripped)
	}
}

func TestRenderLine_WidthBudget_HideByPriority(t *testing.T) {
	elems := []RenderedElement{
		{Primary: "important", Priority: 10},
		{Primary: "optional-detail-that-is-long", Priority: 1},
	}
	// Total: "important | optional-detail-that-is-long" = 9 + 3 + 28 = 40
	// Budget only 12 — must hide the low-priority element.
	got := RenderLine(elems, " | ", 12)
	stripped := StripANSI(got)
	if !strings.Contains(stripped, "important") {
		t.Errorf("high-priority element should remain, got: %q", stripped)
	}
	if strings.Contains(stripped, "optional") {
		t.Errorf("low-priority element should be hidden, got: %q", stripped)
	}
}

func TestRenderLine_NilElements(t *testing.T) {
	got := RenderLine(nil, " | ", 80)
	if got != "" {
		t.Errorf("expected empty string for nil elements, got: %q", got)
	}

	got = RenderLine([]RenderedElement{}, " | ", 80)
	if got != "" {
		t.Errorf("expected empty string for empty slice, got: %q", got)
	}
}

func TestRenderLine_ZeroMaxWidth(t *testing.T) {
	elems := []RenderedElement{
		{Primary: "alpha"},
		{Primary: "beta"},
	}
	got := RenderLine(elems, " | ", 0)
	stripped := StripANSI(got)
	if !strings.Contains(stripped, "alpha") || !strings.Contains(stripped, "beta") {
		t.Errorf("zero maxWidth should mean unlimited, got: %q", stripped)
	}
}

func TestRenderLine_IconAndDetail(t *testing.T) {
	elems := []RenderedElement{
		{Icon: "🔥", Title: "Build", Primary: ":OK", Detail: "(3s)"},
	}
	got := RenderLine(elems, " | ", 0)
	stripped := StripANSI(got)
	// Expected: "🔥 Build:OK (3s)"
	if !strings.Contains(stripped, "🔥 Build:OK (3s)") {
		t.Errorf("unexpected output: %q", stripped)
	}
}

func TestRenderLine_ColorApplied(t *testing.T) {
	elems := []RenderedElement{
		{Primary: "colored", Color: "red"},
	}
	got := RenderLine(elems, "", 0)
	if !strings.Contains(got, "\x1b[31m") {
		t.Errorf("expected ANSI red code in output, got: %q", got)
	}
	if !strings.Contains(got, "\x1b[0m") {
		t.Errorf("expected ANSI reset in output, got: %q", got)
	}
}

// TestRenderAllLines_BlockTheme_UniformWidth verifies that all lines in a
// block-themed output have identical display width due to trailing fill.
func TestRenderAllLines_BlockTheme_UniformWidth(t *testing.T) {
	lines := [][]RenderedElement{
		{
			{Primary: "ABCDE", Color: "#ffffff", BgColor: "#aa0000", Priority: 10},
			{Primary: "XY", Color: "#ffffff", BgColor: "#00aa00", Priority: 8},
		},
		{
			{Primary: "AB", Color: "#ffffff", BgColor: "#aa0000", Priority: 10},
			{Primary: "XYZW", Color: "#ffffff", BgColor: "#00aa00", Priority: 8},
		},
	}
	result, _ := RenderAllLines(lines, " ", 0)
	if len(result) != 2 {
		t.Fatalf("expected 2 lines, got %d", len(result))
	}
	w0 := DisplayWidth(StripANSI(result[0]))
	w1 := DisplayWidth(StripANSI(result[1]))
	if w0 != w1 {
		t.Errorf("lines should have equal display width: %d vs %d", w0, w1)
	}
}

// TestRenderAllLines_PlainTheme_Unchanged verifies non-block themes get
// separator alignment but no trailing fill (widths may still differ).
func TestRenderAllLines_PlainTheme_Unchanged(t *testing.T) {
	lines := [][]RenderedElement{
		{
			{Primary: "ABC", Color: "red", Priority: 10},
			{Primary: "XY", Color: "blue", Priority: 8},
		},
		{
			{Primary: "A", Color: "red", Priority: 10},
		},
	}
	result, _ := RenderAllLines(lines, " | ", 0)
	if len(result) != 2 {
		t.Fatalf("expected 2 lines, got %d", len(result))
	}
	// Plain theme: each line should just be elements joined by separator.
	for _, line := range result {
		if line == "" {
			t.Error("expected non-empty line for plain theme")
		}
	}
	// No trailing fill: widths should differ.
	w0 := DisplayWidth(StripANSI(result[0]))
	w1 := DisplayWidth(StripANSI(result[1]))
	if w0 == w1 {
		t.Errorf("plain theme lines should have different widths (no trailing fill), both %d", w0)
	}
}

// TestRenderAllLines_SingleLine verifies single-line input produces no
// alignment or trailing fill.
func TestRenderAllLines_SingleLine(t *testing.T) {
	lines := [][]RenderedElement{
		{
			{Primary: "test", Color: "#ffffff", BgColor: "#aa0000", Priority: 10},
		},
	}
	result, _ := RenderAllLines(lines, " ", 0)
	if len(result) != 1 {
		t.Fatalf("expected 1 line, got %d", len(result))
	}
	stripped := StripANSI(result[0])
	if strings.Contains(stripped, "  ") {
		t.Errorf("single line should have no padding spaces, got: %q", stripped)
	}
}

// TestRenderAllLines_MaxWidthRespected verifies all lines respect maxWidth
// even with alignment and trailing fill.
func TestRenderAllLines_MaxWidthRespected(t *testing.T) {
	lines := [][]RenderedElement{
		{
			{Primary: "ABCDEFGH", Color: "#ffffff", BgColor: "#aa0000", Priority: 10},
			{Primary: "XY", Color: "#ffffff", BgColor: "#00aa00", Priority: 8},
		},
		{
			{Primary: "A", Color: "#ffffff", BgColor: "#aa0000", Priority: 10},
			{Primary: "B", Color: "#ffffff", BgColor: "#00aa00", Priority: 8},
		},
	}
	maxW := 20
	result, _ := RenderAllLines(lines, " ", maxW)
	for i, line := range result {
		w := DisplayWidth(StripANSI(line))
		if w > maxW {
			t.Errorf("line %d width %d exceeds maxWidth %d", i, w, maxW)
		}
	}
}

// blockElem is a block-themed element with a renderable background.
func blockElem(text string, priority int) RenderedElement {
	return RenderedElement{Primary: text, Color: "#282c34", BgColor: "#c678dd", Priority: priority}
}

// The width the budget reasons about must be the width the assembler emits.
// Three models used to disagree here by up to six columns, spending budget on
// separators the assembler never writes between merged same-background
// elements.
func TestLineWidth_MatchesAssembledOutput(t *testing.T) {
	cases := []struct {
		name  string
		elems []RenderedElement
		sep   string
	}{
		{"merged same background", []RenderedElement{
			blockElem("aa", 5), blockElem("bb", 5), blockElem("cc", 5),
		}, " │ "},
		{"alternating backgrounds", []RenderedElement{
			blockElem("aa", 5),
			{Primary: "bb", Color: "#282c34", BgColor: "#98c379", Priority: 5},
			blockElem("cc", 5),
		}, " │ "},
		{"plain text", []RenderedElement{
			{Primary: "aa", Priority: 5}, {Primary: "bb", Priority: 5},
		}, " | "},
		{"mixed block and plain", []RenderedElement{
			blockElem("aa", 5), {Primary: "bb", Priority: 5}, blockElem("cc", 5),
		}, " "},
		{"custom separator", []RenderedElement{
			{Primary: "aa", SeparatorAfter: " -> ", Priority: 5}, {Primary: "bb", Priority: 5},
		}, " | "},
		{"progress bar keeps its track", []RenderedElement{
			blockElem(ProgressBar(20, 10), 5), blockElem("20%", 5),
		}, " "},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			b := budgetLine(tc.elems, tc.sep, 0)
			want := lineWidth(tc.elems, b.widths, nil, b.visible, tc.sep)
			got := DisplayWidth(RenderLine(tc.elems, tc.sep, 0))
			if got != want {
				t.Errorf("assembled width %d, budget model said %d", got, want)
			}
		})
	}
}

// Three same-background elements assemble into one block with two-space glue
// and no separators, which is six columns narrower than a separator between
// every pair.
func TestRenderLine_MergedBlockDropsSeparators(t *testing.T) {
	elems := []RenderedElement{blockElem("aa", 5), blockElem("bb", 5), blockElem("cc", 5)}
	got := RenderLine(elems, " │ ", 0)
	if w := DisplayWidth(got); w != 12 {
		t.Errorf("width %d, want 12: %q", w, StripANSI(got))
	}
	if text := StripANSI(got); text != " aa  bb  cc " {
		t.Errorf("visible text %q, want %q", text, " aa  bb  cc ")
	}
}

// A block render must not overshoot the budget by ColorizeBlock's two padding
// columns, which used to happen on every truncating block render.
func TestRenderLine_BlockTruncationRespectsBudget(t *testing.T) {
	elems := []RenderedElement{
		blockElem("Opus 4.6", 10),
		{Primary: "/very/long/path/to/a/directory", Color: "#282c34", BgColor: "#3c404d",
			Priority: 2, IsVariable: true, MinWidth: 6},
	}
	for _, maxWidth := range []int{14, 16, 20, 24, 30} {
		got := RenderLine(elems, " ", maxWidth)
		if w := DisplayWidth(got); w > maxWidth {
			t.Errorf("maxWidth %d: width %d, output %q", maxWidth, w, got)
		}
		if !strings.HasSuffix(got, reset) {
			t.Errorf("maxWidth %d: line does not end with a reset: %q", maxWidth, got)
		}
	}
}

// A line whose most important element alone exceeds the budget must degrade to
// a truncated element, never to nothing.
func TestRenderLine_NeverBlanksOversizedElement(t *testing.T) {
	elems := []RenderedElement{
		blockElem("Opus 4.7 (1M | xhigh)", 10),
		{Primary: "extra", Priority: 1},
	}
	for maxWidth := 3; maxWidth <= 25; maxWidth++ {
		got := RenderLine(elems, " ", maxWidth)
		if strings.TrimSpace(StripANSI(got)) == "" {
			t.Fatalf("maxWidth %d rendered nothing", maxWidth)
		}
		if w := DisplayWidth(got); w > maxWidth {
			t.Errorf("maxWidth %d: width %d, output %q", maxWidth, w, got)
		}
	}
}

// Assembly must not reconstruct element text by stripping and trimming the
// colorized string: a progress bar's unfilled track is trailing spaces, and an
// inline hyperlink is an escape sequence. Both used to be deleted.
func TestRenderLine_PreservesTrackAndLink(t *testing.T) {
	bar := ProgressBar(20, 10)
	elems := []RenderedElement{
		blockElem(bar, 10),
		blockElem(Hyperlink("PR #42", "https://github.com/o/r/pull/42"), 8),
	}
	got := RenderLine(elems, " ", 0)
	if !strings.Contains(got, bar) {
		t.Errorf("progress bar track was mangled: %q", StripANSI(got))
	}
	if !strings.Contains(got, "https://github.com/o/r/pull/42") {
		t.Errorf("hyperlink was stripped: %q", got)
	}
	// One merged block: 2 inset + 10 bar + 2 glue + 6 label.
	if w := DisplayWidth(got); w != 20 {
		t.Errorf("width %d, want 20", w)
	}
}

// An element with nothing to render must not leave an empty coloured block or
// a dangling separator behind.
func TestRenderLine_SkipsEmptyElements(t *testing.T) {
	elems := []RenderedElement{
		blockElem("", 10),
		{Primary: "value", Color: "#282c34", BgColor: "#98c379", Priority: 8},
	}
	got := RenderLine(elems, " │ ", 0)
	if text := StripANSI(got); text != " value " {
		t.Errorf("visible text %q, want %q", text, " value ")
	}
}

// Claude Code deletes empty lines from our output, so emitting one would shift
// every row below it up.
func TestRenderAllLines_DropsBlankLines(t *testing.T) {
	lines := [][]RenderedElement{
		{blockElem("first", 10)},
		{},
		{{Primary: "", Priority: 5}},
		{blockElem("last", 10)},
	}
	result, _ := RenderAllLines(lines, " ", 0)
	if len(result) != 2 {
		t.Fatalf("expected 2 rendered lines, got %d: %q", len(result), result)
	}
	if !strings.Contains(result[0], "first") || !strings.Contains(result[1], "last") {
		t.Errorf("wrong lines survived: %q", result)
	}
}

// Every line must respect the budget across the whole width range, with the
// alignment padding and trailing fill included.
func TestRenderAllLines_WidthBudgetHolds(t *testing.T) {
	lines := [][]RenderedElement{
		{
			blockElem("Opus 4.6", 10),
			{Primary: "~/src/github.com/o/r", Color: "#282c34", BgColor: "#3c404d",
				Priority: 6, IsVariable: true, MinWidth: 8},
			{Primary: "main", Color: "#282c34", BgColor: "#98c379", Priority: 8},
		},
		{
			{Primary: ProgressBar(78, 10) + " 78%", Color: "#282c34", BgColor: "#283d60", Priority: 10},
			{Primary: "12.3k", Color: "#282c34", BgColor: "#1e4545", Priority: 6},
			{Primary: "$0.42", Color: "#282c34", BgColor: "#4a3818", Priority: 8},
		},
	}
	for maxWidth := 10; maxWidth <= 80; maxWidth++ {
		result, _ := RenderAllLines(lines, " ", maxWidth)
		if len(result) == 0 {
			t.Fatalf("maxWidth %d produced no output at all", maxWidth)
		}
		for i, line := range result {
			if w := DisplayWidth(line); w > maxWidth {
				t.Errorf("maxWidth %d: line %d width %d: %q", maxWidth, i, w, line)
			}
			if !strings.HasSuffix(line, reset) {
				t.Errorf("maxWidth %d: line %d leaves styling open: %q", maxWidth, i, line)
			}
		}
	}
}
