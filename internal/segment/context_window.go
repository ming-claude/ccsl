package segment

import (
	"math"

	"github.com/ming-claude/ccsl/internal/autocompact"
	"github.com/ming-claude/ccsl/internal/input"
)

// contextWindow returns the window context usage is measured against and the
// percentage of it in use. Claude Code reports both against the model's full
// window; when an auto-compact window caps the session below that, usage is
// re-measured against the cap, the size the session actually compacts at.
func contextWindow(cw *input.ContextWindow, ac *autocompact.Window) (size, pct int) {
	size, pct = cw.ContextWindowSize, cw.UsedPercentage
	if ac == nil || (size > 0 && ac.Tokens >= size) {
		return size, pct
	}
	size = ac.Tokens
	// Same basis as Claude Code's used_percentage: the last request's input
	// side (input + cache writes + cache reads), output excluded.
	pct = int(math.Round(float64(cw.TotalInputTokens) * 100 / float64(size)))
	return size, min(max(pct, 0), 100)
}
