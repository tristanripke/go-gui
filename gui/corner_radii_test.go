package gui

import (
	"math"
	"strings"
	"testing"
)

func TestCornerRadiiEmitsPerCornerAndKeepsUniformFastPath(t *testing.T) {
	runFrame := func(t *testing.T, view func(*Window) View) *Window {
		t.Helper()
		w := NewTestWindow(t, WindowCfg{Width: 400, Height: 300})
		w.TestRender(view)
		return w
	}

	t.Run("single_corner_rounded", func(t *testing.T) {
		w := runFrame(t, func(_ *Window) View {
			return Column(ContainerCfg{
				Content: []View{
					Column(ContainerCfg{
						Width:        120,
						Height:       80,
						Sizing:       FixedFixed,
						Color:        RGB(20, 40, 60),
						SizeBorder:   BorderPx(2),
						ColorBorder:  RGB(200, 200, 200),
						CornerRadii:  CornerRadii{TopLeft: RadiusPx(14)},
						ClipContents: true,
					}),
				},
			})
		})

		var sawRect, sawStroke, sawStencil bool
		for _, cmd := range w.Renderers() {
			switch cmd.Kind {
			case RenderRect:
				if cmd.W == 120 && cmd.H == 80 {
					sawRect = true
					if cmd.CornerRadii != ([4]float32{14, 0, 0, 0}) {
						t.Fatalf("RenderRect CornerRadii = %v, want [14 0 0 0]", cmd.CornerRadii)
					}
				}
			case RenderStrokeRect:
				if cmd.W == 120 && cmd.H == 80 {
					sawStroke = true
					if cmd.CornerRadii != ([4]float32{14, 0, 0, 0}) {
						t.Fatalf("RenderStrokeRect CornerRadii = %v, want [14 0 0 0]", cmd.CornerRadii)
					}
				}
			case RenderStencilBegin:
				sawStencil = true
				if cmd.CornerRadii != ([4]float32{12, 0, 0, 0}) {
					t.Fatalf("RenderStencilBegin CornerRadii = %v, want [12 0 0 0]", cmd.CornerRadii)
				}
			}
		}
		if !sawRect || !sawStroke || !sawStencil {
			t.Fatalf("missing commands: rect=%v stroke=%v stencil=%v", sawRect, sawStroke, sawStencil)
		}
	})

	t.Run("equal_corners_collapse_to_uniform_radius", func(t *testing.T) {
		w := runFrame(t, func(_ *Window) View {
			return Column(ContainerCfg{
				Content: []View{
					Column(ContainerCfg{
						Width:  100,
						Height: 60,
						Sizing: FixedFixed,
						Color:  RGB(10, 20, 30),
						CornerRadii: CornerRadii{
							TopLeft:     RadiusPx(8),
							TopRight:    RadiusPx(8),
							BottomRight: RadiusPx(8),
							BottomLeft:  RadiusPx(8),
						},
					}),
				},
			})
		})

		for _, cmd := range w.Renderers() {
			if cmd.Kind == RenderRect && cmd.W == 100 && cmd.H == 60 {
				if cmd.HasCornerRadii() {
					t.Fatalf("equal CornerRadii should collapse to uniform Radius, got %v", cmd.CornerRadii)
				}
				if cmd.Radius != 8 {
					t.Fatalf("Radius = %v, want 8", cmd.Radius)
				}
				return
			}
		}
		t.Fatal("expected RenderRect command")
	})

	t.Run("role_resolution", func(t *testing.T) {
		w := runFrame(t, func(_ *Window) View {
			return Column(ContainerCfg{
				Content: []View{
					Column(ContainerCfg{
						Width:       100,
						Height:      60,
						Sizing:      FixedFixed,
						Color:       RGB(10, 20, 30),
						CornerRadii: CornerRadii{TopLeft: RadiusLarge, BottomRight: RadiusSmall},
					}),
				},
			})
		})

		wantTL := w.themeRef().RadiusLarge
		wantBR := w.themeRef().RadiusSmall
		for _, cmd := range w.Renderers() {
			if cmd.Kind == RenderRect && cmd.W == 100 && cmd.H == 60 {
				want := [4]float32{wantTL, 0, wantBR, 0}
				if cmd.CornerRadii != want {
					t.Fatalf("CornerRadii = %v, want %v", cmd.CornerRadii, want)
				}
				return
			}
		}
		t.Fatal("expected RenderRect command")
	})
}

