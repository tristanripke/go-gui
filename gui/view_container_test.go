package gui

import (
	"reflect"
	"testing"
)

func TestContainerIDScrollAutoAppendsScrollbars(t *testing.T) {
	v := Column(ContainerCfg{
		Scrollable: true,
		ID:         "test-scroll-1",
		Content:    []View{Rectangle(RectangleCfg{})},
	})
	cv := v.(*containerView)
	// 1 user child + 2 scrollbars = 3
	if len(cv.content) != 3 {
		t.Errorf("expected 3 children, got %d", len(cv.content))
	}
}

func TestContainerScrollbarCfgXHiddenSuppresses(t *testing.T) {
	v := Column(ContainerCfg{
		Scrollable:    true,
		ID:            "test-scroll-2",
		ScrollbarCfgX: &ScrollbarCfg{Overflow: ScrollbarHidden},
		Content:       []View{Rectangle(RectangleCfg{})},
	})
	cv := v.(*containerView)
	// 1 user child + 0 horizontal + 1 vertical = 2
	if len(cv.content) != 2 {
		t.Errorf("expected 2 children, got %d", len(cv.content))
	}
}

func TestContainerScrollbarCfgYOverrides(t *testing.T) {
	customThumb := RGB(255, 0, 0)
	v := Column(ContainerCfg{
		Scrollable:    true,
		ID:            "test-scroll-3",
		ScrollbarCfgY: &ScrollbarCfg{ColorThumb: customThumb},
		Content:       []View{Rectangle(RectangleCfg{})},
	})
	cv := v.(*containerView)
	// 1 user child + 1 horizontal (default) + 1 vertical (custom) = 3
	if len(cv.content) != 3 {
		t.Errorf("expected 3 children, got %d", len(cv.content))
	}
}

func TestContainerNoIDScrollNoScrollbars(t *testing.T) {
	v := Column(ContainerCfg{
		Content: []View{Rectangle(RectangleCfg{})},
	})
	layout := v.GenerateLayout(&Window{})
	if len(layout.Children) != 1 {
		t.Errorf("expected 1 child, got %d", len(layout.Children))
	}
}

func TestContainerAnimSnapReachesShape(t *testing.T) {
	// The mask is only useful if app code can set it; ContainerCfg is
	// the write-through seam (the same one Hero uses).
	v := Column(ContainerCfg{ID: "snap", AnimSnap: AnimSnapSize})
	got := v.GenerateLayout(&Window{}).Shape.AnimSnap
	if got != AnimSnapSize {
		t.Errorf("AnimSnap = %d, want %d", got, AnimSnapSize)
	}
}

func TestContainerGenerateLayoutShapeIsolation(t *testing.T) {
	v := Row(ContainerCfg{
		Content: []View{Text(TextCfg{Text: "a"})},
	})
	w := &Window{}

	l1 := generateViewLayout(v, w)
	l1.Shape.X = 100
	l1.Shape.Y = 200
	l1.Shape.Width = 300

	l2 := generateViewLayout(v, w)
	if l2.Shape.X != 0 {
		t.Errorf("X leaked across frames: got %g, want 0", l2.Shape.X)
	}
	if l2.Shape.Y != 0 {
		t.Errorf("Y leaked across frames: got %g, want 0", l2.Shape.Y)
	}
	if l2.Shape.Width != 0 {
		t.Errorf("Width leaked across frames: got %g, want 0", l2.Shape.Width)
	}
}

// OnMouseDown fires on the press and is consume-class: TestClick's
// release must not re-fire it, and a consuming handler stops the press
// from reaching any ancestor handler.
func TestContainerOnMouseDownFiresOnPress(t *testing.T) {
	pressed := 0
	released := 0
	w := NewTestWindow(t, WindowCfg{})
	w.TestRender(func(w *Window) View {
		return Column(ContainerCfg{
			ID:     "pad",
			Sizing: FillFill,
			OnMouseDown: func(ctx EventCtx) {
				pressed++
				ctx.Consume()
			},
			OnMouseUp: func(ctx EventCtx) { released++ },
		})
	})
	if err := w.TestClick("pad"); err != nil {
		t.Fatalf("TestClick(pad) = %v, want nil", err)
	}
	if pressed != 1 {
		t.Errorf("OnMouseDown fired %d times after one click, want 1", pressed)
	}
	if released != 1 {
		t.Errorf("OnMouseUp fired %d times after one click, want 1", released)
	}
}

