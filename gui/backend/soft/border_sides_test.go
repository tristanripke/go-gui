//go:build !wasm

package soft

import (
	"testing"

	"github.com/go-gui-org/go-gui/gui"
	"github.com/go-gui-org/go-gui/gui/backend/internal/gpu"
)

func TestBorderSidesRoundedCornersNoJuttingPixels(t *testing.T) {
	bg := gui.RGB(20, 20, 20)
	fill := gui.RGB(240, 240, 240)
	border := gui.RGB(220, 30, 30)

	w := newBackendTestWindow(t, gui.WindowCfg{Width: 140, Height: 90, State: new(int)})
	w.SetView(func(*gui.Window) gui.View {
		return gui.Column(gui.ContainerCfg{
			Sizing:     gui.FillFill,
			Color:      bg,
			Padding:    gui.PadAll(20),
			SizeBorder: gui.NoBorder,
			Radius:     gui.NoRadius,
			Content: []gui.View{
				gui.Column(gui.ContainerCfg{
					Sizing:      gui.FixedFixed,
					Width:       100,
					Height:      50,
					Color:       fill,
					Radius:      gui.RadiusPx(16),
					SizeBorder:  gui.BorderPx(4),
					BorderSides: gui.BorderTop,
					ColorBorder: border,
				}),
			},
		})
	})

	img, err := RenderToImage(w, 1)
	Release(w)
	if err != nil {
		t.Fatal(err)
	}

	// Corners of the 100x50 box at (20, 20) are outside the radius-16 arc and
	// must show pure background (no straight border strip jutting past the arc).
	for _, pt := range [][2]int{{20, 20}, {21, 20}, {20, 21}, {119, 20}, {118, 20}, {119, 21}} {
		c := img.RGBAAt(pt[0], pt[1])
		if c.R > 40 || c.G > 40 || c.B > 40 {
			t.Errorf("corner pixel (%d,%d) = %+v, want background (strip jutted past rounded corner)",
				pt[0], pt[1], c)
		}
	}
	// Center of the top edge must show the red border.
	if c := img.RGBAAt(70, 21); c.R < 200 || c.G > 50 {
		t.Errorf("top center pixel (70,21) = %+v, want red border", c)
	}
	// Bottom edge must show fill, not border.
	if c := img.RGBAAt(70, 68); c.R < 220 || c.G < 220 || c.B < 220 {
		t.Errorf("bottom center pixel (70,68) = %+v, want fill", c)
	}
}

func TestBorderSidesBorderGradientPixels(t *testing.T) {
	bg := gui.RGB(255, 255, 255)
	grad := &gui.GradientDef{
		Type: gui.GradientLinear,
		Stops: []gui.GradientStop{
			{Pos: 0, Color: gui.RGB(255, 0, 0)},
			{Pos: 1, Color: gui.RGB(0, 0, 255)},
		},
	}
	w := newBackendTestWindow(t, gui.WindowCfg{Width: 100, Height: 60, State: new(int)})
	w.SetView(func(*gui.Window) gui.View {
		return gui.Column(gui.ContainerCfg{
			Sizing:         gui.FillFill,
			Color:          bg,
			Padding:        gui.NoPadding,
			SizeBorder:     gui.BorderPx(4),
			BorderSides:    gui.BorderTop | gui.BorderBottom,
			BorderGradient: grad,
		})
	})

	img, err := RenderToImage(w, 1)
	Release(w)
	if err != nil {
		t.Fatal(err)
	}

	// Top edge sampled at pos 0 -> pure red.
	if c := img.RGBAAt(50, 1); c.R < 240 || c.B > 15 {
		t.Errorf("top edge (50,1) = %+v, want red", c)
	}
	// Bottom edge sampled at pos 0.25 -> mix of red and blue (~191, 0, 64).
	if c := img.RGBAAt(50, 58); c.R < 150 || c.B < 40 {
		t.Errorf("bottom edge (50,58) = %+v, want gradient mix", c)
	}
	// Left and right midpoints must be pure background (no border drawn there).
	for _, pt := range [][2]int{{1, 30}, {98, 30}} {
		if c := img.RGBAAt(pt[0], pt[1]); c.R < 245 || c.G < 245 || c.B < 245 {
			t.Errorf("unbordered side pixel (%d,%d) = %+v, want white background", pt[0], pt[1], c)
		}
	}
}

