package render

import "testing"

func BenchmarkDisplayWidth_ASCII(b *testing.B) {
	s := "the quick brown fox jumps over"
	b.ResetTimer()
	for b.Loop() {
		DisplayWidth(s)
	}
}

func BenchmarkDisplayWidth_CJK(b *testing.B) {
	s := "你好世界测试用例中文字符串宽"
	b.ResetTimer()
	for b.Loop() {
		DisplayWidth(s)
	}
}

func BenchmarkDisplayWidth_ANSI(b *testing.B) {
	s := "\x1b[31mhello\x1b[0m \x1b[32mworld\x1b[0m \x1b[1m\x1b[34mbold blue\x1b[0m"
	b.ResetTimer()
	for b.Loop() {
		DisplayWidth(s)
	}
}

func BenchmarkDisplayWidth_OSC8(b *testing.B) {
	s := "\x1b[38;5;123m" + Hyperlink("PR #4242", "https://github.com/owner/repo/pull/4242") + "\x1b[0m"
	b.ResetTimer()
	for b.Loop() {
		DisplayWidth(s)
	}
}

func BenchmarkTruncate(b *testing.B) {
	s := ColorizeBlock("~/src/github.com/owner/repo/internal/render", "#282c34", "#3c404d")
	b.ResetTimer()
	for b.Loop() {
		Truncate(s, 20)
	}
}

func BenchmarkRenderAllLines(b *testing.B) {
	lines := [][]RenderedElement{
		{
			{Primary: "Opus 4.6", Color: "#282c34", BgColor: "#c678dd", Priority: 10},
			{Primary: "~/src/github.com/owner/repo", Color: "#282c34", BgColor: "#3c404d",
				Priority: 6, IsVariable: true, MinWidth: 8},
			{Primary: "main", Color: "#282c34", BgColor: "#98c379", Priority: 8},
		},
		{
			{Primary: ProgressBar(78, 10) + " 78%", Color: "#282c34", BgColor: "#283d60", Priority: 10},
			{Primary: "12.3k", Color: "#282c34", BgColor: "#1e4545", Priority: 6},
			{Primary: "$0.42", Color: "#282c34", BgColor: "#4a3818", Priority: 8},
		},
		{
			{Primary: "5h: 82%", Color: "#282c34", BgColor: "#4a3020", Priority: 6},
			{Primary: "Wk: $4.20", Color: "#282c34", BgColor: "#1a3048", Priority: 6},
			{Primary: "v2.1.90", Color: "#282c34", BgColor: "#2e3038", Priority: 4},
		},
	}
	b.ResetTimer()
	for b.Loop() {
		RenderAllLines(lines, " ", 78)
	}
}