func TestCornerRadiiFocusOutlinePropagates(t *testing.T) {
	for _, tc := range []struct {
		name  string
		inset bool
		want  [4]float32
	}{
		// Outset: out = gap(2) + width(2) = +4 -> TL=16, TR=0, BR=10, BL=0.
		{"outset", false, [4]float32{16, 0, 10, 0}},
		// Inset: out = -gap(-2) = -2 -> TL=10, TR=0, BR=4, BL=0.
		{"inset", true, [4]float32{10, 0, 4, 0}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := NewTestWindow(t, WindowCfg{Width: 300, Height: 200})
			s := &Shape{
				shapeType: shapeRectangle,
				X:         20,
				Y:         20,
				Width:     100,
				Height:    40,
				Opacity:   1,
				fx: &shapeEffects{
					cornerRadii:    [4]float32{12, 0, 6, 0},
					hasCornerRadii: true,
					focusOutline: focusOutline{
						width: 2,
						gap:   2,
						color: Blue,
						inset: tc.inset,
					},
				},
			}
			w.renderers = w.renderers[:0]
			renderFocusOutline(s, makeClip(0, 0, 300, 200), w)
			if len(w.renderers) != 1 {
				t.Fatalf("expected 1 focus outline cmd, got %d", len(w.renderers))
			}
			cmd := w.renderers[0]
			if cmd.Kind != RenderStrokeRect {
				t.Fatalf("kind = %v, want RenderStrokeRect", cmd.Kind)
			}
			if cmd.CornerRadii != tc.want || cmd.Radius != 0 {
				t.Fatalf("focus outline CornerRadii=%v Radius=%v, want %v / 0",
					cmd.CornerRadii, cmd.Radius, tc.want)
			}
		})
	}
}

func TestCornerRadiiClippedChildImage(t *testing.T) {
	w := NewTestWindow(t, WindowCfg{Width: 300, Height: 200})
	w.TestRender(func(_ *Window) View {
		return Column(ContainerCfg{
			Width:      100,
			Height:     40,
			Sizing:     FixedFixed,
			Clip:       true,
			Padding:    NoPadding,
			SizeBorder: NoBorder,
			CornerRadii: CornerRadii{
				TopLeft:  RadiusPx(32),
				TopRight: RadiusPx(32),
			},
			Content: []View{
				Image(ImageCfg{
					Src:    "mem:test-corner-img",
					Width:  100,
					Height: 40,
				}),
			},
		})
	})

	for _, cmd := range w.Renderers() {
		if cmd.Kind == RenderImage {
			want := [4]float32{32, 32, 0, 0}
			if cmd.CornerRadii != want || cmd.ClipRadius != 0 {
				t.Fatalf("RenderImage CornerRadii=%v ClipRadius=%v, want %v / 0",
					cmd.CornerRadii, cmd.ClipRadius, want)
			}
			return
		}
	}
	t.Fatal("expected RenderImage command")
}

func TestCornerRadiiGradientBorderPropagates(t *testing.T) {
	w := NewTestWindow(t, WindowCfg{Width: 300, Height: 200})
	grad := &GradientDef{
		Type:      GradientLinear,
		Direction: GradientToRight,
		Stops: []GradientStop{
			{Pos: 0, Color: Red},
			{Pos: 1, Color: Blue},
		},
	}
	w.TestRender(func(_ *Window) View {
		return Column(ContainerCfg{
			Width:          120,
			Height:         60,
			Sizing:         FixedFixed,
			SizeBorder:     BorderPx(3),
			BorderGradient: grad,
			CornerRadii: CornerRadii{
				TopLeft:     RadiusPx(16),
				BottomRight: RadiusPx(8),
			},
		})
	})

	for _, cmd := range w.Renderers() {
		if cmd.Kind == RenderGradientBorder {
			want := [4]float32{16, 0, 8, 0}
			if !cmd.HasCornerRadii() || cmd.CornerRadii != want {
				t.Fatalf("RenderGradientBorder HasCornerRadii=%v CornerRadii=%v, want true / %v",
					cmd.HasCornerRadii(), cmd.CornerRadii, want)
			}
			return
		}
	}
	t.Fatal("expected RenderGradientBorder command")
}

