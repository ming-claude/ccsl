package segment

import (
	"fmt"
)

// GitInsertionsSegment displays the number of inserted lines in the working tree.
type GitInsertionsSegment struct{}

func (s *GitInsertionsSegment) Name() string { return "git_insertions" }

func (s *GitInsertionsSegment) Render(ctx *RenderContext) *SegmentOutput {
	gitData := ctx.Git
	if gitData == nil || gitData.Insertions == 0 {
		return nil
	}
	return &SegmentOutput{Primary: fmt.Sprintf("+%d", gitData.Insertions)}
}