func TestBorderSidesFractionalDPINoSeamOrDoubleBlend(t *testing.T) {
	bg := gui.RGB(255, 255, 255)
	// Translucent red over white blends to ~(255, 127, 127).
	// A double-blended overlap pixel would drop G/B to ~63.
	border := gui.RGBA(255, 0, 0, 128)

	for _, scale := range []float32{1.25, 1.5, 1.75} {
		w := newBackendTestWindow(t, gui.WindowCfg{Width: 120, Height: 80, State: new(int)})
		w.SetView(func(*gui.Window) gui.View {
			return gui.Column(gui.ContainerCfg{
				Sizing:     gui.FillFill,
				Color:      bg,
				Padding:    gui.PadAll(10),
				SizeBorder: gui.NoBorder,
				Radius:     gui.NoRadius,
				Content: []gui.View{
					gui.Column(gui.ContainerCfg{
						Sizing:      gui.FixedFixed,
						Width:       80,
						Height:      40,
						Color:       bg,
						SizeBorder:  gui.BorderPx(2),
						BorderSides: gui.BorderTop | gui.BorderLeft | gui.BorderBottom,
						ColorBorder: border,
					}),
				},
			})
		})

		img, err := RenderToImage(w, scale)
		Release(w)
		if err != nil {
			t.Fatal(err)
		}

		dx, dy, dw, dh := gpu.SnapRect(10, 10, 80, 40, scale)
		wantT := int(gpu.SnapThickness(2, scale))
		x0, y0, x1, y1 := int(dx), int(dy), int(dx+dw), int(dy+dh)

		// Every pixel along the left column from y0 to y1 must be single-blended
		// red (no white seam gap, no dark double-blended overlap).
		for y := y0; y < y1; y++ {
			c := img.RGBAAt(x0, y)
			if c.R < 245 || c.G < 100 || c.G > 155 || c.B < 100 || c.B > 155 {
				t.Fatalf("scale=%v left edge (%d,%d) = %+v, want single-blend ~(255,127,127)",
					scale, x0, y, c)
			}
		}
		// Top and bottom strips at midpoint X must both be exactly wantT pixels tall.
		midX := (x0 + x1) / 2
		topCount, botCount := 0, 0
		for y := y0; y < y0+wantT+2; y++ {
			if c := img.RGBAAt(midX, y); c.G < 180 {
				topCount++
			}
		}
		for y := y1 - wantT - 2; y < y1; y++ {
			if c := img.RGBAAt(midX, y); c.G < 180 {
				botCount++
			}
		}
		if topCount != wantT || botCount != wantT {
			t.Fatalf("scale=%v top=%dpx bottom=%dpx, want both %dpx",
				scale, topCount, botCount, wantT)
		}
	}
}

func TestBorderSidesRTLPixelInset(t *testing.T) {
	bg := gui.RGB(255, 255, 255)
	border := gui.RGB(255, 0, 0)
	childFill := gui.RGB(0, 180, 0)

	w := newBackendTestWindow(t, gui.WindowCfg{Width: 100, Height: 40, State: new(int)})
	w.SetView(func(*gui.Window) gui.View {
		return gui.Column(gui.ContainerCfg{
			Sizing:      gui.FillFill,
			Color:       bg,
			Padding:     gui.NoPadding,
			TextDir:     gui.TextDirRTL,
			SizeBorder:  gui.BorderPx(4),
			BorderSides: gui.BorderLeft, // leading edge -> physical right in RTL
			ColorBorder: border,
			Content: []gui.View{
				gui.Column(gui.ContainerCfg{
					Sizing:     gui.FillFill,
					Color:      childFill,
					SizeBorder: gui.NoBorder,
					Radius:     gui.NoRadius,
				}),
			},
		})
	})

	img, err := RenderToImage(w, 1)
	Release(w)
	if err != nil {
		t.Fatal(err)
	}

	// Physical right 4px should be red border; physical left should be green child fill.
	if c := img.RGBAAt(98, 20); c.R < 240 || c.G > 15 {
		t.Errorf("RTL right edge (98,20) = %+v, want red border", c)
	}
	if c := img.RGBAAt(1, 20); c.G < 160 || c.R > 15 {
		t.Errorf("RTL left edge (1,20) = %+v, want green child fill", c)
	}
}
