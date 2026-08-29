package segment

import (
	"strings"

	"github.com/ming-claude/ccsl/internal/render"
)

// UpgradeHintSegment shows that a newer Claude Code is published, comparing the
// running version against the dist-tag for the channel the user tracks.
type UpgradeHintSegment struct{}

func (s *UpgradeHintSegment) Name() string { return "upgrade" }

func (s *UpgradeHintSegment) Render(ctx *RenderContext) *SegmentOutput {
	vi := ctx.NpmVersion
	if vi == nil || !vi.HasUpdate {
		return nil
	}
	channel := vi.Channel
	if channel == "" {
		channel = "latest"
	}
	core := vi.Latest
	if ctx.Stdin != nil && ctx.Stdin.Version != "" {
		core = ctx.Stdin.Version + " \u2b06 " + stripCommonVersionPrefix(ctx.Stdin.Version, vi.Latest)
	}
	return &SegmentOutput{
		Primary:    core + " (" + channel + ")",
		IsVariable: true,
		MinWidth:   render.DisplayWidth(core),
	}
}

// stripCommonVersionPrefix returns latest with leading dot-separated segments
// that match current removed. Compression only applies when the shared prefix
// covers at least major.minor (>= 2 segments) and one segment of latest still
// remains, so a major/minor bump is never displayed in a shape that looks like
// a patch bump.
func stripCommonVersionPrefix(current, latest string) string {
	if current == "" {
		return latest
	}
	cur := strings.Split(current, ".")
	lat := strings.Split(latest, ".")
	common := 0
	for i := 0; i < len(cur) && i < len(lat); i++ {
		if cur[i] != lat[i] {
			break
		}
		common++
	}
	if common < 2 || common >= len(lat) {
		return latest
	}
	return strings.Join(lat[common:], ".")
}
