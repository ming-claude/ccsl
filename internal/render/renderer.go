package render

import "strings"

// RenderedElement is a single segment's rendered output ready for line assembly.
type RenderedElement struct {
	Icon           string
	Title          string
	Primary        string
	Detail         string
	Color          string // foreground color
	BgColor        string // background color (empty = text-only, no block)
	SeparatorAfter string // overrides default separator; empty = use default
	Priority       int    // 1-10, higher = kept longer when over budget
	MinWidth       int    // minimum text width before hiding (variable-width only)
	IsVariable     bool   // can be truncated
}

const (
	// blockInset is the number of columns ColorizeBlock adds around its text:
	// one padding space on each side.
	blockInset = 2

	// mergeGlue separates two elements merged into one background block, so a
	// merged block costs exactly the same columns as the same elements
	// rendered as adjacent blocks.
	mergeGlue      = "  "
	mergeGlueWidth = len(mergeGlue) // ASCII: bytes are columns
)

// buildElementText builds the plain text for an element: "{icon} {title}{primary}{ detail}".
// Empty parts are skipped. Spacing rules:
//   - icon gets a trailing space if anything follows
//   - title and primary are concatenated directly
//   - detail gets a leading space
func buildElementText(e RenderedElement) string {
	var b strings.Builder

	if e.Icon != "" {
		b.WriteString(e.Icon)
		if e.Title != "" || e.Primary != "" || e.Detail != "" {
			b.WriteByte(' ')
		}
	}

	b.WriteString(e.Title)
	b.WriteString(e.Primary)

	if e.Detail != "" {
		b.WriteByte(' ')
		b.WriteString(e.Detail)
	}

	return b.String()
}

// separatorAfter returns the separator the assembler writes after element idx.
func separatorAfter(elements []RenderedElement, idx int, defaultSep string) string {
	if elements[idx].SeparatorAfter != "" {
		return elements[idx].SeparatorAfter
	}
	return defaultSep
}

// blockWidth returns the display width of one assembled colour block: its
// elements and their alignment padding, the glue between merged elements, and
// ColorizeBlock's inset when the block is painted. widths are raw
// (uncolorized) element widths; pads may be nil.
func blockWidth(blk colorBlock, widths, pads []int) int {
	w := 0
	for i, idx := range blk.indices {
		if i > 0 {
			w += mergeGlueWidth
		}
		w += widths[idx]
		if pads != nil {
			w += pads[idx]
		}
	}
	if blk.bgColor != "" {
		w += blockInset
	}
	return w
}

// placedBlock is a merged colour block together with the column at which it
// ends once the line is assembled.
type placedBlock struct {
	colorBlock
	end int
}

// layoutLine is the single authority on the geometry of an assembled line: it
// decomposes the line into the same colour blocks assemble writes and walks
// them, counting the inter-block separators and nothing else. Budgeting,
// alignment and assembly all measure through it, so no two of them can
// disagree about how wide a line is.
func layoutLine(elements []RenderedElement, widths, pads []int, visible []bool, defaultSep string) []placedBlock {
	blocks := mergeSameColorBlocks(elements, visible)
	placed := make([]placedBlock, 0, len(blocks))
	pos := 0
	for bi, blk := range blocks {
		if bi > 0 {
			prev := blocks[bi-1].indices
			pos += DisplayWidth(separatorAfter(elements, prev[len(prev)-1], defaultSep))
		}
		pos += blockWidth(blk, widths, pads)
		placed = append(placed, placedBlock{colorBlock: blk, end: pos})
	}
	return placed
}

// lineWidth returns the display width of the line assemble would emit.
func lineWidth(elements []RenderedElement, widths, pads []int, visible []bool, defaultSep string) int {
	placed := layoutLine(elements, widths, pads, visible, defaultSep)
	if len(placed) == 0 {
		return 0
	}
	return placed[len(placed)-1].end
}

