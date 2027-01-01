//go:build !wasm

package soft

import (
	"testing"

	"github.com/go-gui-org/go-gui/gui"
	"github.com/go-gui-org/go-gui/gui/backend/internal/gpu"
)

func TestRenderPerCornerRadiiPixels(t *testing.T) {
	w := newWin(t, 80, 80, func(_ *gui.Window) gui.View {
		return gui.Column(gui.ContainerCfg{
			Width:      80,
			Height:     80,
			Sizing:     gui.FixedFixed,
			Color:      gui.RGB(255, 255, 255),
			SizeBorder: gui.NoBorder,
			Padding:    gui.PadAll(10),
			Content: []gui.View{
				gui.Column(gui.ContainerCfg{
					Width:       60,
					Height:      60,
					Sizing:      gui.FixedFixed,
					Color:       gui.RGB(0, 0, 200),
					SizeBorder:  gui.NoBorder,
					CornerRadii: gui.CornerRadii{TopLeft: gui.RadiusPx(16)},
				}),
			},
		})
	})

	img, err := RenderToImage(w, 1)
	if err != nil {
		t.Fatalf("RenderToImage: %v", err)
	}

	// Inner box occupies [10..70, 10..70].
	// Top-left pixel (11, 11) is cut away by the 16px TL arc -> white background.
	tl := img.RGBAAt(11, 11)
	if tl.R < 200 || tl.G < 200 || tl.B < 200 {
		t.Fatalf("top-left (11,11) = %v, want background white (rounded corner)", tl)
	}

	// Top-right (68, 11), bottom-right (68, 68), bottom-left (11, 68) stay square -> blue fill.
	for _, pt := range [][2]int{{68, 11}, {68, 68}, {11, 68}} {
		c := img.RGBAAt(pt[0], pt[1])
		if c.R > 20 || c.G > 20 || c.B < 180 {
			t.Fatalf("square corner (%d,%d) = %v, want blue fill", pt[0], pt[1], c)
		}
	}
}

func TestRenderPerCornerStrokeAndStencilPixels(t *testing.T) {
	w := newWin(t, 80, 80, func(_ *gui.Window) gui.View {
		return gui.Column(gui.ContainerCfg{
			Width:      80,
			Height:     80,
			Sizing:     gui.FixedFixed,
			Color:      gui.RGB(255, 255, 255),
			SizeBorder: gui.NoBorder,
			Padding:    gui.PadAll(10),
			Content: []gui.View{
				gui.Column(gui.ContainerCfg{
					Width:        60,
					Height:       60,
					Sizing:       gui.FixedFixed,
					Padding:      gui.PaddingNone,
					SizeBorder:   gui.BorderPx(2),
					ColorBorder:  gui.RGB(200, 0, 0),
					CornerRadii:  gui.CornerRadii{BottomRight: gui.RadiusPx(18)},
					ClipContents: true,
					Content: []gui.View{
						gui.Column(gui.ContainerCfg{
							Width:      60,
							Height:     60,
							Sizing:     gui.FixedFixed,
							SizeBorder: gui.NoBorder,
							Radius:     gui.NoRadius,
							Color:      gui.RGB(0, 180, 0),
						}),
					},
				}),
			},
		})
	})

	img, err := RenderToImage(w, 1)
	if err != nil {
		t.Fatalf("RenderToImage: %v", err)
	}

	// Bottom-right (68, 68) is outside the 18px BR arc -> background white.
	br := img.RGBAAt(68, 68)
	if br.R < 200 || br.G < 200 || br.B < 200 {
		t.Fatalf("bottom-right (68,68) = %v, want background white (clipped + rounded)", br)
	}

	// Top-left (13, 13) inside border is square -> child green fill.
	tl := img.RGBAAt(13, 13)
	if tl.G < 150 || tl.R > 40 {
		t.Fatalf("top-left inner (13,13) = %v, want green child fill", tl)
	}
}

