package gui

import "math"

// findInputTextLayout finds the inner editable-input text shape owned by
// ownerID. Only Input widgets stamp Shape.focusOwner (see ime_context.go), so
// checking focusOwner excludes selectable RichText and plain Text shapes.
func findInputTextLayout(root *Layout, ownerID string) *Layout {
	if root == nil || ownerID == "" {
		return nil
	}
	return findInputTextLayoutDepth(root, ownerID, 0)
}

func findInputTextLayoutDepth(layout *Layout, ownerID string, depth int) *Layout {
	if layout == nil || overMaxDepth(depth) {
		return nil
	}
	if layout.Shape != nil && layout.Shape.TC != nil && layout.Shape.focusOwner == ownerID {
		return layout
	}
	for i := range layout.Children {
		if hit := findInputTextLayoutDepth(&layout.Children[i], ownerID, depth+1); hit != nil {
			return hit
		}
	}
	return nil
}

// layoutIsInert reports whether ly or any of its ancestors is inert
// (ContainerCfg.inert).
func layoutIsInert(ly *Layout) bool {
	depth := 0
	for p := ly; p != nil && !overMaxDepth(depth); p = p.Parent {
		if p.Shape != nil && p.Shape.isInert() {
			return true
		}
		depth++
	}
	return false
}

// inputVisibleClip returns the visible clip box for textLy inside its owning
// input container ownerLy, in textLy's local (pre-transform) coordinate space.
// Using the clipping container's content box instead of textLy.Shape.shapeClip
// keeps horizontally scrolled ink visible when scrollOverflowX is active.
func inputVisibleClip(ownerLy, textLy *Layout) drawClip {
	clip := ownerLy.Shape.shapeClip
	if ownerLy.Shape.Clip {
		clip = clipContentBoxIn(ownerLy.Shape, clip)
	}
	// Intersect any inner clipping viewport between ownerLy and textLy
	// (e.g. a scrollable text slot next to leading/trailing input icons).
	depth := 0
	for p := textLy.Parent; p != nil && p != ownerLy && !overMaxDepth(depth); p = p.Parent {
		if p.Shape != nil && p.Shape.Clip {
			inner := clipContentBoxIn(p.Shape, p.Shape.shapeClip)
			var ok bool
			clip, ok = rectIntersection(clip, inner)
			if !ok {
				return drawClip{}
			}
		}
		depth++
	}
	return clip
}

// xfClippedBoxToWindow maps r from ly's local frame out to window coordinates
// step-by-step through ancestor quarter turns and view transforms, stopping at
// a Float boundary (matching xfLocalToWindowClip). When clipOuter is true, each
// transform's xf.outer clip is intersected in that transform's parent frame
// right after applying xf.m, so nested transforms never mix coordinate spaces.
func xfClippedBoxToWindow(ly *Layout, r drawClip, clipOuter bool) (drawClip, bool) {
	depth := 0
	for p := ly; p != nil && !overMaxDepth(depth); p = p.Parent {
		s := p.Shape
		if s == nil {
			break
		}
		if s.isInert() {
			return drawClip{}, false
		}
		if p != ly && s.QuarterTurns > 0 {
			mapped, ok := mapRectBox(r, func(x, y float32) (float32, float32, bool) {
				rx, ry := rotateCoordsForward(s, x, y)
				return rx, ry, true
			})
			if !ok {
				return drawClip{}, false
			}
			r = mapped
		}
		if xf := s.xf; xf != nil && xf.resolved {
			if xf.hidden {
				return drawClip{}, false
			}
			mapped, ok := mapRectBox(r, func(x, y float32) (float32, float32, bool) {
				return xf.m.apply(x, y)
			})
			if !ok {
				return drawClip{}, false
			}
			r = mapped
			if clipOuter {
				var vis bool
				r, vis = clipSelectionRect(r, xf.outer)
				if !vis {
					return drawClip{}, false
				}
			}
		}
		if s.Float {
			break
		}
		depth++
	}
	return r, true
}

