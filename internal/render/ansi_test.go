package render

import "testing"

func TestColorize(t *testing.T) {
	tests := []struct {
		name  string
		text  string
		color string
		want  string
	}{
		{"named red", "hello", "red", "\x1b[31mhello\x1b[0m"},
		{"named green", "ok", "green", "\x1b[32mok\x1b[0m"},
		{"named dim", "faint", "dim", "\x1b[2mfaint\x1b[0m"},
		{"hex color", "hi", "#ff0000", "\x1b[38;2;255;0;0mhi\x1b[0m"},
		{"hex mixed case", "hi", "#00ff00", "\x1b[38;2;0;255;0mhi\x1b[0m"},
		{"256 color", "x", "123", "\x1b[38;5;123mx\x1b[0m"},
		{"256 color zero", "x", "0", "\x1b[38;5;0mx\x1b[0m"},
		{"empty text", "", "red", ""},
		{"empty color", "hello", "", "hello"},
		{"both empty", "", "", ""},
		{"invalid color name", "hi", "nope", "hi"},
		{"invalid hex", "hi", "#zzzzzz", "hi"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := Colorize(tt.text, tt.color)
			if got != tt.want {
				t.Errorf("Colorize(%q, %q) = %q, want %q", tt.text, tt.color, got, tt.want)
			}
		})
	}
}

func TestProgressBar(t *testing.T) {
	tests := []struct {
		name    string
		percent int
		width   int
		want    string
	}{
		// Borderless: width = total bar columns (no caps).
		{"50 percent w10", 50, 10, "█████     "},
		{"0 percent w10", 0, 10, "          "},
		{"100 percent w10", 100, 10, "██████████"},
		{"negative clamped", -10, 10, "          "},
		{"over 100 clamped", 150, 10, "██████████"},
		{"too small width", 50, 0, ""},
		// Fractional block precision.
		{"16 percent w10", 16, 10, "█▌        "},
		{"5 percent w10", 5, 10, "▌         "},
		{"99 percent w10", 99, 10, "█████████▉"},
		{"33 percent w10", 33, 10, "███▎      "},
		{"1 percent w10", 1, 10, "          "},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := ProgressBar(tt.percent, tt.width)
			if got != tt.want {
				t.Errorf("ProgressBar(%d, %d) = %q, want %q", tt.percent, tt.width, got, tt.want)
			}
		})
	}
}

func TestColorizeBlock(t *testing.T) {
	tests := []struct {
		name string
		text string
		fg   string
		bg   string
		want string
	}{
		{
			"fg+bg hex",
			"hello",
			"#282c34",
			"#c678dd",
			"\x1b[48;2;198;120;221m\x1b[38;2;40;44;52m hello \x1b[0m",
		},
		{
			"no bg falls back to fg-only",
			"hello",
			"red",
			"",
			"\x1b[31mhello\x1b[0m",
		},
		{
			"empty text",
			"",
			"red",
			"blue",
			"",
		},
		{
			"bg only, no fg",
			"hello",
			"",
			"#c678dd",
			"\x1b[48;2;198;120;221m hello \x1b[0m",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := ColorizeBlock(tt.text, tt.fg, tt.bg)
			if got != tt.want {
				t.Errorf("ColorizeBlock(%q, %q, %q) = %q, want %q", tt.text, tt.fg, tt.bg, got, tt.want)
			}
		})
	}
}

func TestHyperlink(t *testing.T) {
	link := Hyperlink("PR #42", "https://github.com/o/r/pull/42")
	want := "\x1b]8;;https://github.com/o/r/pull/42\x1b\\PR #42\x1b]8;;\x1b\\"
	if link != want {
		t.Errorf("Hyperlink = %q, want %q", link, want)
	}
	if got := DisplayWidth(link); got != 6 {
		t.Errorf("DisplayWidth(link) = %d, want 6 (the label only)", got)
	}
	if got := StripANSI(link); got != "PR #42" {
		t.Errorf("StripANSI(link) = %q, want %q", got, "PR #42")
	}
}

func TestHyperlink_Degenerate(t *testing.T) {
	if got := Hyperlink("PR #42", ""); got != "PR #42" {
		t.Errorf("no url should return text unchanged, got %q", got)
	}
	if got := Hyperlink("", "https://x"); got != "" {
		t.Errorf("no text should return text unchanged, got %q", got)
	}
}

// A URL carrying control bytes must not be able to terminate the OSC sequence
// early and spill the rest of the URL onto the status line as visible text.
func TestHyperlink_StripsControlBytes(t *testing.T) {
	link := Hyperlink("x", "https://e.io/\x07evil\x1b\\more")
	if got := DisplayWidth(link); got != 1 {
		t.Errorf("DisplayWidth = %d, want 1; sequence leaked visible text: %q", got, link)
	}
	if got := StripANSI(link); got != "x" {
		t.Errorf("StripANSI = %q, want %q", got, "x")
	}
}