// A titled container is a group box: an unset ColorBorder resolves the
// group-box ink (visual-refresh §4.1), and an unset SizeBorder honors
// the themed container style — a theme that states a border keeps it.
func TestGroupBoxResolvesInkAndThemedBorder(t *testing.T) {
	restoreTheme(t)
	SetTheme(ThemeDark.withContainerStyle(containerStyle{SizeBorder: 7}))

	w := &Window{}
	layout := generateViewLayout(Column(ContainerCfg{Title: "Group"}), w)
	if layout.Shape.ColorBorder != groupBoxInk() {
		t.Errorf("border = %v, want group-box ink %v",
			layout.Shape.ColorBorder, groupBoxInk())
	}
	if layout.Shape.SizeBorder != 7 {
		t.Errorf("size_border = %v, want 7 (themed container style)",
			layout.Shape.SizeBorder)
	}
}

// The light presets default the container border to 0, which would
// leave a group box edge-less; the titled container forces the
// hairline in that case alone.
func TestGroupBoxForcesHairlineWhenThemeHasNoBorder(t *testing.T) {
	restoreTheme(t)
	SetTheme(ThemeLight)

	w := &Window{}
	layout := generateViewLayout(Column(ContainerCfg{Title: "Group"}), w)
	if layout.Shape.SizeBorder != sizeBorderDef {
		t.Errorf("size_border = %v, want hairline %v",
			layout.Shape.SizeBorder, sizeBorderDef)
	}
}

// Caller-explicit border values win over both the ink and the forced
// hairline, including NoBorder, which must be distinguishable from
// "unset" (gui/opt.go).
func TestGroupBoxExplicitBorderWins(t *testing.T) {
	restoreTheme(t)
	SetTheme(ThemeLight)

	w := &Window{}
	layout := generateViewLayout(Column(ContainerCfg{
		Title:       "Group",
		ColorBorder: Hex(0xff00ff),
		SizeBorder:  NoBorder,
	}), w)
	if layout.Shape.ColorBorder != Hex(0xff00ff) {
		t.Errorf("border = %v, want explicit %v",
			layout.Shape.ColorBorder, Hex(0xff00ff))
	}
	if layout.Shape.SizeBorder != 0 {
		t.Errorf("size_border = %v, want 0 (explicit NoBorder)",
			layout.Shape.SizeBorder)
	}
}

// groupBoxInk falls back to defaultTextStyle when a custom theme
// leaves its body text color unset, so such a theme still gets a
// group-box edge instead of transparent ink.
func TestGroupBoxInkFallsBackWhenTextColorUnset(t *testing.T) {
	restoreTheme(t)
	cfg := themeDarkCfg
	cfg.Name = "no-text-color"
	cfg.TextStyleDef.Color = Color{}
	SetTheme(ThemeMaker(cfg))

	got := groupBoxInk()
	want := defaultTextStyle.Color.WithOpacity(groupBoxInkAlpha)
	if got != want {
		t.Errorf("ink = %v, want fallback %v", got, want)
	}
}

