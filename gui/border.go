package gui

import "math"

// Border is the border width a Cfg asks for. It is one of three
// kinds:
//
//   - unset (the zero value): the widget's theme default applies.
//   - BorderThin: the active theme's SizeBorder, read when the widget
//     is built. It is 0 in a theme without borders, so a
//     BorderThin border goes away with every themed border
//     (issue #867).
//   - a fixed number of pixels (BorderPx, NoBorder): the width stays
//     the same under every theme. Use it for a stroke that is part of
//     the widget's meaning, such as a focus or selection ring, not
//     for an ordinary outline.
//
// Border self-flags like Spacing: the unexported fields tell "not
// set" from "set to zero", so a raw Border{} literal reads as unset.
// Read it with Or.
//
// exportaudit:keep — the type of every Cfg border-width field; callers
// name its values (NoBorder, BorderThin) more often than the type.
type Border struct {
	px   float32
	thin bool
	set  bool
}

var (
	// BorderThin is the theme's border width. It follows
	// Theme.SizeBorder, so it is 0 in a theme without borders.
	BorderThin = Border{thin: true, set: true}

	// NoBorder is an explicit zero width. A structural wrapper sets it
	// so it never draws the theme border. It is set, so it does NOT
	// fall through to the theme default like Border{} (unset) does.
	NoBorder = Border{set: true}
)

// BorderPx returns a fixed border width of px logical pixels. It does
// not follow the theme. Prefer BorderThin; ergonomics-audit -mode
// spacing flags a literal px > 0.
func BorderPx(px float32) Border {
	return Border{px: px, set: true}
}

// IsSet reports whether the width was set (BorderThin, BorderPx or
// NoBorder) as opposed to being the zero value.
func (b Border) IsSet() bool { return b.set }

// Or returns the width in logical pixels: the theme's SizeBorder for
// BorderThin, the fixed px value, or def when b is unset. It reads
// guiTheme for the same reason Spacing.Or does.
func (b Border) Or(def float32) float32 {
	if !b.set {
		return def
	}
	return b.resolve(&guiTheme)
}

// resolve returns the width of a set Border against theme t.
func (b Border) resolve(t *Theme) float32 {
	if b.thin {
		return t.SizeBorder
	}
	return b.px
}

// BorderSides is a bitmask selecting which edges of a container draw
// its border (issue #1709). The zero value draws all four sides
// (equivalent to BorderAll), so existing containers do not change.
//
// Left and right follow logical start/end order and mirror under RTL,
// matching Padding.Left and Padding.Right (except on Canvas, which is
// always physical LTR per #1358).
//
// exportaudit:keep — public bitmask type for ContainerCfg.BorderSides (#1709)
type BorderSides uint8

const (
	// BorderTop draws the top edge.
	// exportaudit:keep — bitmask member of BorderSides (#1709)
	BorderTop BorderSides = 1 << iota
	// BorderRight draws the trailing edge (right in LTR, left in RTL).
	// exportaudit:keep — bitmask member of BorderSides (#1709)
	BorderRight
	// BorderBottom draws the bottom edge.
	// exportaudit:keep — bitmask member of BorderSides (#1709)
	BorderBottom
	// BorderLeft draws the leading edge (left in LTR, right in RTL).
	// exportaudit:keep — bitmask member of BorderSides (#1709)
	BorderLeft

	// BorderAll draws all four edges (same as the zero value).
	// exportaudit:keep — bitmask member of BorderSides (#1709)
	BorderAll = BorderTop | BorderRight | BorderBottom | BorderLeft
	// BorderHorizontal draws the top and bottom edges.
	// exportaudit:keep — bitmask member of BorderSides (#1709)
	BorderHorizontal = BorderTop | BorderBottom
	// BorderVertical draws the left and right edges.
	// exportaudit:keep — bitmask member of BorderSides (#1709)
	BorderVertical = BorderLeft | BorderRight
)

// effective normalizes a BorderSides mask so zero (or no valid edge bits)
// resolves to BorderAll.
func (s BorderSides) effective() BorderSides {
	m := s & BorderAll
	if m == 0 {
		return BorderAll
	}
	return m
}

// isPartial reports whether the mask selects a strict subset of the four edges.
func (s BorderSides) isPartial() bool {
	return s.effective() != BorderAll
}

// physical returns the physical edge mask, mirroring BorderLeft and
// BorderRight when rtl is true.
func (s BorderSides) physical(rtl bool) BorderSides {
	m := s.effective()
	if !rtl {
		return m
	}
	out := m & (BorderTop | BorderBottom)
	if m&BorderLeft != 0 {
		out |= BorderRight
	}
	if m&BorderRight != 0 {
		out |= BorderLeft
	}
	return out
}

func (s *Shape) borderTop() float32 {
	if s.SizeBorder == 0 || s.borderSides.effective()&BorderTop == 0 {
		return 0
	}
	return s.SizeBorder
}

func (s *Shape) borderBottom() float32 {
	if s.SizeBorder == 0 || s.borderSides.effective()&BorderBottom == 0 {
		return 0
	}
	return s.SizeBorder
}

func (s *Shape) borderLeading() float32 {
	if s.SizeBorder == 0 || s.borderSides.effective()&BorderLeft == 0 {
		return 0
	}
	return s.SizeBorder
}

func (s *Shape) borderTrailing() float32 {
	if s.SizeBorder == 0 || s.borderSides.effective()&BorderRight == 0 {
		return 0
	}
	return s.SizeBorder
}

