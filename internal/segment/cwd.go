package segment

import (
	"strings"
)

// CWDSegment displays the last N path components of the current working directory.
type CWDSegment struct{}

func (s *CWDSegment) Name() string { return "cwd" }

func (s *CWDSegment) Render(ctx *RenderContext) *SegmentOutput {
	dir := ctx.Stdin.Dir()
	if dir == "" {
		return nil
	}
	return &SegmentOutput{
		Primary:    lastNComponents(dir, 2),
		IsVariable: true,
		MinWidth:   12,
	}
}

// lastNComponents returns the last n path components of a path.
func lastNComponents(path string, n int) string {
	// Clean trailing slash.
	path = strings.TrimRight(path, "/")
	if path == "" {
		return "/"
	}
	parts := strings.Split(path, "/")
	if n >= len(parts) {
		return path
	}
	return strings.Join(parts[len(parts)-n:], "/")
}
