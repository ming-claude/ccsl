package segment

import (
	"fmt"

	"github.com/ming-claude/ccsl/internal/render"
)

// TodoProgressSegment displays the task in progress and how far the list has got.
type TodoProgressSegment struct{}

func (s *TodoProgressSegment) Name() string { return "todo_progress" }

func (s *TodoProgressSegment) Render(ctx *RenderContext) *SegmentOutput {
	td := ctx.Transcript
	if td == nil || len(td.Tasks) == 0 {
		return nil
	}

	progress := fmt.Sprintf("(%d/%d)", td.TasksDone, len(td.Tasks))
	active := td.ActiveTask()
	if active == nil {
		return &SegmentOutput{Primary: progress}
	}

	// ActiveForm is the phrasing written for exactly this display.
	subject := active.ActiveForm
	if subject == "" {
		subject = active.Subject
	}
	return &SegmentOutput{
		Primary:    subject + " " + progress,
		IsVariable: true,
		MinWidth:   render.DisplayWidth(progress),
	}
}
