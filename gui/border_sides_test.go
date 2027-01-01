package gui

import (
	"math"
	"testing"
)

func borderTestShape(l *Layout, id string) *Shape {
	if l == nil {
		return nil
	}
	if l.Shape != nil && (l.Shape.ID == id || l.Shape.idKey() == id) {
		return l.Shape
	}
	for i := range l.Children {
		if s := borderTestShape(&l.Children[i], id); s != nil {
			return s
		}
	}
	return nil
}

func TestBorderSidesLayoutSpaceOnlyOnDrawnSides(t *testing.T) {
	w := NewTestWindow(t, WindowCfg{Width: 400, Height: 300})
	w.TestRender(func(_ *Window) View {
		return Column(ContainerCfg{
			ID:          "box",
			Sizing:      FitFit,
			Padding:     NoPadding,
			SizeBorder:  BorderPx(4),
			BorderSides: BorderBottom,
			ColorBorder: Red,
			Content: []View{
				Column(ContainerCfg{ID: "child", Sizing: FixedFixed, Width: 100, Height: 40, SizeBorder: NoBorder}),
			},
		})
	})

	box := borderTestShape(&w.layout, "box")
	child := borderTestShape(&w.layout, "child")
	if box == nil || child == nil {
		t.Fatal("missing box or child")
	}
	// Only bottom border (4px) takes layout space: width=100, height=44.
	if box.Width != 100 || box.Height != 44 {
		t.Fatalf("box size = (%v, %v), want (100, 44)", box.Width, box.Height)
	}
	// Child starts at (0, 0) because top and left borders are absent.
	if child.X != box.X || child.Y != box.Y {
		t.Fatalf("child pos = (%v, %v), want (%v, %v)", child.X, child.Y, box.X, box.Y)
	}
}

func TestBorderSidesRTLMirrorsLeftRight(t *testing.T) {
	w := NewTestWindow(t, WindowCfg{Width: 400, Height: 300})
	w.TestRender(func(_ *Window) View {
		return Column(ContainerCfg{
			ID:          "rtl-box",
			Sizing:      FixedFixed,
			Width:       100,
			Height:      40,
			Padding:     NoPadding,
			TextDir:     TextDirRTL,
			SizeBorder:  BorderPx(4),
			BorderSides: BorderLeft, // leading edge -> physical right in RTL
			ColorBorder: Red,
			Content: []View{
				Column(ContainerCfg{ID: "rtl-child", Sizing: FixedFixed, Width: 50, Height: 20, SizeBorder: NoBorder}),
			},
		})
	})

	box := borderTestShape(&w.layout, "rtl-box")
	child := borderTestShape(&w.layout, "rtl-child")
	if box == nil || child == nil {
		t.Fatal("missing rtl-box or rtl-child")
	}
	// Leading edge (BorderLeft) sits on the physical right in RTL, so the
	// physical left inset is 0 and the 50px child aligns against the right
	// border (X = 100 - 4 - 50 = 46).
	if child.X != box.X+46 {
		t.Fatalf("RTL child X = %v, want %v", child.X, box.X+46)
	}

	// Verify rendered border strip sits at the physical right edge (X=96, W=4).
	var found bool
	for _, cmd := range w.renderers {
		if cmd.Kind == RenderRect && cmd.Color == Red && cmd.W == 4 && cmd.H == 40 {
			if cmd.X != box.X+96 {
				t.Fatalf("RTL leading border strip X = %v, want %v", cmd.X, box.X+96)
			}
			found = true
		}
	}
	if !found {
		t.Fatal("expected physical right border strip under RTL")
	}
}

func TestBorderSidesStripsDoNotOverlapAtCorners(t *testing.T) {
	w := NewTestWindow(t, WindowCfg{Width: 400, Height: 300})
	col := RGBA(255, 0, 0, 128)
	w.TestRender(func(_ *Window) View {
		return Column(ContainerCfg{
			ID:          "l-box",
			Sizing:      FixedFixed,
			Width:       100,
			Height:      60,
			Padding:     NoPadding,
			SizeBorder:  BorderPx(5),
			BorderSides: BorderTop | BorderLeft | BorderBottom,
			ColorBorder: col,
		})
	})

	var strips []RenderCmd
	for _, cmd := range w.renderers {
		if cmd.Kind == RenderRect && cmd.Color == col {
			strips = append(strips, cmd)
		}
	}
	if len(strips) != 3 {
		t.Fatalf("expected 3 border strips, got %d", len(strips))
	}
	// Check pairwise disjointness: no two strips overlap in area.
	for i := range strips {
		for j := i + 1; j < len(strips); j++ {
			a, b := strips[i], strips[j]
			overlapX := a.X < b.X+b.W && b.X < a.X+a.W
			overlapY := a.Y < b.Y+b.H && b.Y < a.Y+a.H
			if overlapX && overlapY {
				t.Fatalf("border strips %d (%+v) and %d (%+v) overlap at corner", i, a, j, b)
			}
		}
	}
}