func TestRenderPerCornerCSSL3Parity100x40(t *testing.T) {
	// 100x40 box with TL=TR=32, BL=BR=0: radius 32 exceeds min(W/2, H/2)=20.
	// Soft rasterization and GPU SDCornerRadiiBox must agree across every pixel.
	const ox, oy, bw, bh = 10, 10, 100, 40
	cr := [4]float32{32, 32, 0, 0}

	w := newWin(t, 120, 60, func(_ *gui.Window) gui.View {
		return gui.Column(gui.ContainerCfg{
			Width:      120,
			Height:     60,
			Sizing:     gui.FixedFixed,
			Color:      gui.RGB(255, 255, 255),
			SizeBorder: gui.NoBorder,
			Padding:    gui.PadAll(10),
			Content: []gui.View{
				gui.Column(gui.ContainerCfg{
					Width:      bw,
					Height:     bh,
					Sizing:     gui.FixedFixed,
					Color:      gui.RGB(0, 0, 200),
					SizeBorder: gui.NoBorder,
					CornerRadii: gui.CornerRadii{
						TopLeft:  gui.RadiusPx(32),
						TopRight: gui.RadiusPx(32),
					},
				}),
			},
		})
	})

	img, err := RenderToImage(w, 1)
	if err != nil {
		t.Fatalf("RenderToImage: %v", err)
	}

	// Verify pixel-by-pixel parity between Soft and GPU SDF math outside the 1px AA band.
	for y := range bh {
		for x := range bw {
			px := float32(x) + 0.5 - float32(bw)/2
			py := float32(y) + 0.5 - float32(bh)/2
			d := gpu.SDCornerRadiiBox(px, py, float32(bw)/2, float32(bh)/2, cr)
			c := img.RGBAAt(ox+x, oy+y)
			if d > 1.2 {
				if c.R < 200 || c.G < 200 || c.B < 200 {
					t.Fatalf("pixel (%d,%d) d=%v: soft=%+v, want background white", x, y, d, c)
				}
			} else if d < -1.2 {
				if c.R > 30 || c.G > 30 || c.B < 170 {
					t.Fatalf("pixel (%d,%d) d=%v: soft=%+v, want blue fill", x, y, d, c)
				}
			}
		}
	}
}

func TestRenderPerCornerClippedChildImagePixels(t *testing.T) {
	memKey := gui.UseImage("corner-radii-child-img", 1, 1, []byte{220, 20, 20, 255})
	if memKey == "" {
		t.Fatal("UseImage refused buffer")
	}
	t.Cleanup(func() { gui.DropImage("corner-radii-child-img") })

	w := newWin(t, 120, 60, func(_ *gui.Window) gui.View {
		return gui.Column(gui.ContainerCfg{
			Width:      120,
			Height:     60,
			Sizing:     gui.FixedFixed,
			Color:      gui.RGB(255, 255, 255),
			SizeBorder: gui.NoBorder,
			Padding:    gui.PadAll(10),
			Content: []gui.View{
				gui.Column(gui.ContainerCfg{
					Width:      100,
					Height:     40,
					Sizing:     gui.FixedFixed,
					Clip:       true,
					Padding:    gui.NoPadding,
					SizeBorder: gui.NoBorder,
					CornerRadii: gui.CornerRadii{
						TopLeft:  gui.RadiusPx(32),
						TopRight: gui.RadiusPx(32),
					},
					Content: []gui.View{
						gui.Image(gui.ImageCfg{
							Src:    memKey,
							Width:  100,
							Height: 40,
						}),
					},
				}),
			},
		})
	})

	img, err := RenderToImage(w, 1)
	if err != nil {
		t.Fatalf("RenderToImage: %v", err)
	}

	// Top-left (10+6, 10+6) and top-right (10+93, 10+6) are 4px outside the
	// 32px arc (and would be inside a 20px arc) -> white background.
	for _, pt := range [][2]int{{16, 16}, {103, 16}} {
		if c := img.RGBAAt(pt[0], pt[1]); c.R < 220 || c.G < 220 || c.B < 220 {
			t.Fatalf("rounded top corner (%d,%d) = %+v, want white background", pt[0], pt[1], c)
		}
	}
	// Bottom-left (12, 48) and bottom-right (108, 48) remain square -> red image.
	for _, pt := range [][2]int{{12, 48}, {108, 48}} {
		if c := img.RGBAAt(pt[0], pt[1]); c.R < 200 || c.G > 40 || c.B > 40 {
			t.Fatalf("square bottom corner (%d,%d) = %+v, want red image", pt[0], pt[1], c)
		}
	}
}
