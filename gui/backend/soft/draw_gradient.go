package soft

import (
	"image"
	"image/color"
	"math"

	"golang.org/x/image/vector"

	"github.com/go-gui-org/go-gui/gui"
	"github.com/go-gui-org/go-gui/gui/backend/internal/gpu"
)

// gradientSrc samples a gui.GradientDef at absolute device coordinates.
// It reproduces the GPU gradient shader's parameterisation: the quad is
// mapped to uv in [-1,1], a linear gradient projects uv onto the
// direction vector, a radial one measures distance from the centre
// against the larger half-extent.
type gradientSrc struct {
	stops  []gui.GradientStop
	cx, cy float32 // centre, device px
	hw, hh float32 // half extents, device px
	dx, dy float32 // linear direction
	radius float32 // radial target radius
	radial bool
	// nr is the scratch color each At returns: vector.Draw consumes
	// the sample immediately, so one instance can be re-pointed.
	nr color.NRGBA
}

func (g *gradientSrc) ColorModel() color.Model { return color.NRGBAModel }

// Bounds covers the whole plane: the rasterizer clips to the draw region
// and never consults the source's bounds.
func (g *gradientSrc) Bounds() image.Rectangle {
	const big = 1 << 29
	return image.Rect(-big, -big, big, big)
}

func (g *gradientSrc) At(x, y int) color.Color {
	// Sample at the pixel centre.
	u := (float32(x) + 0.5 - g.cx) / g.hw
	v := (float32(y) + 0.5 - g.cy) / g.hh
	var t float32
	if g.radial {
		px, py := u*g.hw, v*g.hh
		t = float32(math.Hypot(float64(px), float64(py))) / g.radius
	} else {
		t = (u*g.dx+v*g.dy)*0.5 + 0.5
	}
	c := gui.SampleGradientStopColor(g.stops, min(max(t, 0), 1))
	g.nr = color.NRGBA{R: c.R, G: c.G, B: c.B, A: c.A}
	return &g.nr
}

// drawGradient fills a (possibly rounded) rect with a gradient.
//
// Unlike the GPU path it does not resample to five stops: a CPU sampler
// has no uniform budget, so the full stop list is honoured — the same
// choice the web backend's canvas gradients make.
func (r *renderer) drawGradient(cmd *gui.RenderCmd) {
	if cmd.Gradient == nil || cmd.W <= 0 || cmd.H <= 0 {
		return
	}
	stops := gui.NormalizeGradientStops(cmd.Gradient.Stops, &r.normStops)
	if len(stops) == 0 {
		return
	}
	s := r.scale
	x, y, w, h := gpu.SnapRect(cmd.X, cmd.Y, cmd.W, cmd.H, s)
	rad := cmd.Radius * s

	src := &r.gradSrc
	*src = gradientSrc{
		stops: stops,
		cx:    x + w/2,
		cy:    y + h/2,
		hw:    w / 2,
		hh:    h / 2,
	}
	if cmd.Gradient.Type == gui.GradientRadial {
		src.radial = true
		src.radius = max(src.hw, src.hh)
	} else {
		// GradientDir wants logical extents; direction is scale-free.
		src.dx, src.dy = gui.GradientDir(cmd.Gradient, cmd.W, cmd.H)
	}

	region := r.buf.region(x, y, w, h)
	r.buf.fillPath(region, src,
		func(z *vector.Rasterizer, ox, oy float32) {
			pathRoundRect(z, ox, oy, x, y, w, h, rad, false)
		})
}

// softGradSeg holds per-interval gradient constants hoisted out of
// compositeGradient's per-pixel loop.
type softGradSeg struct {
	leftPos, rightPos, invSpan float32
	degenerate                 bool
	// Premultiplied [0,1] endpoints and deltas for translucent gradients;
	// straight [0,255] endpoints and deltas for all-opaque gradients.
	aA, aR, aG, aB float32
	dA, dR, dG, dB float32
	left, right    gui.Color
}