func TestCornerRadiiPDFPerCornerArcs(t *testing.T) {
	grad := &GradientDef{
		Type:      GradientLinear,
		Direction: GradientToRight,
		Stops: []GradientStop{
			{Pos: 0, Color: Red},
			{Pos: 1, Color: Blue},
		},
	}
	cases := []struct {
		name      string
		cmd       RenderCmd
		wantCurve int
	}{
		{
			name: "rect_one_corner",
			cmd: RenderCmd{
				Kind: RenderRect, X: 10, Y: 10, W: 100, H: 60,
				Color: Red, Fill: true,
				CornerRadii: [4]float32{12, 0, 0, 0},
			},
			wantCurve: 1,
		},
		{
			name: "stroke_two_corners",
			cmd: RenderCmd{
				Kind: RenderStrokeRect, X: 10, Y: 10, W: 100, H: 60,
				Color: Blue, Thickness: 2,
				CornerRadii: [4]float32{12, 0, 8, 0},
			},
			wantCurve: 2,
		},
		{
			name: "gradient_border_two_corners",
			cmd: RenderCmd{
				Kind: RenderGradientBorder, X: 10, Y: 10, W: 100, H: 60,
				Thickness: 2, Gradient: grad,
				CornerRadii: [4]float32{16, 0, 8, 0},
			},
			wantCurve: 2,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			j := testPrintJob(t)
			if err := renderToPDF([]RenderCmd{tc.cmd}, j, 400, 300); err != nil {
				t.Fatalf("renderToPDF: %v", err)
			}
			content := pdfPageContent(t, j.OutputPath)
			got := strings.Count(content, " c\n")
			if got != tc.wantCurve {
				t.Fatalf("PDF cubic curve count = %d, want %d\ncontent:\n%s",
					got, tc.wantCurve, content)
			}
		})
	}
}

func TestCornerRadiiClampBeforeInsetRTLAndValidate(t *testing.T) {
	// 100x100 box with CornerRadii=[200, 20, 0, 0] clamps to [90.909, 9.091, 0, 0].
	// With SizeBorder=10, inner TR must be 0 (not 10 from unclamped inset).
	s := &Shape{
		shapeType:  shapeRectangle,
		Width:      100,
		Height:     100,
		SizeBorder: 10,
		fx: &shapeEffects{
			cornerRadii:    [4]float32{200, 20, 0, 0},
			hasCornerRadii: true,
		},
	}
	stencil := buildContentStencilCmd(s)
	if stencil.CornerRadii[1] != 0 {
		t.Fatalf("stencil inner TR = %v, want 0 (clamped outer 9.09 < border 10)", stencil.CornerRadii[1])
	}
	if math.Abs(float64(stencil.CornerRadii[0]-(100.0*200.0/220.0-10.0))) > 0.01 {
		t.Fatalf("stencil inner TL = %v, want ~80.91", stencil.CornerRadii[0])
	}

	// RTL container swaps logical Padding.Left (leading=physical right) and Padding.Right (trailing=physical left).
	rtlShape := &Shape{
		shapeType: shapeRectangle,
		Axis:      axisLeftToRight,
		Clip:      true,
		TextDir:   TextDirRTL,
		Padding:   Padding{Left: 12, Right: 2},
		fx: &shapeEffects{
			cornerRadii:    [4]float32{20, 20, 0, 0},
			hasCornerRadii: true,
		},
	}
	_, rtlCorners := resolveClipCornerRadii(0, [4]float32{}, rtlShape)
	if rtlCorners != ([4]float32{18, 8, 0, 0}) {
		t.Fatalf("RTL resolveClipCornerRadii = %v, want [18 8 0 0]", rtlCorners)
	}

	// render_validate rejects NaN in CornerRadii.
	nan := float32(math.NaN())
	if rendererValidForDraw(RenderCmd{
		Kind: RenderRect, W: 50, H: 50, Fill: true,
		CornerRadii: [4]float32{nan, 0, 0, 0},
	}) {
		t.Fatal("rendererValidForDraw accepted NaN in RenderRect CornerRadii")
	}
}
