package gui

import (
	"errors"
	"math"
	"strings"
	"testing"

	"github.com/go-gui-org/go-glyph"
)

type canvasRichPlainMeasurer struct{}

func (canvasRichPlainMeasurer) TextWidth(string, TextStyle) float32 { return 0 }
func (canvasRichPlainMeasurer) TextHeight(string, TextStyle) float32 {
	return 16
}
func (canvasRichPlainMeasurer) FontHeight(TextStyle) float32 { return 16 }
func (canvasRichPlainMeasurer) FontAscent(TextStyle) float32 { return 12 }
func (canvasRichPlainMeasurer) LayoutText(string, TextStyle, float32) (glyph.Layout, error) {
	return glyph.Layout{}, nil
}

type canvasRichMeasurer struct {
	canvasRichPlainMeasurer
	err     error
	lastRT  glyph.RichText
	lastCfg glyph.TextConfig
}

func (m *canvasRichMeasurer) LayoutRichText(
	rt glyph.RichText, cfg glyph.TextConfig,
) (glyph.Layout, error) {
	m.lastRT = rt
	m.lastCfg = cfg
	if m.err != nil {
		return glyph.Layout{}, m.err
	}
	var sb strings.Builder
	for _, r := range rt.Runs {
		sb.WriteString(r.Text)
	}
	text := sb.String()
	return glyph.Layout{Text: text, Width: float32(len(text)) * 8, Height: 16}, nil
}

func TestWindowLayoutRichText(t *testing.T) {
	var nilWin *Window
	if ly, err := nilWin.LayoutRichText(glyph.RichText{}, glyph.TextConfig{}); !errors.Is(err, ErrRichTextUnsupported) || ly != nil {
		t.Fatalf("nil window LayoutRichText = (%v, %v), want (nil, ErrRichTextUnsupported)", ly, err)
	}

	w := NewTestWindow(t, WindowCfg{Width: 300, Height: 200})
	w.textMeasurer = nil
	if ly, err := w.LayoutRichText(glyph.RichText{}, glyph.TextConfig{}); !errors.Is(err, ErrRichTextUnsupported) || ly != nil {
		t.Fatalf("nil measurer LayoutRichText = (%v, %v), want (nil, ErrRichTextUnsupported)", ly, err)
	}

	// Measurer without LayoutRichText capability.
	w.textMeasurer = canvasRichPlainMeasurer{}
	if ly, err := w.LayoutRichText(glyph.RichText{}, glyph.TextConfig{}); !errors.Is(err, ErrRichTextUnsupported) || ly != nil {
		t.Fatalf("plain measurer LayoutRichText = (%v, %v), want (nil, ErrRichTextUnsupported)", ly, err)
	}

	// Measurer returning a shaping error propagates it verbatim.
	shapeErr := errors.New("shape failed: text exceeds limit")
	w.textMeasurer = &canvasRichMeasurer{err: shapeErr}
	if ly, err := w.LayoutRichText(glyph.RichText{}, glyph.TextConfig{}); !errors.Is(err, shapeErr) || ly != nil {
		t.Fatalf("error measurer LayoutRichText = (%v, %v), want (nil, %v)", ly, err, shapeErr)
	}

	// Rich-text-capable measurer forwards RichText and TextConfig.
	capM := &canvasRichMeasurer{}
	w.textMeasurer = capM
	rt := glyph.RichText{Runs: []glyph.StyleRun{{Text: "hello rich"}}}
	cfg := glyph.TextConfig{Block: glyph.BlockStyle{Width: 180, Wrap: glyph.WrapWord}}
	ly, err := w.LayoutRichText(rt, cfg)
	if err != nil || ly == nil {
		t.Fatalf("LayoutRichText = (%v, %v), want non-nil layout, nil err", ly, err)
	}
	if ly.Text != "hello rich" {
		t.Fatalf("layout.Text = %q, want %q", ly.Text, "hello rich")
	}
	if capM.lastCfg.Block.Width != 180 || capM.lastCfg.Block.Wrap != glyph.WrapWord {
		t.Fatalf("forwarded cfg = %+v, want width=180 wrap=WrapWord", capM.lastCfg.Block)
	}
}