// budgetResult is the per-line state produced by budgetLine: each element's
// plain text after truncation, its display width, and which elements survive.
// The text is kept raw so assembly can colorize it directly instead of
// reconstructing it from colorized output, which would destroy meaningful
// spaces (a progress bar's unfilled track) and any inline escape.
type budgetResult struct {
	raws    []string
	widths  []int
	visible []bool
}

// truncate cuts element i down to target display columns.
func (b *budgetResult) truncate(i, target int) {
	if target < 0 {
		target = 0
	}
	if target >= b.widths[i] {
		return
	}
	b.raws[i] = Truncate(b.raws[i], target)
	b.widths[i] = DisplayWidth(b.raws[i])
}

// budgetLine builds each element's text and fits the line into maxWidth:
// variable-width elements are truncated down to their MinWidth, then elements
// are hidden by ascending priority. At least one element always survives — a
// line that cannot fit its most important element is truncated, never blanked.
// maxWidth <= 0 means unlimited.
func budgetLine(elements []RenderedElement, defaultSep string, maxWidth int) budgetResult {
	b := budgetResult{
		raws:    make([]string, len(elements)),
		widths:  make([]int, len(elements)),
		visible: make([]bool, len(elements)),
	}
	for i, e := range elements {
		b.raws[i] = buildElementText(e)
		b.widths[i] = DisplayWidth(b.raws[i])
		// An element with nothing to say must not leave an empty block behind.
		b.visible[i] = b.raws[i] != ""
	}

	if maxWidth <= 0 {
		return b
	}
	width := func() int { return lineWidth(elements, b.widths, nil, b.visible, defaultSep) }

	for i, e := range elements {
		total := width()
		if total <= maxWidth {
			return b
		}
		if !b.visible[i] || !e.IsVariable || b.widths[i] <= e.MinWidth {
			continue
		}
		target := b.widths[i] - (total - maxWidth)
		if target < e.MinWidth {
			target = e.MinWidth
		}
		b.truncate(i, target)
	}

	for width() > maxWidth {
		idx := lowestPriorityVisible(elements, b.visible)
		if idx < 0 {
			break
		}
		b.visible[idx] = false
	}

	if total := width(); total > maxWidth {
		if idx := soleVisible(b.visible); idx >= 0 {
			b.truncate(idx, b.widths[idx]-(total-maxWidth))
		}
	}
	return b
}

// lowestPriorityVisible returns the visible element to hide next, or -1 when
// fewer than two elements are visible: the last one is truncated instead.
func lowestPriorityVisible(elements []RenderedElement, visible []bool) int {
	count, idx := 0, -1
	lowest := 0
	for i, e := range elements {
		if !visible[i] {
			continue
		}
		count++
		if idx < 0 || e.Priority < lowest {
			lowest = e.Priority
			idx = i
		}
	}
	if count < 2 {
		return -1
	}
	return idx
}

// soleVisible returns the index of the only visible element, or -1.
func soleVisible(visible []bool) int {
	idx := -1
	for i, v := range visible {
		if !v {
			continue
		}
		if idx >= 0 {
			return -1
		}
		idx = i
	}
	return idx
}

// colorizeSep wraps a separator with the left element's bg color if present.
func colorizeSep(sep string, leftElem RenderedElement) string {
	if sep == "" || leftElem.BgColor == "" {
		return sep
	}
	bgCode := colorCode(leftElem.BgColor, true)
	if bgCode == "" {
		return sep
	}
	return bgCode + sep + reset
}