func TestBorderSidesSquareCornersByDefault(t *testing.T) {
	w := NewTestWindow(t, WindowCfg{Width: 400, Height: 300})
	w.TestRender(func(_ *Window) View {
		return Column(ContainerCfg{
			Sizing: FillFill,
			Content: []View{
				Column(ContainerCfg{
					ID:          "partial-default",
					Sizing:      FixedFixed,
					Width:       80,
					Height:      40,
					SizeBorder:  BorderThin,
					BorderSides: BorderBottom,
					ColorBorder: Red,
				}),
				Column(ContainerCfg{
					ID:          "partial-explicit-r",
					Sizing:      FixedFixed,
					Width:       80,
					Height:      40,
					SizeBorder:  BorderThin,
					BorderSides: BorderBottom,
					Radius:      RadiusPx(8),
					ColorBorder: Red,
				}),
			},
		})
	})

	if r := borderTestShape(&w.layout, "partial-default").Radius; r != 0 {
		t.Fatalf("partial border default Radius = %v, want 0 (square corners)", r)
	}
	if r := borderTestShape(&w.layout, "partial-explicit-r").Radius; r != 8 {
		t.Fatalf("partial border explicit Radius = %v, want 8", r)
	}
}

func TestBorderSidesZeroMatchesBorderAll(t *testing.T) {
	w := NewTestWindow(t, WindowCfg{Width: 400, Height: 300})
	w.TestRender(func(_ *Window) View {
		return Column(ContainerCfg{
			ID:          "all",
			Sizing:      FixedFixed,
			Width:       100,
			Height:      50,
			SizeBorder:  BorderPx(2),
			ColorBorder: Red,
		})
	})
	var strokes int
	for _, cmd := range w.renderers {
		if cmd.Kind == RenderStrokeRect && cmd.Color == Red {
			strokes++
		}
	}
	if strokes != 1 {
		t.Fatalf("expected 1 RenderStrokeRect for zero BorderSides, got %d", strokes)
	}
}

func TestBorderSidesFocusRingDrawsAllFourSides(t *testing.T) {
	w := NewTestWindow(t, WindowCfg{Width: 400, Height: 300})
	focusCol := RGB(0, 120, 255)
	render := func(_ *Window) View {
		return Column(ContainerCfg{
			Sizing: FillFill,
			Content: []View{
				Column(ContainerCfg{
					ID:          "focusable-partial",
					Focusable:   true,
					Sizing:      FixedFixed,
					Width:       100,
					Height:      40,
					SizeBorder:  BorderPx(2),
					BorderSides: BorderBottom,
					ColorBorder: Red,
					AmendLayout: focusRingBorderAmend("focusable-partial", 2, focusCol),
				}),
			},
		})
	}
	w.TestRender(render)
	w.SetFocus("focusable-partial")
	w.EventFn(&Event{Type: EventKeyDown, KeyCode: KeyTab})
	w.SetFocus("focusable-partial")
	w.TestRender(render)

	var foundFocusRing bool
	for _, cmd := range w.renderers {
		if cmd.Kind == RenderStrokeRect && cmd.Color == focusCol && cmd.W == 100 && cmd.H == 40 {
			foundFocusRing = true
		}
	}
	if !foundFocusRing {
		t.Fatal("expected four-sided RenderStrokeRect focus ring on focused partial-border container")
	}
}

func TestBorderSidesResolveClipRadius(t *testing.T) {
	s := &Shape{
		shapeType:   shapeRectangle,
		Clip:        true,
		Radius:      20,
		Padding:     NewPadding(0, 10, 0, 0),
		SizeBorder:  4,
		borderSides: BorderLeft,
	}
	// Left inset = 0+4 = 4, right inset = 10+0 = 10, top/bottom = 0.
	// Max inset = 10 (not 14 as if right also had a border).
	if got := resolveClipRadius(0, s); got != 10 {
		t.Fatalf("resolveClipRadius = %v, want 10", got)
	}
}