func TestDrawContextRichTextGuardsAndTransform(t *testing.T) {
	dc := NewDrawContext(200, 100, nil)
	ly := &glyph.Layout{Text: "hi", Width: 20, Height: 14}

	dc.RichText(10, 20, nil)
	dc.RichText(float32(math.NaN()), 20, ly)
	dc.RichText(10, float32(math.Inf(1)), ly)
	if got := len(dc.RichTexts()); got != 0 {
		t.Fatalf("guarded RichTexts len = %d, want 0", got)
	}

	// Active transform applies to (x, y).
	dc.Save()
	dc.Translate(15, 25)
	dc.ScaleBy(2, 3)
	dc.RichText(5, 4, ly)
	dc.Restore()

	entries := dc.RichTexts()
	if len(entries) != 1 {
		t.Fatalf("RichTexts len = %d, want 1", len(entries))
	}
	if entries[0].X != 25 || entries[0].Y != 37 || entries[0].Layout != ly {
		t.Fatalf("entry = (%v, %v, %p), want (25, 37, %p)",
			entries[0].X, entries[0].Y, entries[0].Layout, ly)
	}

	// Overflow to Inf after transform is dropped.
	dc.Save()
	dc.ScaleBy(1e38, 1)
	dc.RichText(10, 0, ly)
	dc.Restore()
	if got := len(dc.RichTexts()); got != 1 {
		t.Fatalf("post-overflow RichTexts len = %d, want 1", got)
	}

	// Attached DrawRecorder suppresses rich text batching.
	dc.SetRecorder(nopRecorder{})
	dc.RichText(1, 2, ly)
	if got := len(dc.RichTexts()); got != 1 {
		t.Fatalf("recorder RichTexts len = %d, want 1", got)
	}
}

func TestDrawContextRichTextPainterOrder(t *testing.T) {
	w := NewTestWindow(t, WindowCfg{Width: 300, Height: 200})
	ly1 := &glyph.Layout{Text: "first", Width: 40, Height: 16}
	ly2 := &glyph.Layout{Text: "second", Width: 48, Height: 16}
	radial := &CanvasGradient{
		Radial: true,
		Stops: []GradientStop{
			{Color: RGBA(255, 0, 0, 255), Pos: 0},
			{Color: RGBA(0, 0, 255, 255), Pos: 1},
		},
	}

	// Flat geometry -> RichText -> flat geometry with the SAME fill color.
	// Using identical colors ensures the test catches any missing breakBatchRun():
	// without it both rects would coalesce into one RenderSvg batch.
	sameColor := RGBA(30, 80, 30, 120)
	w.TestRender(func(*Window) View {
		return DrawCanvas(DrawCanvasCfg{
			ID:     "rt-geom",
			Sizing: FixedFixed,
			Width:  200,
			Height: 100,
			OnDraw: func(dc *DrawContext) {
				dc.FilledRect(0, 0, 100, 20, sameColor)
				dc.RichText(4, 2, ly1)
				dc.FilledRect(12, 2, 2, 16, sameColor)
			},
		})
	})

	var kinds []RenderKind
	for _, cmd := range w.renderers {
		if cmd.Kind == RenderSvg || cmd.Kind == RenderRTF {
			kinds = append(kinds, cmd.Kind)
		}
	}
	if len(kinds) != 3 || kinds[0] != RenderSvg || kinds[1] != RenderRTF || kinds[2] != RenderSvg {
		t.Fatalf("geometry painter order = %v, want [RenderSvg RenderRTF RenderSvg]", kinds)
	}

	// Interleaved lowered radial gradients and RichText with no triangle batches between them.
	w.TestRender(func(*Window) View {
		return DrawCanvas(DrawCanvasCfg{
			ID:     "rt-grad",
			Sizing: FixedFixed,
			Width:  200,
			Height: 100,
			OnDraw: func(dc *DrawContext) {
				dc.RichText(2, 2, ly1)
				dc.FilledCircleGradient(40, 40, 20, radial)
				dc.RichText(8, 24, ly2)
			},
		})
	})

	var overlayKinds []RenderKind
	for _, cmd := range w.renderers {
		if cmd.Kind == RenderGradient || cmd.Kind == RenderRTF {
			overlayKinds = append(overlayKinds, cmd.Kind)
		}
	}
	if len(overlayKinds) != 3 ||
		overlayKinds[0] != RenderRTF ||
		overlayKinds[1] != RenderGradient ||
		overlayKinds[2] != RenderRTF {
		t.Fatalf("overlay painter order = %v, want [RenderRTF RenderGradient RenderRTF]", overlayKinds)
	}
}

func TestDrawContextRichTextCacheAndResetClearsPointers(t *testing.T) {
	w := makeWindowWithScratch()
	clip := makeClip(0, 0, 300, 200)
	ly := &glyph.Layout{Text: "cached", Width: 50, Height: 16}
	draws := 0
	emitTwo := true

	shape := &Shape{
		shapeType: shapeDrawCanvas,
		ID:        "rt-cache",
		Width:     200,
		Height:    100,
		Version:   1,
		Opacity:   1,
		Color:     RGB(100, 100, 100),
		events: &eventHandlers{
			OnDraw: func(dc *DrawContext) {
				draws++
				dc.RichText(4, 4, ly)
				if emitTwo {
					dc.RichText(4, 24, ly)
				}
			},
		},
	}

	render := func() {
		w.renderers = w.renderers[:0]
		w.renderPass++
		renderDrawCanvas(shape, clip, w)
	}

	render()
	render() // cache hit
	if draws != 1 {
		t.Fatalf("draws after cache hit = %d, want 1", draws)
	}
	rtfCount := 0
	for _, cmd := range w.renderers {
		if cmd.Kind == RenderRTF {
			rtfCount++
		}
	}
	if rtfCount != 2 {
		t.Fatalf("cached RenderRTF count = %d, want 2", rtfCount)
	}

	// Trigger redraw with fewer entries and verify cleared trailing backing slot.
	shape.Version = 2
	emitTwo = false
	render()
	if draws != 2 {
		t.Fatalf("draws after version bump = %d, want 2", draws)
	}

	sm := StateMapRead[string, drawCanvasCache](w, nsDrawCanvas)
	if sm == nil {
		t.Fatal("missing drawCanvas cache map")
	}
	cached, found := sm.Get("rt-cache")
	if !found {
		t.Fatal("drawCanvas cache entry not found")
	}
	if len(cached.RichTexts) != 1 {
		t.Fatalf("cached.RichTexts len = %d, want 1", len(cached.RichTexts))
	}
	full := cached.RichTexts[:cap(cached.RichTexts)]
	if len(full) >= 2 && full[1].Layout != nil {
		t.Fatal("stale trailing RichText layout pointer was not cleared by resetFor")
	}
}

