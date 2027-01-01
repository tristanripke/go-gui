package soft

import (
	"image"
	"image/color"
	"math"
	"testing"

	"github.com/go-gui-org/go-gui/gui"
)

func makeTestMask(w, h int) *image.Alpha {
	m := image.NewAlpha(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			switch (x + y) % 4 {
			case 0:
				m.SetAlpha(x, y, color.Alpha{A: 0})
			case 1:
				m.SetAlpha(x, y, color.Alpha{A: 85})
			case 2:
				m.SetAlpha(x, y, color.Alpha{A: 190})
			default:
				m.SetAlpha(x, y, color.Alpha{A: 255})
			}
		}
	}
	return m
}

func makeSeededBuffer(w, h int) buffer {
	b := buffer{img: image.NewRGBA(image.Rect(0, 0, w, h))}
	for y := range h {
		for x := range w {
			i := b.img.PixOffset(x, y)
			b.img.Pix[i+0] = uint8((x*7 + y*3) & 0xff)
			b.img.Pix[i+1] = uint8((x*5 + y*11) & 0xff)
			b.img.Pix[i+2] = uint8((x*13 + y*2) & 0xff)
			b.img.Pix[i+3] = 220
		}
	}
	return b
}

func referenceCompositeSampled(b *buffer, region image.Rectangle, src image.Image, mask *image.Alpha) {
	rect := region.Intersect(b.img.Bounds())
	for y := rect.Min.Y; y < rect.Max.Y; y++ {
		for x := rect.Min.X; x < rect.Max.X; x++ {
			m := uint32(mask.AlphaAt(x, y).A)
			if m == 0 {
				continue
			}
			ma := m * 0x101
			sr, sg, sb, sa := src.At(x, y).RGBA()
			a := 0xffff - (sa * ma / 0xffff)
			i := b.img.PixOffset(x, y)
			p := b.img.Pix[i : i+4 : i+4]
			p[0] = uint8((uint32(p[0])*0x101*a + sr*ma) / 0xffff >> 8)
			p[1] = uint8((uint32(p[1])*0x101*a + sg*ma) / 0xffff >> 8)
			p[2] = uint8((uint32(p[2])*0x101*a + sb*ma) / 0xffff >> 8)
			p[3] = uint8((uint32(p[3])*0x101*a + sa*ma) / 0xffff >> 8)
		}
	}
}

func assertBuffersNearEqual(t *testing.T, got, want *image.RGBA, tol int) {
	t.Helper()
	if len(got.Pix) != len(want.Pix) {
		t.Fatalf("buffer len mismatch: %d vs %d", len(got.Pix), len(want.Pix))
	}
	for i := range got.Pix {
		d := int(got.Pix[i]) - int(want.Pix[i])
		if d < 0 {
			d = -d
		}
		if d > tol {
			px := i / 4
			ch := i % 4
			t.Fatalf("pixel %d channel %d: got %d, want %d (tol %d)",
				px, ch, got.Pix[i], want.Pix[i], tol)
		}
	}
}

func TestCompositeGradientParity(t *testing.T) {
	const w, h = 64, 48
	region := image.Rect(0, 0, w, h)
	mask := makeTestMask(w, h)

	cases := []struct {
		name string
		src  *gradientSrc
	}{
		{
			name: "linear_opaque",
			src: &gradientSrc{
				cx: 32, cy: 24, hw: 32, hh: 24, dx: 0.8, dy: 0.6,
				stops: []gui.GradientStop{
					{Pos: 0, Color: gui.RGBA(255, 20, 40, 255)},
					{Pos: 0.5, Color: gui.RGBA(40, 200, 80, 255)},
					{Pos: 1, Color: gui.RGBA(20, 60, 240, 255)},
				},
			},
		},
		{
			name: "linear_alpha",
			src: &gradientSrc{
				cx: 32, cy: 24, hw: 32, hh: 24, dx: 1, dy: 0,
				stops: []gui.GradientStop{
					{Pos: 0, Color: gui.RGBA(255, 0, 0, 0)},
					{Pos: 0.4, Color: gui.RGBA(0, 255, 0, 128)},
					{Pos: 1, Color: gui.RGBA(0, 0, 255, 255)},
				},
			},
		},
		{
			name: "radial_opaque",
			src: &gradientSrc{
				radial: true, cx: 30, cy: 22, hw: 32, hh: 24, radius: 28,
				stops: []gui.GradientStop{
					{Pos: 0, Color: gui.RGBA(250, 220, 40, 255)},
					{Pos: 1, Color: gui.RGBA(30, 40, 90, 255)},
				},
			},
		},
		{
			name: "radial_alpha",
			src: &gradientSrc{
				radial: true, cx: 32, cy: 24, hw: 32, hh: 24, radius: 30,
				stops: []gui.GradientStop{
					{Pos: 0, Color: gui.RGBA(200, 100, 255, 200)},
					{Pos: 0.5, Color: gui.RGBA(200, 100, 255, 60)},
					{Pos: 1, Color: gui.RGBA(0, 0, 0, 0)},
				},
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fast := makeSeededBuffer(w, h)
			ref := makeSeededBuffer(w, h)
			fast.compositeGradient(region, tc.src, mask)
			referenceCompositeSampled(&ref, region, tc.src, mask)
			// Allow <=1 LSB for float32 vs float64 rounding in precomputed slopes.
			assertBuffersNearEqual(t, fast.img, ref.img, 1)
		})
	}
}

