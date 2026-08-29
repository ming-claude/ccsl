package segment

import (
	"github.com/ming-claude/ccsl/internal/input"
)

// reviewBadges maps a pull request's review state to the text and colour that
// carry its meaning. The colour travels on SegmentOutput.Color because the
// state, not the theme, decides whether this badge is good news.
var reviewBadges = map[string]struct {
	text  string
	color string
}{
	input.ReviewApproved:         {"approved", "#3fb950"},
	input.ReviewChangesRequested: {"changes", "#f85149"},
	input.ReviewPending:          {"pending", "#d29922"},
	input.ReviewDraft:            {"draft", "#8b949e"},
}

// PRReviewSegment displays the review state of the open pull request.
type PRReviewSegment struct{}

func (s *PRReviewSegment) Name() string { return "pr_review" }

func (s *PRReviewSegment) Render(ctx *RenderContext) *SegmentOutput {
	if ctx.Stdin == nil || ctx.Stdin.PR == nil {
		return nil
	}
	badge, ok := reviewBadges[ctx.Stdin.PR.ReviewState]
	if !ok {
		return nil
	}
	return &SegmentOutput{Primary: badge.text, Color: badge.color}
}
