package gui

import "github.com/go-gui-org/go-glyph"

// RichText draws a pre-shaped glyph.Layout at (x, y) in painter's order:
// geometry and lowered radial gradients drawn before RichText paint
// underneath it, and geometry or gradients drawn after RichText paint on
// top of it (for example carets, highlights, and underlines).
//
// Any active canvas transform applies to the (x, y) origin only; the
// pre-shaped glyphs themselves are not scaled or rotated. RichText is
// ignored when layout is nil, coordinates are non-finite, or a
// DrawRecorder is attached (recorders capture vector primitives rather
// than pre-shaped backend layouts).
// exportaudit:keep — documented app API for painter-ordered canvas rich text
func (dc *DrawContext) RichText(x, y float32, layout *glyph.Layout) {
	if layout == nil || !f32IsFinite(x) || !f32IsFinite(y) {
		return
	}
	if dc.recorder != nil {
		return
	}
	if xf, ok := dc.activeXform(); ok {
		x, y = xf.apply(x, y)
		if !f32IsFinite(x) || !f32IsFinite(y) {
			return
		}
	}
	// Close any open merged batch before recording so subsequent geometry
	// lands in a later batch and paints over this rich text.
	dc.breakBatchRun()
	dc.orderSeq++
	dc.richTexts = append(dc.richTexts, DrawCanvasRichTextEntry{
		Layout:     layout,
		X:          x,
		Y:          y,
		afterBatch: len(dc.batches),
		order:      dc.orderSeq,
	})
}

// RichTexts returns the accumulated pre-shaped rich text entries.
// Useful for testing DrawCanvas output.
// exportaudit:keep — dev/test observability, paired with Batches
func (dc *DrawContext) RichTexts() []DrawCanvasRichTextEntry {
	return dc.richTexts
}