func buildShapeLayoutFlags(cfg *ContainerCfg) shapeLayoutFlags {
	if cfg.overflowToAlign {
		return shapeFlagOverflowToAlign
	}
	return 0
}

func (s *Shape) isRTLMirrored() bool {
	return effectiveTextDir(s) == TextDirRTL && s.Axis != axisNone
}

// physicalPaddingLeft returns the physical left inset (padding + border),
// mirroring under RTL except on Canvas (axisNone), which is always physical LTR.
func (s *Shape) physicalPaddingLeft() float32 {
	if s.isRTLMirrored() {
		return s.Padding.Right + s.borderTrailing()
	}
	return s.PaddingLeft()
}

func (s *Shape) physicalBorderInsets() (left, right, top, bottom float32) {
	sb := s.SizeBorder
	if !f32IsFinite(sb) || sb <= 0 {
		return 0, 0, 0, 0
	}
	m := s.borderSides.physical(s.isRTLMirrored())
	if m&BorderLeft != 0 {
		left = sb
	}
	if m&BorderRight != 0 {
		right = sb
	}
	if m&BorderTop != 0 {
		top = sb
	}
	if m&BorderBottom != 0 {
		bottom = sb
	}
	return left, right, top, bottom
}

type partialBorderStrip struct {
	x, y, w, h float32
	color      Color
}

func roundDeviceCoord(v float32) float32 {
	return float32(math.Floor(float64(v) + 0.5))
}

func snapBorderBox(
	dr drawClip, thickness, scale float32,
) (x0, y0, x1, y1, thick float32, box drawClip, snapped bool) {
	if !(scale > 0 && f32IsFinite(scale)) {
		return dr.X, dr.Y, dr.X + dr.Width, dr.Y + dr.Height, thickness, dr, false
	}
	x0 = roundDeviceCoord(dr.X*scale + clipTieBias)
	x1 = roundDeviceCoord((dr.X+dr.Width)*scale + clipTieBias)
	if dr.Width > 0 && x1 == x0 {
		x1 = x0 + 1
	}
	y0 = roundDeviceCoord(dr.Y*scale + clipTieBias)
	y1 = roundDeviceCoord((dr.Y+dr.Height)*scale + clipTieBias)
	if dr.Height > 0 && y1 == y0 {
		y1 = y0 + 1
	}
	thick = max(float32(1), roundDeviceCoord(thickness*scale))
	box = drawClip{
		X:      x0 / scale,
		Y:      y0 / scale,
		Width:  x1/scale - x0/scale,
		Height: y1/scale - y0/scale,
	}
	return x0, y0, x1, y1, thick, box, true
}

// buildPartialBorderStrips computes non-overlapping logical border strips for
// a partial BorderSides mask. When scale > 0 and finite, box edges and
// thickness snap in device pixels (matching gpu.SnapRect and
// gpu.SnapThickness) so adjacent strips meet cleanly with no 1px gaps or
// overlaps and opposite sides share identical thickness at fractional DPI.
//
// colors is ordered [Top, Bottom, Left, Right] to match GradientBorderRects.
func buildPartialBorderStrips(
	sides BorderSides, dr drawClip, thickness, scale float32,
	colors [4]Color, insetFallback float32,
) (box drawClip, strips [4]partialBorderStrip, count int) {
	if !f32AllFinite4(dr.X, dr.Y, dr.Width, dr.Height) ||
		!(dr.Width > 0 && dr.Height > 0) ||
		!f32IsFinite(thickness) || !(thickness > 0) {
		return dr, strips, 0
	}
	x0, y0, x1, y1, thick, box, snapped := snapBorderBox(dr, thickness, scale)
	dw, dh := x1-x0, y1-y0
	if dw <= 0 || dh <= 0 {
		return box, strips, 0
	}

	toLogical := func(sx0, sy0, sx1, sy1 float32, c Color) {
		if sx1 <= sx0 || sy1 <= sy0 || c.A == 0 {
			return
		}
		if snapped {
			sx0, sy0, sx1, sy1 = sx0/scale, sy0/scale, sx1/scale, sy1/scale
		}
		strips[count] = partialBorderStrip{
			x: sx0, y: sy0, w: sx1 - sx0, h: sy1 - sy0, color: c,
		}
		count++
	}

	var inset float32
	if insetFallback > 0 && f32IsFinite(insetFallback) {
		inset = insetFallback
		if snapped {
			inset = roundDeviceCoord(inset * scale)
		}
		inset = min(inset, dw/2, dh/2)
	}

	var topH, botH, leftW float32
	if sides&BorderTop != 0 && colors[0].A > 0 {
		topH = f32Min(thick, dh)
		toLogical(x0+inset, y0, x1-inset, y0+topH, colors[0])
	}
	if sides&BorderBottom != 0 && colors[1].A > 0 {
		botH = f32Min(thick, dh-topH)
		toLogical(x0+inset, y1-botH, x1-inset, y1, colors[1])
	}
	midY0, midY1 := max(y0+topH, y0+inset), min(y1-botH, y1-inset)
	if midY1 > midY0 {
		if sides&BorderLeft != 0 && colors[2].A > 0 {
			leftW = f32Min(thick, dw)
			toLogical(x0, midY0, x0+leftW, midY1, colors[2])
		}
		if sides&BorderRight != 0 && colors[3].A > 0 {
			rightW := f32Min(thick, dw-leftW)
			toLogical(x1-rightW, midY0, x1, midY1, colors[3])
		}
	}
	return box, strips, count
}
