package segment

import (
	"fmt"
)

// SkillsSegment displays the most recent skill name and total count.
type SkillsSegment struct{}

func (s *SkillsSegment) Name() string { return "skills" }

func (s *SkillsSegment) Render(ctx *RenderContext) *SegmentOutput {
	td := ctx.Transcript
	if td == nil || len(td.Skills) == 0 {
		return nil
	}

	latest := td.Skills[len(td.Skills)-1]
	if len(td.Skills) > 1 {
		return &SegmentOutput{Primary: fmt.Sprintf("%s (%d)", latest, len(td.Skills))}
	}

	return &SegmentOutput{Primary: latest}
}