func TestCompositeImageParityAndExtremeCoords(t *testing.T) {
	const w, h = 64, 48
	region := image.Rect(0, 0, w, h)
	mask := makeTestMask(w, h)

	srcImg := image.NewNRGBA(image.Rect(0, 0, 16, 12))
	for y := range 12 {
		for x := range 16 {
			srcImg.SetNRGBA(x, y, color.NRGBA{
				R: uint8(x * 16),
				G: uint8(y * 20),
				B: uint8((x + y) * 9),
				A: uint8(120 + (x*7)%135),
			})
		}
	}

	cases := []struct {
		name    string
		nearest bool
		alpha   float32
		scaleX  float32
		scaleY  float32
		dstX    float32
		dstY    float32
	}{
		{"nearest_opaque", true, 1, 16.0 / 64.0, 12.0 / 48.0, 0, 0},
		{"nearest_translucent_drift", true, 0.65, 1.0 / 3.0, 1.0 / 7.0, 0.25, -0.25},
		{"bilinear_opaque", false, 1, 16.0 / 64.0, 12.0 / 48.0, 0, 0},
		{"bilinear_translucent", false, 0.5, 0.37, 0.29, 3.5, 2.5},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			src := &imageSrc{
				src: srcImg, srcW: 16, srcH: 12,
				dstX: tc.dstX, dstY: tc.dstY,
				scaleX: tc.scaleX, scaleY: tc.scaleY,
				alpha: tc.alpha, nearest: tc.nearest,
			}
			fast := makeSeededBuffer(w, h)
			ref := makeSeededBuffer(w, h)
			fast.compositeImage(region, src, mask)
			referenceCompositeSampled(&ref, region, src, mask)
			assertBuffersNearEqual(t, fast.img, ref.img, 0)
		})
	}

	// Extreme / non-finite coordinates must clamp cleanly without integer
	// overflow or out-of-bounds slice panics.
	for _, nearest := range []bool{false, true} {
		for _, scale := range []float32{-1e30, 1e30, float32(math.NaN()), float32(math.Inf(1)), float32(math.Inf(-1))} {
			src := &imageSrc{
				src: srcImg, srcW: 16, srcH: 12,
				scaleX: scale, scaleY: scale,
				alpha: 1, nearest: nearest,
			}
			b := makeSeededBuffer(8, 8)
			b.compositeImage(image.Rect(0, 0, 8, 8), src, makeTestMask(8, 8))
		}
	}
}

func TestFillRectSolidParity(t *testing.T) {
	const w, h = 32, 24
	region := image.Rect(4, 3, 28, 20)
	fullMask := image.NewAlpha(image.Rect(0, 0, region.Dx(), region.Dy()))
	for i := range fullMask.Pix {
		fullMask.Pix[i] = 255
	}

	for _, col := range []gui.Color{
		gui.RGBA(200, 100, 50, 255),
		gui.RGBA(200, 100, 50, 128),
		gui.RGBA(10, 20, 30, 0),
	} {
		fast := makeSeededBuffer(w, h)
		ref := makeSeededBuffer(w, h)
		fast.fillRectSolid(region, col)
		ref.compositeUniform(region, ref.solid(col).(*image.Uniform), fullMask)
		assertBuffersNearEqual(t, fast.img, ref.img, 0)
	}
}