func clampSelectionToTextShape(textShape *Shape, start, end int) (int, int) {
	if textShape == nil || textShape.TC == nil {
		return start, end
	}
	text := ""
	if !textShape.TC.textIsPlaceholder {
		text = textShape.TC.Text
	}
	start = runeStartAtOrBefore(text, min(max(start, 0), len(text)))
	end = runeStartAtOrBefore(text, min(max(end, 0), len(text)))
	if start > end {
		start, end = end, start
	}
	return start, end
}

func normalizedInputRange(is inputState) (beg, end int) {
	beg = int(is.selectBeg)
	end = int(is.selectEnd)
	if beg == end {
		pos := max(is.CursorPos, 0)
		return pos, pos
	}
	if beg > end {
		beg, end = end, beg
	}
	return beg, end
}

// InputSelection returns the current normalized, UTF-8-aligned byte selection
// range [start, end) for the text input identified by its effective ID (the
// same spelling SetFocus and FindByID take; read it back with
// [Window.ResolveID]). Returns ok=false when w is nil, effectiveID is empty,
// names a rendered non-input widget (such as a Button or selectable RichText),
// or neither a rendered input nor stored input state exists for effectiveID.
//
// exportaudit:keep — caller-facing input selection query for formatters and toolbars
func (w *Window) InputSelection(effectiveID string) (start, end int, ok bool) {
	if w == nil || effectiveID == "" {
		return 0, 0, false
	}
	sm := StateMapRead[string, inputState](w, nsInput)

	if ly, found := w.layout.findByID(effectiveID); found && ly != nil && ly.Shape != nil {
		textLy := findInputTextLayout(ly, effectiveID)
		if textLy == nil {
			return 0, 0, false
		}
		var is inputState
		if sm != nil {
			is, _ = sm.Get(effectiveID)
		}
		beg, fin := normalizedInputRange(is)
		beg, fin = clampSelectionToTextShape(textLy.Shape, beg, fin)
		return beg, fin, true
	}

	debugLookupMiss(&w.layout, "InputSelection", effectiveID)
	if sm == nil {
		return 0, 0, false
	}
	is, found := sm.Get(effectiveID)
	if !found {
		return 0, 0, false
	}
	beg, fin := normalizedInputRange(is)
	return beg, fin, true
}

// SetInputSelection sets the normalized, UTF-8-aligned byte selection range
// [start, end) and caret position (end) for the text input identified by its
// effective ID (the same spelling SetFocus and FindByID take; read it back
// with [Window.ResolveID]). Offsets are clamped to the input's current text
// length and snapped to UTF-8 rune boundaries when the input is present in the
// laid-out tree; reversed ranges are normalized. When the target input is
// focused, any active IME composition is cleared and the caret blink timer
// resets visible. No-op when effectiveID is empty or resolves to a rendered
// non-input widget.
//
// exportaudit:keep — caller-facing selection restoration after programmatic edits
func (w *Window) SetInputSelection(effectiveID string, start, end int) {
	if w == nil || effectiveID == "" {
		return
	}
	start = min(max(start, 0), math.MaxInt32)
	end = min(max(end, 0), math.MaxInt32)
	if start > end {
		start, end = end, start
	}

	var textShape *Shape
	if ly, found := w.layout.findByID(effectiveID); found && ly != nil && ly.Shape != nil {
		textLy := findInputTextLayout(ly, effectiveID)
		if textLy == nil {
			return
		}
		textShape = textLy.Shape
	} else {
		debugLookupMiss(&w.layout, "SetInputSelection", effectiveID)
	}
	start, end = clampSelectionToTextShape(textShape, start, end)

	sm := StateMap[string, inputState](w, nsInput, capMany)
	is, _ := sm.Get(effectiveID)
	if start == end {
		is.selectBeg = 0
		is.selectEnd = 0
	} else {
		is.selectBeg = uint32(start)
		is.selectEnd = uint32(end)
	}
	is.CursorPos = end
	is.cursorOffset = -1
	is.cursorTrailing = false
	is.lastEditOp = inputOpNone
	sm.Set(effectiveID, is)
	if w.IsFocus(effectiveID) {
		w.imeClear()
		resetBlinkCursorVisible(w)
	}
	w.InvalidateLayout()
}