func TestBorderSidesRTLCanvasKeepsPhysicalLeft(t *testing.T) {
	w := NewTestWindow(t, WindowCfg{Width: 400, Height: 300})
	w.TestRender(func(_ *Window) View {
		return Canvas(ContainerCfg{
			ID:          "rtl-canvas",
			Sizing:      FixedFixed,
			Width:       100,
			Height:      50,
			Clip:        true,
			TextDir:     TextDirRTL,
			Padding:     NewPadding(0, 12, 0, 4),
			SizeBorder:  BorderPx(6),
			BorderSides: BorderLeft,
			ColorBorder: Red,
		})
	})

	box := borderTestShape(&w.layout, "rtl-canvas")
	if box == nil {
		t.Fatal("missing rtl-canvas")
	}
	// Canvas is always physical LTR even under TextDirRTL: physical left inset
	// is Padding.Left (4) + BorderLeft (6) = 10, not Padding.Right (12).
	if got := box.physicalPaddingLeft(); got != 10 {
		t.Fatalf("Canvas physicalPaddingLeft = %v, want 10", got)
	}
	cb := clipContentBoxIn(box, shapeBounds(box))
	if cb.X != box.X+10 {
		t.Fatalf("Canvas clipContentBoxIn.X = %v, want %v", cb.X, box.X+10)
	}
	// BorderLeft strip on Canvas must remain at physical X=0 (not mirrored to 94).
	var foundLeft bool
	for _, cmd := range w.renderers {
		if cmd.Kind == RenderRect && cmd.Color == Red && cmd.W == 6 && cmd.H == 50 {
			if cmd.X != box.X {
				t.Fatalf("RTL Canvas BorderLeft strip X = %v, want %v", cmd.X, box.X)
			}
			foundLeft = true
		}
	}
	if !foundLeft {
		t.Fatal("expected physical left border strip on RTL Canvas")
	}
}

func TestBorderSidesGroupBoxTitleAbsentEdgeSkipsEraser(t *testing.T) {
	w := NewTestWindow(t, WindowCfg{Width: 400, Height: 300})
	w.TestRender(func(_ *Window) View {
		return Column(ContainerCfg{
			ID:          "gb",
			Title:       "Group",
			Sizing:      FixedFixed,
			Width:       200,
			Height:      80,
			Color:       White,
			SizeBorder:  BorderPx(4),
			BorderSides: BorderLeft, // top edge has no border
			ColorBorder: Red,
		})
	})

	var gbLayout *Layout
	var find func(*Layout)
	find = func(l *Layout) {
		if l.Shape != nil && (l.Shape.ID == "gb" || l.Shape.idKey() == "gb") {
			gbLayout = l
			return
		}
		for i := range l.Children {
			find(&l.Children[i])
		}
	}
	find(&w.layout)
	if gbLayout == nil {
		t.Fatal("missing group box layout")
	}
	if _, _, ok := groupTitleEraser(gbLayout, 10, 40, w); ok {
		t.Fatal("expected no groupTitleEraser when top border is absent")
	}
}

func TestBorderSidesBorderGradientRespectsSides(t *testing.T) {
	w := NewTestWindow(t, WindowCfg{Width: 400, Height: 300})
	grad := &GradientDef{
		Type: GradientLinear,
		Stops: []GradientStop{
			{Pos: 0, Color: Red},
			{Pos: 1, Color: Blue},
		},
	}
	w.TestRender(func(_ *Window) View {
		return Column(ContainerCfg{
			ID:             "grad-box",
			Sizing:         FixedFixed,
			Width:          100,
			Height:         50,
			SizeBorder:     BorderPx(4),
			BorderSides:    BorderTop | BorderBottom,
			BorderGradient: grad,
		})
	})

	var strips []RenderCmd
	for _, cmd := range w.renderers {
		if cmd.Kind == RenderGradientBorder {
			t.Fatal("partial BorderSides with BorderGradient must not emit 4-sided RenderGradientBorder")
		}
		if cmd.Kind == RenderRect && cmd.W == 100 && cmd.H == 4 {
			strips = append(strips, cmd)
		}
	}
	if len(strips) != 2 {
		t.Fatalf("expected 2 gradient border strips (top+bottom), got %d", len(strips))
	}
	if strips[0].Color != Red {
		t.Fatalf("top gradient strip color = %+v, want Red", strips[0].Color)
	}
	if strips[1].Color == strips[0].Color {
		t.Fatalf("bottom gradient strip color %+v should differ from top %+v", strips[1].Color, strips[0].Color)
	}
}

