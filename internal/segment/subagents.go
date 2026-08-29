package segment

import "strconv"

// SubagentsSegment shows how many subagents are still working.
//
// Claude Code stopped interleaving subagent turns into the main transcript, so
// a fleet of agents is otherwise invisible from the status line — the session
// looks idle while a dozen of them run. The count comes from their lifecycle
// journals, which are cheap to read.
type SubagentsSegment struct{}

func (s *SubagentsSegment) Name() string { return "subagents" }

func (s *SubagentsSegment) Render(ctx *RenderContext) *SegmentOutput {
	st := ctx.Subagents
	if st.Running == 0 {
		// Finished agents are session history, not live status; the activity
		// group is where a total would belong.
		return nil
	}
	text := strconv.Itoa(st.Running)
	if st.Total() > st.Running {
		text += "/" + strconv.Itoa(st.Total())
	}
	return &SegmentOutput{Primary: "⚙ " + text}
}