func referenceCompositeUniform(dst *image.RGBA, region image.Rectangle, src *image.Uniform, mask *image.Alpha) {
	sr, sg, sb, sa := src.RGBA()
	rect := region.Intersect(dst.Bounds())
	for y := rect.Min.Y; y < rect.Max.Y; y++ {
		for x := rect.Min.X; x < rect.Max.X; x++ {
			m := uint32(mask.AlphaAt(x-region.Min.X, y-region.Min.Y).A)
			if m == 0 {
				continue
			}
			ma := m * 0x101
			a := 0xffff - (sa * ma / 0xffff)
			i := dst.PixOffset(x, y)
			dst.Pix[i+0] = uint8((uint32(dst.Pix[i+0])*0x101*a + sr*ma) / 0xffff >> 8)
			dst.Pix[i+1] = uint8((uint32(dst.Pix[i+1])*0x101*a + sg*ma) / 0xffff >> 8)
			dst.Pix[i+2] = uint8((uint32(dst.Pix[i+2])*0x101*a + sb*ma) / 0xffff >> 8)
			dst.Pix[i+3] = uint8((uint32(dst.Pix[i+3])*0x101*a + sa*ma) / 0xffff >> 8)
		}
	}
}

func TestCompositeUniformParity(t *testing.T) {
	colors := []gui.Color{
		gui.RGBA(210, 90, 40, 255), // opaque (triggers 0xff span + copy-doubling)
		gui.RGBA(210, 90, 40, 128), // translucent
		gui.RGBA(15, 240, 180, 1),  // barely visible translucent
		gui.RGBA(0, 0, 0, 0),       // transparent
		gui.RGBA(255, 255, 255, 255),
	}

	const bufW, bufH = 32, 10
	for width := 1; width <= 25; width++ {
		for _, offX := range []int{0, 1, 3} {
			region := image.Rect(offX, 1, offX+width, 1+bufH-2)
			mask := image.NewAlpha(image.Rect(0, 0, width, region.Dy()))
			for y := range region.Dy() {
				for x := range width {
					var mv uint8
					switch y {
					case 0:
						mv = 0x00 // full 8-byte zero span
					case 1:
						mv = 0xff // full 8-byte 0xff span + copy-doubling (>4px)
					case 2:
						if x < 9 {
							mv = 0x00
						} else if x < 20 {
							mv = 0xff
						} else {
							mv = 0x7f
						}
					case 3:
						if x%9 == 0 {
							mv = 0x40
						} else if x%9 < 5 {
							mv = 0xff
						} else {
							mv = 0x00
						}
					case 4:
						if x == 0 || x == width-1 {
							mv = 0x80
						} else {
							mv = 0xff // unaligned interior 0xff span
						}
					case 5:
						if x == 0 || x == width-1 {
							mv = 0xff
						} else {
							mv = 0x00 // unaligned interior 0x00 span
						}
					default:
						mv = uint8((x*37 + y*53) & 0xff)
					}
					mask.SetAlpha(x, y, color.Alpha{A: mv})
				}
			}
			for _, col := range colors {
				fast := makeSeededBuffer(bufW, bufH)
				ref := makeSeededBuffer(bufW, bufH)
				u := fast.solid(col).(*image.Uniform)
				fast.compositeUniform(region, u, mask)
				referenceCompositeUniform(ref.img, region, u, mask)
				assertBuffersNearEqual(t, fast.img, ref.img, 0)
			}
		}
	}
}

func TestIsInt32Bounds(t *testing.T) {
	for _, v := range []float32{
		float32(math.NaN()),
		float32(math.Inf(1)),
		float32(math.Inf(-1)),
		1e20,
		-1e20,
		1.5,
		-0.25,
	} {
		if isInt32(v) {
			t.Errorf("isInt32(%v) = true, want false", v)
		}
	}
	for _, v := range []float32{0, -1, 1, 42, -512, 4096} {
		if !isInt32(v) {
			t.Errorf("isInt32(%v) = false, want true", v)
		}
	}
}