// softGradRamp holds precomputed gradient stop segments for compositeGradient.
type softGradRamp struct {
	segs      []softGradSeg
	firstPos  float32
	lastPos   float32
	firstCol  gui.Color
	lastCol   gui.Color
	allOpaque bool
}

func buildSoftGradRamp(stops []gui.GradientStop, buf *[16]softGradSeg) softGradRamp {
	allOpaque := true
	for i := range stops {
		if stops[i].Color.A != 255 {
			allOpaque = false
			break
		}
	}
	var segs []softGradSeg
	if len(stops) > 1 {
		nSegs := len(stops) - 1
		if nSegs <= len(buf) {
			segs = buf[:nSegs]
		} else {
			segs = make([]softGradSeg, nSegs)
		}
		for i := range nSegs {
			left := stops[i]
			right := stops[i+1]
			span := right.Pos - left.Pos
			seg := softGradSeg{
				leftPos:    left.Pos,
				rightPos:   right.Pos,
				degenerate: span <= 0.0001,
				left:       left.Color,
				right:      right.Color,
			}
			if !seg.degenerate {
				seg.invSpan = 1.0 / span
				if allOpaque {
					seg.aR = float32(left.Color.R)
					seg.aG = float32(left.Color.G)
					seg.aB = float32(left.Color.B)
					seg.dR = float32(right.Color.R) - seg.aR
					seg.dG = float32(right.Color.G) - seg.aG
					seg.dB = float32(right.Color.B) - seg.aB
				} else {
					aA := float32(left.Color.A) / 255.0
					bA := float32(right.Color.A) / 255.0
					seg.aA = aA
					seg.dA = bA - aA
					seg.aR = (float32(left.Color.R) / 255.0) * aA
					seg.aG = (float32(left.Color.G) / 255.0) * aA
					seg.aB = (float32(left.Color.B) / 255.0) * aA
					seg.dR = (float32(right.Color.R)/255.0)*bA - seg.aR
					seg.dG = (float32(right.Color.G)/255.0)*bA - seg.aG
					seg.dB = (float32(right.Color.B)/255.0)*bA - seg.aB
				}
			}
			segs[i] = seg
		}
	}
	return softGradRamp{
		segs:      segs,
		firstPos:  stops[0].Pos,
		lastPos:   stops[len(stops)-1].Pos,
		firstCol:  stops[0].Color,
		lastCol:   stops[len(stops)-1].Color,
		allOpaque: allOpaque,
	}
}

func (r *softGradRamp) sampleOpaque(t float32) (uint8, uint8, uint8) {
	if !(t > r.firstPos) {
		return r.firstCol.R, r.firstCol.G, r.firstCol.B
	}
	if t >= r.lastPos {
		return r.lastCol.R, r.lastCol.G, r.lastCol.B
	}
	for i := range r.segs {
		s := &r.segs[i]
		if t > s.rightPos {
			continue
		}
		if s.degenerate {
			return s.right.R, s.right.G, s.right.B
		}
		ct := min(max((t-s.leftPos)*s.invSpan, 0), 1)
		return uint8(s.aR + s.dR*ct + 0.5),
			uint8(s.aG + s.dG*ct + 0.5),
			uint8(s.aB + s.dB*ct + 0.5)
	}
	return r.lastCol.R, r.lastCol.G, r.lastCol.B
}

func (r *softGradRamp) sampleAlpha(t float32) (uint8, uint8, uint8, uint8) {
	if !(t > r.firstPos) {
		return r.firstCol.R, r.firstCol.G, r.firstCol.B, r.firstCol.A
	}
	if t >= r.lastPos {
		return r.lastCol.R, r.lastCol.G, r.lastCol.B, r.lastCol.A
	}
	for i := range r.segs {
		s := &r.segs[i]
		if t > s.rightPos {
			continue
		}
		if s.degenerate {
			return s.right.R, s.right.G, s.right.B, s.right.A
		}
		ct := min(max((t-s.leftPos)*s.invSpan, 0), 1)
		alpha := s.aA + s.dA*ct
		if alpha <= 0.0001 {
			if ct >= 0.5 {
				return s.right.R, s.right.G, s.right.B, 0
			}
			return s.left.R, s.left.G, s.left.B, 0
		}
		invA := 255.0 / alpha
		return clampRoundU8((s.aR + s.dR*ct) * invA),
			clampRoundU8((s.aG + s.dG*ct) * invA),
			clampRoundU8((s.aB + s.dB*ct) * invA),
			clampRoundU8(alpha * 255.0)
	}
	return r.lastCol.R, r.lastCol.G, r.lastCol.B, r.lastCol.A
}

