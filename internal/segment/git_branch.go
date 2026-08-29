package segment

import (
	"fmt"
	"strings"
)

// GitBranchSegment displays the current git branch name and ahead/behind counts.
type GitBranchSegment struct{}

func (s *GitBranchSegment) Name() string { return "git_branch" }

func (s *GitBranchSegment) Render(ctx *RenderContext) *SegmentOutput {
	gitData := ctx.Git
	if gitData == nil || gitData.Branch == "" {
		return nil
	}

	out := &SegmentOutput{Primary: gitData.Branch}

	if gitData.HasRemote {
		var parts []string
		if gitData.Ahead > 0 {
			parts = append(parts, fmt.Sprintf("↑%d", gitData.Ahead))
		}
		if gitData.Behind > 0 {
			parts = append(parts, fmt.Sprintf("↓%d", gitData.Behind))
		}
		if len(parts) > 0 {
			out.Detail = strings.Join(parts, " ")
		}
	}

	return out
}