// TestSimpleContainerParity guards every field of ContainerCfg via reflection
// so adding a new ContainerCfg field (such as BorderSides or CornerRadii) can
// never be silently dropped by simpleContainerView.
func TestSimpleContainerParity(t *testing.T) {
	// Fields copied verbatim by simpleContainerView.
	copied := map[string]bool{
		"ID": true, "Content": true, "Padding": true, "Spacing": true,
		"SizeBorder": true, "Radius": true, "Width": true, "Height": true,
		"MinWidth": true, "MaxWidth": true, "MinHeight": true, "MaxHeight": true,
		"X": true, "Y": true, "Color": true, "ColorBorder": true,
		"Sizing": true, "HAlign": true, "VAlign": true, "TextDir": true,
		"Wrap": true, "Clip": true, "ClipContents": true, "FocusSkip": true,
		"Disabled": true, "OverDraw": true, "AnimSnap": true, "SnapAsRule": true,
		"axis": true, "shapeType": true,
	}
	// Handled before isSimpleContainer runs in container().
	preSimple := map[string]bool{
		"Invisible": true,
	}
	// Fields that MUST disqualify isSimpleContainer so full containerView runs.
	disqualifiers := map[string]func(*ContainerCfg){
		"ColorFilter":          func(c *ContainerCfg) { c.ColorFilter = &ColorFilter{} },
		"Shadow":               func(c *ContainerCfg) { c.Shadow = &BoxShadow{BlurRadius: 4} },
		"Gradient":             func(c *ContainerCfg) { c.Gradient = &GradientDef{} },
		"BorderGradient":       func(c *ContainerCfg) { c.BorderGradient = &GradientDef{} },
		"Shader":               func(c *ContainerCfg) { c.Shader = &Shader{} },
		"a11Y":                 func(c *ContainerCfg) { c.a11Y = &accessInfo{} },
		"OnClick":              func(c *ContainerCfg) { c.OnClick = func(EventCtx) {} },
		"OnAnyClick":           func(c *ContainerCfg) { c.OnAnyClick = func(EventCtx) {} },
		"OnChar":               func(c *ContainerCfg) { c.OnChar = func(EventCtx) {} },
		"OnKeyDown":            func(c *ContainerCfg) { c.OnKeyDown = func(EventCtx) {} },
		"OnKeyUp":              func(c *ContainerCfg) { c.OnKeyUp = func(EventCtx) {} },
		"OnMouseMove":          func(c *ContainerCfg) { c.OnMouseMove = func(EventCtx) {} },
		"OnMouseDown":          func(c *ContainerCfg) { c.OnMouseDown = func(EventCtx) {} },
		"OnMouseUp":            func(c *ContainerCfg) { c.OnMouseUp = func(EventCtx) {} },
		"clickButton":          func(c *ContainerCfg) { c.clickButton = 1 },
		"amendOnRender":        func(c *ContainerCfg) { c.amendOnRender = true },
		"hoverStatic":          func(c *ContainerCfg) { c.hoverStatic = true },
		"floatMinAnchorWidth":  func(c *ContainerCfg) { c.floatMinAnchorWidth = true },
		"floatWindowFixed":     func(c *ContainerCfg) { c.floatWindowFixed = true },
		"overflowToAlign":      func(c *ContainerCfg) { c.overflowToAlign = true },
		"pointerAmend":         func(c *ContainerCfg) { c.pointerAmend = true },
		"inkScrollX":           func(c *ContainerCfg) { c.inkScrollX = true },
		"scrollWindow":         func(c *ContainerCfg) { c.scrollWindow = true },
		"inert":                func(c *ContainerCfg) { c.inert = true },
		"rowClick":             func(c *ContainerCfg) { c.rowClick = &rowClick{} },
		"colorDisabled":        func(c *ContainerCfg) { c.colorDisabled = Red },
		"ClickOnSpace":         func(c *ContainerCfg) { c.ClickOnSpace = true },
		"ClickOnEnter":         func(c *ContainerCfg) { c.ClickOnEnter = true },
		"AcceptsTextInput":     func(c *ContainerCfg) { c.AcceptsTextInput = true },
		"Sound":                func(c *ContainerCfg) { c.Sound = SoundClick },
		"OnScroll":             func(c *ContainerCfg) { c.OnScroll = func(EventCtx) {} },
		"OnMouseScroll":        func(c *ContainerCfg) { c.OnMouseScroll = func(EventCtx) {} },
		"AmendLayout":          func(c *ContainerCfg) { c.AmendLayout = func(EventCtx) {} },
		"OnHover":              func(c *ContainerCfg) { c.OnHover = func(EventCtx) {} },
		"Hover":                func(c *ContainerCfg) { c.Hover = HoverStyle{Color: Red} },
		"OnGesture":            func(c *ContainerCfg) { c.OnGesture = func(EventCtx) {} },
		"OnFileDrop":           func(c *ContainerCfg) { c.OnFileDrop = func(EventCtx) {} },
		"OnIMECommit":          func(c *ContainerCfg) { c.OnIMECommit = func(string, EventCtx) {} },
		"ScrollbarCfgX":        func(c *ContainerCfg) { c.ScrollbarCfgX = &ScrollbarCfg{} },
		"ScrollbarCfgY":        func(c *ContainerCfg) { c.ScrollbarCfgY = &ScrollbarCfg{} },
		"Title":                func(c *ContainerCfg) { c.Title = "Box" },
		"ScrollLinkX":          func(c *ContainerCfg) { c.ScrollLinkX = "s" },
		"ScrollExtentX":        func(c *ContainerCfg) { c.ScrollExtentX = 100 },
		"ScrollExtentMin":      func(c *ContainerCfg) { c.ScrollExtentMin = 50 },
		"FitWidth":             func(c *ContainerCfg) { c.FitWidth = 80 },
		"fitOverMin":           func(c *ContainerCfg) { c.fitOverMin = true },
		"A11YLabel":            func(c *ContainerCfg) { c.A11YLabel = "lbl" },
		"A11YDescription":      func(c *ContainerCfg) { c.A11YDescription = "desc" },
		"FloatZIndex":          func(c *ContainerCfg) { c.FloatZIndex = 1 },
		"Opacity":              func(c *ContainerCfg) { c.Opacity = Some[float32](0.5) },
		"Transform":            func(c *ContainerCfg) { c.Transform = Translate(1, 2) },
		"TransformFn":          func(c *ContainerCfg) { c.TransformFn = func() Transform { return Transform{} } },
		"BlurRadius":           func(c *ContainerCfg) { c.BlurRadius = 4 },
		"Focusable":            func(c *ContainerCfg) { c.Focusable = true },
		"Scrollable":           func(c *ContainerCfg) { c.Scrollable = true },
		"DragScroll":           func(c *ContainerCfg) { c.DragScroll = true },
		"FloatOffsetX":         func(c *ContainerCfg) { c.FloatOffsetX = 4 },
		"FloatOffsetY":         func(c *ContainerCfg) { c.FloatOffsetY = 4 },
		"A11YState":            func(c *ContainerCfg) { c.A11YState = AccessStateChecked },
		"TitleBG":              func(c *ContainerCfg) { c.TitleBG = Red },
		"TitleCorner":          func(c *ContainerCfg) { c.TitleCorner = TitleCorner(1) },
		"Overflow":             func(c *ContainerCfg) { c.Overflow = true },
		"tab":                  func(c *ContainerCfg) { c.tab = &tabOverflowState{} },
		"ScrollMode":           func(c *ContainerCfg) { c.ScrollMode = ScrollHorizontalOnly },
		"Hero":                 func(c *ContainerCfg) { c.Hero = true },
		"Float":                func(c *ContainerCfg) { c.Float = true },
		"FloatAutoFlip":        func(c *ContainerCfg) { c.FloatAutoFlip = true },
		"FloatAnchor":          func(c *ContainerCfg) { c.FloatAnchor = FloatTopRight },
		"FloatTieOff":          func(c *ContainerCfg) { c.FloatTieOff = FloatBottomLeft },
		"A11YRole":             func(c *ContainerCfg) { c.A11YRole = AccessRoleButton },
		"A11YValue":            func(c *ContainerCfg) { c.A11YValue = AccessValue{Now: 1, Min: 0, Max: 10} },
		"scrollbarOrientation": func(c *ContainerCfg) { c.scrollbarOrientation = 1 },
		"touchDragAxis":        func(c *ContainerCfg) { c.touchDragAxis = 1 },
	}

	var walkFields func(rt reflect.Type)
	walkFields = func(rt reflect.Type) {
		for f := range rt.Fields() {
			if f.Anonymous && f.Type.Kind() == reflect.Struct {
				walkFields(f.Type)
				continue
			}
			if copied[f.Name] || preSimple[f.Name] {
				continue
			}
			setFn, ok := disqualifiers[f.Name]
			if !ok {
				t.Errorf("ContainerCfg.%s is not accounted for in simpleContainerView or isSimpleContainer", f.Name)
				continue
			}
			var cfg ContainerCfg
			setFn(&cfg)
			if isSimpleContainer(&cfg) {
				t.Errorf("isSimpleContainer returned true when ContainerCfg.%s was set", f.Name)
			}
		}
	}
	walkFields(reflect.TypeFor[ContainerCfg]())

	// Verify copied fields produce identical Shapes in simpleContainerView vs containerView.
	cfg := ContainerCfg{
		ID:           "parity",
		Padding:      PadAll(6),
		Spacing:      SpacingPx(4),
		SizeBorder:   BorderPx(2),
		Radius:       RadiusPx(8),
		Width:        120,
		Height:       80,
		MinWidth:     40,
		MaxWidth:     300,
		MinHeight:    20,
		MaxHeight:    200,
		X:            5,
		Y:            7,
		Color:        RGB(10, 20, 30),
		ColorBorder:  RGB(40, 50, 60),
		Sizing:       FixedFill,
		HAlign:       HAlignCenter,
		VAlign:       VAlignMiddle,
		TextDir:      TextDirRTL,
		Wrap:         true,
		Clip:         true,
		ClipContents: true,
		FocusSkip:    true,
		Disabled:     true,
		OverDraw:     true,
		AnimSnap:     AnimSnapSize,
		SnapAsRule:   SnapRuleBoth,
		axis:         axisLeftToRight,
		shapeType:    shapeCircle,
	}
	v := container(cfg)
	if _, ok := v.(*simpleContainerView); !ok {
		t.Fatalf("expected *simpleContainerView, got %T", v)
	}
	w1 := &Window{BackingScale: 1}
	w2 := &Window{BackingScale: 1}
	gotShape := *v.GenerateLayout(w1).Shape
	wantShape := buildContainerShape(&cfg, w2)
	if !reflect.DeepEqual(gotShape, wantShape) {
		t.Errorf("simpleContainerView shape mismatch:\n got: %+v\nwant: %+v", gotShape, wantShape)
	}
}

func TestRenderShapeDimmedFocusRing(t *testing.T) {
	w := &Window{}
	shape := &Shape{
		shapeType: shapeRectangle,
		Width:     100,
		Height:    40,
		Color:     ColorTransparent,
		Opacity:   0.5,
		fx: &shapeEffects{
			focusRing: &BoxShadow{Color: Blue, BlurRadius: 4},
		},
	}
	renderShape(shape, ColorTransparent, drawClip{Width: 200, Height: 200}, w)
	if len(w.renderers) == 0 {
		t.Fatal("expected dimmed rectangle with focusRing to emit render commands")
	}
}