func blendOpaqueMaskPixel(p []uint8, m, cr, cg, cb uint8) {
	if m == 0xff {
		p[0], p[1], p[2], p[3] = cr, cg, cb, 0xff
		return
	}
	ma := uint32(m) * 0x101
	a := 0xffff - ma
	p[0] = uint8((uint32(p[0])*0x101*a + uint32(cr)*0x101*ma) / 0xffff >> 8)
	p[1] = uint8((uint32(p[1])*0x101*a + uint32(cg)*0x101*ma) / 0xffff >> 8)
	p[2] = uint8((uint32(p[2])*0x101*a + uint32(cb)*0x101*ma) / 0xffff >> 8)
	p[3] = uint8((uint32(p[3])*0x101*a + 0xffff*ma) / 0xffff >> 8)
}

func blendAlphaMaskPixel(p []uint8, m uint32, cr, cg, cb, ca uint8) {
	if m == 0xff && ca == 0xff {
		p[0], p[1], p[2], p[3] = cr, cg, cb, 0xff
		return
	}
	ma := m * 0x101
	sr, sg, sb, sa := nrgbaTo16(cr, cg, cb, ca)
	a := 0xffff - (sa * ma / 0xffff)
	p[0] = uint8((uint32(p[0])*0x101*a + sr*ma) / 0xffff >> 8)
	p[1] = uint8((uint32(p[1])*0x101*a + sg*ma) / 0xffff >> 8)
	p[2] = uint8((uint32(p[2])*0x101*a + sb*ma) / 0xffff >> 8)
	p[3] = uint8((uint32(p[3])*0x101*a + sa*ma) / 0xffff >> 8)
}

// compositeGradient blends a gradientSrc through mask without per-pixel
// interface dispatch, divisions, or math.Hypot calls.
func (b *buffer) compositeGradient(region image.Rectangle, g *gradientSrc, mask *image.Alpha) {
	if len(g.stops) == 0 {
		return
	}
	rect := region.Intersect(b.img.Bounds())
	if rect.Empty() {
		return
	}
	var segBuf [16]softGradSeg
	ramp := buildSoftGradRamp(g.stops, &segBuf)
	if g.radial {
		b.compositeGradientRadial(rect, g, &ramp, mask)
		return
	}
	b.compositeGradientLinear(rect, g, &ramp, mask)
}

func (b *buffer) compositeGradientLinear(
	rect image.Rectangle, g *gradientSrc, ramp *softGradRamp, mask *image.Alpha,
) {
	pix := b.img.Pix
	cx, cy := g.cx, g.cy
	dtDx := (g.dx / g.hw) * 0.5
	invHH := (g.dy / g.hh) * 0.5
	if ramp.allOpaque {
		for y := rect.Min.Y; y < rect.Max.Y; y++ {
			mi := mask.PixOffset(rect.Min.X, y)
			di := b.img.PixOffset(rect.Min.X, y)
			rowBase := (float32(y)+0.5-cy)*invHH + 0.5
			for x := rect.Min.X; x < rect.Max.X; x, mi, di = x+1, mi+1, di+4 {
				m := mask.Pix[mi]
				if m == 0 {
					continue
				}
				t := rowBase + (float32(x)+0.5-cx)*dtDx
				cr, cg, cb := ramp.sampleOpaque(t)
				blendOpaqueMaskPixel(pix[di:di+4:di+4], m, cr, cg, cb)
			}
		}
		return
	}
	for y := rect.Min.Y; y < rect.Max.Y; y++ {
		mi := mask.PixOffset(rect.Min.X, y)
		di := b.img.PixOffset(rect.Min.X, y)
		rowBase := (float32(y)+0.5-cy)*invHH + 0.5
		for x := rect.Min.X; x < rect.Max.X; x, mi, di = x+1, mi+1, di+4 {
			m := uint32(mask.Pix[mi])
			if m == 0 {
				continue
			}
			t := rowBase + (float32(x)+0.5-cx)*dtDx
			cr, cg, cb, ca := ramp.sampleAlpha(t)
			blendAlphaMaskPixel(pix[di:di+4:di+4], m, cr, cg, cb, ca)
		}
	}
}

