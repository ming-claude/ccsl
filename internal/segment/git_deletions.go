package segment

import (
	"fmt"
)

// GitDeletionsSegment displays the number of deleted lines in the working tree.
type GitDeletionsSegment struct{}

func (s *GitDeletionsSegment) Name() string { return "git_deletions" }

func (s *GitDeletionsSegment) Render(ctx *RenderContext) *SegmentOutput {
	gitData := ctx.Git
	if gitData == nil || gitData.Deletions == 0 {
		return nil
	}
	return &SegmentOutput{Primary: fmt.Sprintf("-%d", gitData.Deletions)}
}