// assemble writes the ANSI string for one line. Consecutive visible elements
// sharing a background colour become a single block so the background is
// unbroken, and alignment padding goes inside the block it belongs to so it
// carries that background. pads may be nil.
func assemble(elements []RenderedElement, raws []string, pads []int, visible []bool, defaultSep string) string {
	var b strings.Builder
	blocks := mergeSameColorBlocks(elements, visible)
	for bi, blk := range blocks {
		if bi > 0 {
			prev := blocks[bi-1].indices
			last := prev[len(prev)-1]
			b.WriteString(colorizeSep(separatorAfter(elements, last, defaultSep), elements[last]))
		}

		var text strings.Builder
		for i, idx := range blk.indices {
			if i > 0 {
				text.WriteString(mergeGlue)
			}
			text.WriteString(raws[idx])
			if pads != nil && pads[idx] > 0 {
				text.WriteString(strings.Repeat(" ", pads[idx]))
			}
		}

		fg := elements[blk.indices[0]].Color
		if blk.bgColor != "" {
			b.WriteString(ColorizeBlock(text.String(), fg, blk.bgColor))
		} else {
			b.WriteString(Colorize(text.String(), fg))
		}
	}
	return b.String()
}

// finish assembles a budgeted line and, as a last resort, truncates it.
func finish(elements []RenderedElement, b budgetResult, pads []int, defaultSep string, maxWidth int) string {
	line := assemble(elements, b.raws, pads, b.visible, defaultSep)
	if maxWidth > 0 && DisplayWidth(line) > maxWidth {
		line = Truncate(line, maxWidth)
	}
	return line
}

// RenderLine assembles rendered elements into a single line respecting a width
// budget. When maxWidth <= 0 or the full line fits, all elements are included.
func RenderLine(elements []RenderedElement, defaultSep string, maxWidth int) string {
	if len(elements) == 0 {
		return ""
	}
	b := budgetLine(elements, defaultSep, maxWidth)
	return finish(elements, b, nil, defaultSep, maxWidth)
}

// RenderAllLines renders multiple lines with cross-line smart alignment.
// Each line is budgeted independently, SmartAlign then computes the padding
// that lines colour-block boundaries up across lines, and assembly applies it.
//
// Blank lines are dropped: Claude Code trims each line of our output and
// discards the empty ones, so emitting a blank row would silently shift every
// row below it.
//
//   - lineElements: one slice of RenderedElement per line
//   - defaultSep:   separator between elements (same for all lines)
//   - maxWidth:     per-line width budget (0 = unlimited)
func RenderAllLines(lineElements [][]RenderedElement, defaultSep string, maxWidth int) ([]string, *AlignDiagram) {
	if len(lineElements) == 0 {
		return nil, nil
	}

	budgets := make([]budgetResult, len(lineElements))
	widths := make([][]int, len(lineElements))
	visible := make([][]bool, len(lineElements))
	for li, elements := range lineElements {
		budgets[li] = budgetLine(elements, defaultSep, maxWidth)
		widths[li] = budgets[li].widths
		visible[li] = budgets[li].visible
	}

	align := SmartAlign(lineElements, widths, visible, defaultSep, maxWidth)
	diagram := BuildAlignDiagram(lineElements, widths, visible, align, defaultSep)

	for li, shrinks := range align.Shrinks {
		for ei, shrink := range shrinks {
			if shrink > 0 {
				budgets[li].truncate(ei, budgets[li].widths[ei]-shrink)
			}
		}
	}

	// Alignment padding on an element that budgeting truncated is better spent
	// on content: widen the element back toward its full text and give back
	// exactly the columns it took, so the block width — and with it the
	// alignment — does not move.
	for li, elements := range lineElements {
		for i, e := range elements {
			pad := align.Pads[li][i]
			if pad <= 0 || !e.IsVariable {
				continue
			}
			full := buildElementText(e)
			was := budgets[li].widths[i]
			room := DisplayWidth(full) - was
			if room <= 0 {
				continue
			}
			if room > pad {
				room = pad
			}
			budgets[li].raws[i] = Truncate(full, was+room)
			budgets[li].widths[i] = DisplayWidth(budgets[li].raws[i])
			align.Pads[li][i] -= budgets[li].widths[i] - was
		}
	}

	var result []string
	for li, elements := range lineElements {
		line := finish(elements, budgets[li], align.Pads[li], defaultSep, maxWidth)
		if strings.TrimSpace(line) == "" {
			continue
		}
		result = append(result, line)
	}

	return result, diagram
}