// ElementBounds returns the window-space bounding rectangle (x, y, width,
// height) of the element identified by its effective ID (the same spelling
// SetFocus and FindByID take; read it back with [Window.ResolveID]) in the
// current laid-out tree, mapping through any ancestor transforms or quarter
// turns. Returns ok=false for nil windows, missing IDs, inert subtrees, or
// hidden back faces.
//
// exportaudit:keep — caller-facing layout bounds query for anchored popovers
func (w *Window) ElementBounds(effectiveID string) (x, y, width, height float32, ok bool) {
	if w == nil || effectiveID == "" {
		return 0, 0, 0, 0, false
	}
	ly, found := w.layout.findByID(effectiveID)
	if !found || ly == nil || ly.Shape == nil {
		debugLookupMiss(&w.layout, "ElementBounds", effectiveID)
		return 0, 0, 0, 0, false
	}
	if layoutIsInert(ly) {
		return 0, 0, 0, 0, false
	}
	box, mapped := xfClippedBoxToWindow(ly, shapeBounds(ly.Shape), false)
	if !mapped {
		return 0, 0, 0, 0, false
	}
	return box.X, box.Y, box.Width, box.Height, true
}

// InputSelectionRect returns the visible window-space bounding rectangle of the
// current selection (or caret when collapsed) inside the text input identified
// by its effective ID (the same spelling SetFocus and FindByID take; read it
// back with [Window.ResolveID]). The result is clipped to the input's visible
// content viewport and mapped through any ancestor transforms; returns ok=false
// if the selection or caret is scrolled completely outside the visible
// viewport, inside an inert subtree or hidden back face, or if effectiveID does
// not name a rendered text input.
//
// exportaudit:keep — caller-facing selection-anchored floating toolbar geometry
func (w *Window) InputSelectionRect(effectiveID string) (x, y, width, height float32, ok bool) {
	if w == nil || effectiveID == "" {
		return 0, 0, 0, 0, false
	}
	ly, found := w.layout.findByID(effectiveID)
	if !found || ly == nil || ly.Shape == nil {
		debugLookupMiss(&w.layout, "InputSelectionRect", effectiveID)
		return 0, 0, 0, 0, false
	}
	textLy := findInputTextLayout(ly, effectiveID)
	if textLy == nil || textLy.Shape == nil || textLy.Shape.TC == nil || layoutIsInert(textLy) {
		return 0, 0, 0, 0, false
	}
	textShape := textLy.Shape
	clip := inputVisibleClip(ly, textLy)
	if clip.Width <= 0 || clip.Height <= 0 {
		return 0, 0, 0, 0, false
	}

	var is inputState
	if sm := StateMapRead[string, inputState](w, nsInput); sm != nil {
		is, _ = sm.Get(effectiveID)
	}
	beg, end := normalizedInputRange(is)
	beg, end = clampSelectionToTextShape(textShape, beg, end)

	tc := textShape.TC
	style := textStyleOrDefault(textShape)
	baseX := textShape.X + textShape.PaddingLeft()
	baseY := textShape.Y + textShape.PaddingTop()

	localRect, hit := inputLocalSelectionRect(
		textShape, tc, style, w, baseX, baseY, clip, beg, end, is.cursorTrailing,
	)
	if !hit {
		return 0, 0, 0, 0, false
	}
	clipped, vis := clipSelectionRect(localRect, clip)
	if !vis {
		return 0, 0, 0, 0, false
	}
	winRect, mapped := xfClippedBoxToWindow(textLy, clipped, true)
	if !mapped {
		return 0, 0, 0, 0, false
	}
	return winRect.X, winRect.Y, winRect.Width, winRect.Height, true
}