func (b *buffer) compositeGradientRadial(
	rect image.Rectangle, g *gradientSrc, ramp *softGradRamp, mask *image.Alpha,
) {
	pix := b.img.Pix
	cx, cy := g.cx, g.cy
	invR := 1.0 / g.radius
	if ramp.allOpaque {
		for y := rect.Min.Y; y < rect.Max.Y; y++ {
			mi := mask.PixOffset(rect.Min.X, y)
			di := b.img.PixOffset(rect.Min.X, y)
			py := float64(float32(y) + 0.5 - cy)
			py2 := py * py
			px := float64(float32(rect.Min.X) + 0.5 - cx)
			for x := rect.Min.X; x < rect.Max.X; x, mi, di, px = x+1, mi+1, di+4, px+1 {
				m := mask.Pix[mi]
				if m == 0 {
					continue
				}
				t := float32(math.Sqrt(px*px+py2)) * invR
				cr, cg, cb := ramp.sampleOpaque(t)
				blendOpaqueMaskPixel(pix[di:di+4:di+4], m, cr, cg, cb)
			}
		}
		return
	}
	for y := rect.Min.Y; y < rect.Max.Y; y++ {
		mi := mask.PixOffset(rect.Min.X, y)
		di := b.img.PixOffset(rect.Min.X, y)
		py := float64(float32(y) + 0.5 - cy)
		py2 := py * py
		px := float64(float32(rect.Min.X) + 0.5 - cx)
		for x := rect.Min.X; x < rect.Max.X; x, mi, di, px = x+1, mi+1, di+4, px+1 {
			m := uint32(mask.Pix[mi])
			if m == 0 {
				continue
			}
			t := float32(math.Sqrt(px*px+py2)) * invR
			cr, cg, cb, ca := ramp.sampleAlpha(t)
			blendAlphaMaskPixel(pix[di:di+4:di+4], m, cr, cg, cb, ca)
		}
	}
}

func clampRoundU8(v float32) uint8 {
	if !(v > 0) {
		return 0
	}
	if v >= 255 {
		return 255
	}
	return uint8(v + 0.5)
}

// drawGradientBorder paints the four edge strips, each a flat sample of
// the gradient, exactly as the GPU backends do.
func (r *renderer) drawGradientBorder(cmd *gui.RenderCmd) {
	if cmd.Gradient == nil || len(cmd.Gradient.Stops) == 0 {
		return
	}
	s := r.scale
	rects := gui.GradientBorderRects(cmd)
	strips := gpu.SnapBorderStrips(cmd.X, cmd.Y, cmd.W, cmd.H, cmd.Thickness, s)
	for i := range rects {
		rc := &rects[i]
		x, y, w, h := strips[i].X, strips[i].Y, strips[i].W, strips[i].H
		if rc.Color.A == 0 || !validBox(x, y, w, h) {
			continue
		}
		region := r.buf.region(x, y, w, h)
		if isInt32(x) && isInt32(y) && isInt32(w) && isInt32(h) {
			r.buf.fillRectSolid(region, rc.Color)
			continue
		}
		r.buf.fillPath(region, r.buf.solid(rc.Color),
			func(z *vector.Rasterizer, ox, oy float32) {
				pathRect(z, ox, oy, x, y, w, h)
			})
	}
}
