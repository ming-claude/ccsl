package segment

import (
	"strconv"

	"github.com/ming-claude/ccsl/internal/render"
)

// PRNumberSegment displays the open pull request for the current branch,
// hyperlinked to it. GitLab numbers merge requests in their own sequence, so
// they carry a "!" the way GitLab itself writes them.
type PRNumberSegment struct{}

func (s *PRNumberSegment) Name() string { return "pr_number" }

func (s *PRNumberSegment) Render(ctx *RenderContext) *SegmentOutput {
	if ctx.Stdin == nil || ctx.Stdin.PR == nil || ctx.Stdin.PR.Number <= 0 {
		return nil
	}
	pr := ctx.Stdin.PR

	sigil := "#"
	if pr.IsMergeRequest() {
		sigil = "!"
	}
	text := sigil + strconv.Itoa(pr.Number)
	if pr.URL != "" {
		text = render.Hyperlink(text, pr.URL)
	}
	return &SegmentOutput{Primary: text}
}