func inputLocalSelectionRect(
	textShape *Shape, tc *ShapeTextConfig, style TextStyle, w *Window,
	baseX, baseY float32, clip drawClip, beg, end int, cursorTrailing bool,
) (drawClip, bool) {
	// Empty input or placeholder: never call inputGlyphLayoutResolved("", ...),
	// which would overwrite the cached placeholder textBlock on textShape.TC.
	if tc.textIsPlaceholder || tc.Text == "" {
		return drawClip{X: baseX, Y: baseY, Width: 0, Height: fontHeight(style, w)}, true
	}

	text := tc.Text
	if tc.textIsPassword {
		text = maskPassword(tc.Text)
	}
	startByte := drawnOffset(tc, text, beg)
	endByte := drawnOffset(tc, text, end)

	if blk, hasBlk := inputGlyphLayoutResolved(text, textShape, style, w, tc.textIsPassword); hasBlk {
		return selectionRectFromBlock(blk, style, w, baseX, baseY, clip, startByte, endByte, cursorTrailing)
	}

	fh := fontHeight(style, w)
	x0 := textWidthFallback(text, startByte, tc, style, w, true)
	x1 := textWidthFallback(text, endByte, tc, style, w, true)
	minX := min(x0, x1)
	maxX := max(x0, x1)
	return drawClip{X: baseX + minX, Y: baseY, Width: max(float32(0), maxX-minX), Height: fh}, true
}

func selectionRectFromBlock(
	blk *textBlock, style TextStyle, w *Window,
	baseX, baseY float32, clip drawClip,
	startByte, endByte int, cursorTrailing bool,
) (drawClip, bool) {
	xMin, xMax, yMin, yMax := textBlockVisibleBox(baseX, baseY, clip)
	if endByte > startByte {
		rects := blk.selectionRectsVisible(startByte, endByte, xMin, xMax, yMin, yMax)
		if len(rects) == 0 {
			return drawClip{}, false
		}
		minX := rects[0].X
		minY := rects[0].Y
		maxX := rects[0].X + rects[0].Width
		maxY := rects[0].Y + rects[0].Height
		for _, r := range rects[1:] {
			minX = min(minX, r.X)
			minY = min(minY, r.Y)
			maxX = max(maxX, r.X+r.Width)
			maxY = max(maxY, r.Y+r.Height)
		}
		if maxY <= minY {
			maxY = minY + fontHeight(style, w)
		}
		return drawClip{
			X:      baseX + minX,
			Y:      baseY + minY,
			Width:  max(float32(0), maxX-minX),
			Height: maxY - minY,
		}, true
	}

	// Collapsed caret: settle chunk geometry first, then refuse to shape an
	// unmeasured chunk whose estimated box lies strictly outside the visible
	// viewport (horizontally or vertically), avoiding scroll jumps on large
	// inputs (docs/specs/large-text-input.md).
	if len(blk.chunks) > 0 {
		blk.settle()
		c := &blk.chunks[blk.chunkAt(startByte)]
		if c.needsLayout() &&
			(c.y+c.height < yMin || c.y > yMax || c.x+c.width < xMin || c.x > xMax) {
			return drawClip{}, false
		}
	}
	cp, ok := blk.cursorPosTrailing(startByte, cursorTrailing)
	if !ok {
		return drawClip{}, false
	}
	h := cp.Height
	if h <= 0 {
		h = fontHeight(style, w)
	}
	return drawClip{X: baseX + cp.X, Y: baseY + cp.Y, Width: 0, Height: h}, true
}

// clipSelectionRect intersects r with clip, preserving zero-width carets whose
// X lies within clip's horizontal span and whose vertical span overlaps clip.
func clipSelectionRect(r, clip drawClip) (drawClip, bool) {
	if clip.Width <= 0 || clip.Height <= 0 || r.Height <= 0 {
		return drawClip{}, false
	}
	if r.Width > 0 {
		return rectIntersection(r, clip)
	}
	if r.X < clip.X || r.X > clip.X+clip.Width {
		return drawClip{}, false
	}
	top := max(r.Y, clip.Y)
	bot := min(r.Y+r.Height, clip.Y+clip.Height)
	if bot <= top {
		return drawClip{}, false
	}
	return drawClip{X: r.X, Y: top, Width: 0, Height: bot - top}, true
}