func TestBorderSidesRoundedCornersEmitsStencilClip(t *testing.T) {
	w := NewTestWindow(t, WindowCfg{Width: 400, Height: 300})
	w.TestRender(func(_ *Window) View {
		return Column(ContainerCfg{
			ID:          "rounded-partial",
			Sizing:      FixedFixed,
			Width:       100,
			Height:      40,
			Radius:      RadiusPx(12),
			SizeBorder:  BorderPx(4),
			BorderSides: BorderTop,
			ColorBorder: Red,
		})
	})

	var sawBegin, sawStrip, sawEnd bool
	for _, cmd := range w.renderers {
		switch {
		case cmd.Kind == RenderStencilBegin && cmd.Radius == 12 && cmd.W == 100 && cmd.H == 40:
			sawBegin = true
		case sawBegin && !sawEnd && cmd.Kind == RenderRect && cmd.Color == Red && cmd.H == 4:
			sawStrip = true
		case sawBegin && cmd.Kind == RenderStencilEnd && cmd.Radius == 12:
			sawEnd = true
		}
	}
	if !sawBegin || !sawStrip || !sawEnd {
		t.Fatalf("expected stencil-clipped partial border strip: begin=%v strip=%v end=%v",
			sawBegin, sawStrip, sawEnd)
	}
}

func TestBorderSidesFractionalDPISnapNoSeamOrOverlap(t *testing.T) {
	snapSpan := func(p, size, s float32) (int, int) {
		dp := int(math.Floor(float64(p*s+clipTieBias) + 0.5))
		dEnd := int(math.Floor(float64((p+size)*s+clipTieBias) + 0.5))
		if size > 0 && dEnd == dp {
			dEnd = dp + 1
		}
		return dp, dEnd
	}

	dr := drawClip{X: 10.2, Y: 7.3, Width: 97.6, Height: 43.4}
	colors := [4]Color{Red, Red, Red, Red}
	for _, scale := range []float32{1.25, 1.3, 1.5, 1.75, 2.6} {
		for _, thick := range []float32{1, 1.5, 2, 3} {
			_, strips, n := buildPartialBorderStrips(
				BorderTop|BorderBottom|BorderLeft, dr, thick, scale, colors, 0,
			)
			if n != 3 {
				t.Fatalf("scale=%v thick=%v: got %d strips, want 3", scale, thick, n)
			}
			topY0, topY1 := snapSpan(strips[0].y, strips[0].h, scale)
			botY0, botY1 := snapSpan(strips[1].y, strips[1].h, scale)
			midY0, midY1 := snapSpan(strips[2].y, strips[2].h, scale)
			if topY1-topY0 != botY1-botY0 {
				t.Fatalf("scale=%v thick=%v: top thickness %d != bottom thickness %d",
					scale, thick, topY1-topY0, botY1-botY0)
			}
			if midY0 != topY1 {
				t.Fatalf("scale=%v thick=%v: seam/overlap between top (%d) and left (%d)",
					scale, thick, topY1, midY0)
			}
			if midY1 != botY0 {
				t.Fatalf("scale=%v thick=%v: seam/overlap between left (%d) and bottom (%d)",
					scale, thick, midY1, botY0)
			}
		}
	}
}

func TestBorderSidesCircleIgnoredAndNonFiniteGuards(t *testing.T) {
	w := NewTestWindow(t, WindowCfg{Width: 200, Height: 200})
	w.TestRender(func(_ *Window) View {
		return Circle(ContainerCfg{
			ID:           "circ",
			Width:        60,
			Height:       60,
			Sizing:       FixedFixed,
			Color:        Blue,
			SizeBorder:   BorderPx(4),
			ColorBorder:  Red,
			BorderSides:  BorderLeft,
			ClipContents: true,
		})
	})
	s := borderTestShape(&w.layout, "circ")
	if s == nil {
		t.Fatal("circle shape not found")
	}
	if s.borderSides != 0 {
		t.Fatalf("Circle borderSides = %v, want 0", s.borderSides)
	}
	bL, bR, bT, bB := s.physicalBorderInsets()
	if bL != 4 || bR != 4 || bT != 4 || bB != 4 {
		t.Fatalf("Circle physicalBorderInsets = (%v,%v,%v,%v), want (4,4,4,4)", bL, bR, bT, bB)
	}

	nan := float32(math.NaN())
	inf := float32(math.Inf(1))
	colors := [4]Color{Red, Red, Red, Red}
	for _, tc := range []struct {
		name  string
		dr    drawClip
		thick float32
	}{
		{"nan_width", drawClip{X: 0, Y: 0, Width: nan, Height: 20}, 2},
		{"nan_x", drawClip{X: nan, Y: 0, Width: 20, Height: 20}, 2},
		{"inf_thick", drawClip{X: 0, Y: 0, Width: 20, Height: 20}, inf},
		{"nan_thick", drawClip{X: 0, Y: 0, Width: 20, Height: 20}, nan},
	} {
		if _, _, n := buildPartialBorderStrips(BorderTop|BorderLeft, tc.dr, tc.thick, 1, colors, 0); n != 0 {
			t.Errorf("%s: got %d strips, want 0", tc.name, n)
		}
	}
}
