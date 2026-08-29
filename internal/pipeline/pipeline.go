package pipeline

import (
	"github.com/ming-claude/ccsl/internal/config"
	"github.com/ming-claude/ccsl/internal/render"
	"github.com/ming-claude/ccsl/internal/segment"
)

// BuildElements turns the configured rows of group names into renderable
// elements: it looks each group up in the registry, renders it, and pairs the
// result with the group's icon, priority and theme colour.
//
// A row whose groups all decline to render yields an empty element slice. The
// renderer drops those rows rather than emitting a blank one, because Claude
// Code deletes empty lines from our output and every later row would shift up.
func BuildElements(
	lines [][]string,
	registry *segment.Registry,
	ctx *segment.RenderContext,
	cfg *config.Config,
	styleMode segment.StyleMode,
) [][]render.RenderedElement {
	allElements := make([][]render.RenderedElement, 0, len(lines))

	for _, line := range lines {
		elements := make([]render.RenderedElement, 0, len(line))

		for _, groupName := range line {
			if ctx.Disabled[groupName] {
				continue
			}
			g := registry.Get(groupName)
			if g == nil {
				continue
			}
			out := g.Render(ctx)
			if out == nil {
				continue
			}

			color := cfg.ColorFor(groupName)
			fg := color.Fg
			// A segment that colours itself by meaning outranks the theme:
			// a review-state badge is only useful if its colour tracks state.
			if out.Color != "" {
				fg = out.Color
			}

			elements = append(elements, render.RenderedElement{
				Icon:       g.DefaultIcon(styleMode),
				Title:      g.DefaultTitle(),
				Primary:    out.Primary,
				Detail:     out.Detail,
				Color:      fg,
				BgColor:    color.Bg,
				Priority:   g.DefaultPriority(),
				IsVariable: out.IsVariable,
				MinWidth:   out.MinWidth,
			})
		}

		allElements = append(allElements, elements)
	}

	return allElements
}