func TestDrawContextRichTextOpacityAndDisabled(t *testing.T) {
	w := makeWindowWithScratch()
	clip := makeClip(0, 0, 300, 200)
	origColor := glyph.Color{R: 200, G: 100, B: 50, A: 200}
	origBg := glyph.Color{R: 10, G: 20, B: 30, A: 200}
	origStroke := glyph.Color{R: 40, G: 50, B: 60, A: 200}
	emojiColor := glyph.Color{R: 255, G: 255, B: 255, A: 255}
	ly := &glyph.Layout{
		Text:   "ab",
		Width:  20,
		Height: 16,
		Items: []glyph.Item{
			{
				Color:       origColor,
				BgColor:     origBg,
				StrokeColor: origStroke,
				HasBgColor:  true,
				HasStroke:   true,
			},
			{
				Color:            emojiColor,
				UseOriginalColor: true,
			},
		},
	}
	shape := &Shape{
		shapeType: shapeDrawCanvas,
		ID:        "rt-dim",
		Width:     200,
		Height:    100,
		Version:   1,
		Opacity:   0,
		events: &eventHandlers{
			OnDraw: func(dc *DrawContext) {
				dc.RichText(4, 4, ly)
			},
		},
	}

	// Opacity 0 must emit no RenderRTF command.
	w.renderers = w.renderers[:0]
	w.renderPass++
	renderDrawCanvas(shape, clip, w)
	for _, cmd := range w.renderers {
		if cmd.Kind == RenderRTF {
			t.Fatal("Opacity=0 emitted a RenderRTF command")
		}
	}

	// Opacity 0.5 dims fg/bg/stroke without mutating the caller-owned layout.
	shape.Opacity = 0.5
	w.renderers = w.renderers[:0]
	w.renderPass++
	renderDrawCanvas(shape, clip, w)
	var emitted *glyph.Layout
	for _, cmd := range w.renderers {
		if cmd.Kind == RenderRTF {
			emitted = cmd.LayoutPtr
		}
	}
	if emitted == nil {
		t.Fatal("Opacity=0.5 emitted no RenderRTF command")
	}
	if emitted == ly {
		t.Fatal("Opacity=0.5 reused caller layout pointer instead of dimming a copy")
	}
	wantFG := dimGlyphColor(origColor, 0.5, false)
	wantBG := dimGlyphColor(origBg, 0.5, false)
	wantStroke := dimGlyphColor(origStroke, 0.5, false)
	if emitted.Items[0].Color != wantFG || emitted.Items[0].BgColor != wantBG ||
		emitted.Items[0].StrokeColor != wantStroke {
		t.Fatalf("dimmed item colors = (%+v, %+v, %+v), want (%+v, %+v, %+v)",
			emitted.Items[0].Color, emitted.Items[0].BgColor, emitted.Items[0].StrokeColor,
			wantFG, wantBG, wantStroke)
	}
	if emitted.Items[1].Color != emojiColor {
		t.Fatalf("emoji item color mutated to %+v, want %+v", emitted.Items[1].Color, emojiColor)
	}
	if ly.Items[0].Color != origColor || ly.Items[0].BgColor != origBg || ly.Items[0].StrokeColor != origStroke {
		t.Fatal("caller-owned layout was mutated in place")
	}

	// Disabled dims alpha even at full opacity.
	shape.Opacity = 1.0
	shape.Disabled = true
	w.renderers = w.renderers[:0]
	w.renderPass++
	renderDrawCanvas(shape, clip, w)
	emitted = nil
	for _, cmd := range w.renderers {
		if cmd.Kind == RenderRTF {
			emitted = cmd.LayoutPtr
		}
	}
	if emitted == nil {
		t.Fatal("Disabled=true emitted no RenderRTF command")
	}
	wantDisabled := dimGlyphColor(origColor, 1.0, true)
	if emitted.Items[0].Color != wantDisabled {
		t.Fatalf("disabled item color = %+v, want %+v", emitted.Items[0].Color, wantDisabled)
	}
}
