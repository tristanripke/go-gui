package gui

import (
	"strings"
	"testing"
)

func TestWindowInputSelection(t *testing.T) {
	var nilWin *Window
	if _, _, ok := nilWin.InputSelection("box"); ok {
		t.Fatal("nil window reported selection ok")
	}
	nilWin.SetInputSelection("box", 1, 3)

	w := NewTestWindow(t, WindowCfg{Width: 400, Height: 200})
	if _, _, ok := w.InputSelection(""); ok {
		t.Fatal("empty id reported selection ok")
	}
	if _, _, ok := w.InputSelection("missing"); ok {
		t.Fatal("missing id reported selection ok")
	}

	w.TestRender(func(*Window) View {
		return Column(ContainerCfg{
			ID: "form",
			Content: []View{
				Input(InputCfg{ID: "box", Text: "hello world", Width: 200, Height: 32, Sizing: FixedFixed}),
			},
		})
	})

	// Exact effective ID required (matching SetFocus/FindByID): bare leaf misses
	// rather than silently creating key drift between pre-mount and post-mount.
	if _, _, ok := w.InputSelection("box"); ok {
		t.Fatal("bare leaf matched scoped input form:box")
	}
	if _, _, _, _, ok := w.ElementBounds("box"); ok {
		t.Fatal("ElementBounds matched bare leaf for scoped input form:box")
	}
	if _, _, _, _, ok := w.InputSelectionRect("box"); ok {
		t.Fatal("InputSelectionRect matched bare leaf for scoped input form:box")
	}

	// Untouched focused input reports (0, 0, true) and a valid caret rect even
	// before any user edit creates an nsInput entry.
	w.SetFocus("form:box")
	start, end, ok := w.InputSelection("form:box")
	if !ok || start != 0 || end != 0 {
		t.Fatalf("untouched InputSelection = (%d, %d, %v), want (0, 0, true)", start, end, ok)
	}
	if _, _, _, rh, ok := w.InputSelectionRect("form:box"); !ok || rh <= 0 {
		t.Fatalf("untouched InputSelectionRect ok=%v rh=%v, want ok=true rh>0", ok, rh)
	}

	// SetInputSelection clears active IME preedit and resets blink cursor visible
	// when the target input holds focus.
	w.ime.composing = true
	w.ime.compText = "kanji"
	w.viewState.inputCursorOn.Store(false)
	w.SetInputSelection("form:box", 2, 7)
	if w.ime.composing || w.ime.compText != "" {
		t.Fatalf("SetInputSelection did not clear active IME composition: %+v", w.ime)
	}
	if !w.inputCursorOn() {
		t.Fatal("SetInputSelection did not reset blink cursor visible on focused input")
	}
	start, end, ok = w.InputSelection("form:box")
	if !ok || start != 2 || end != 7 {
		t.Fatalf("InputSelection = (%d, %d, %v), want (2, 7, true)", start, end, ok)
	}

	// Reversed selection normalizes to [start, end).
	w.SetInputSelection("form:box", 8, 3)
	start, end, ok = w.InputSelection("form:box")
	if !ok || start != 3 || end != 8 {
		t.Fatalf("SetInputSelection reversed = (%d, %d, %v), want (3, 8, true)", start, end, ok)
	}

	// Negative offsets clamp to 0.
	w.SetInputSelection("form:box", -5, -1)
	start, end, ok = w.InputSelection("form:box")
	if !ok || start != 0 || end != 0 {
		t.Fatalf("SetInputSelection negative = (%d, %d, %v), want (0, 0, true)", start, end, ok)
	}
}

func TestWindowElementBoundsAndSelectionRect(t *testing.T) {
	var nilWin *Window
	if _, _, _, _, ok := nilWin.ElementBounds("editor-in"); ok {
		t.Fatal("nil window reported ElementBounds ok")
	}
	if _, _, _, _, ok := nilWin.InputSelectionRect("editor-in"); ok {
		t.Fatal("nil window reported InputSelectionRect ok")
	}

	w := NewTestWindow(t, WindowCfg{Width: 400, Height: 200})
	w.textMeasurer = &caretStubMeasurer{charWidth: 8, fontHeight: 16}
	w.TestRender(func(*Window) View {
		return Column(ContainerCfg{
			ID:      "root-col",
			Sizing:  FillFill,
			Padding: NewPadding(40, 0, 0, 20),
			Content: []View{
				Input(InputCfg{
					ID:     "editor-in",
					Text:   "hello world again here",
					Mode:   InputMultiline,
					Sizing: FixedFixed,
					Width:  120,
					Height: 80,
				}),
			},
		})
	})

	if _, _, _, _, ok := w.ElementBounds("missing"); ok {
		t.Fatal("missing id reported ElementBounds ok")
	}
	const effID = "root-col:editor-in"
	rx, ry, rw, rh, ok := w.ElementBounds(effID)
	if !ok || rx < 20 || ry < 40 || rw != 120 || rh != 80 {
		t.Fatalf("ElementBounds = (%v, %v, %v, %v, %v)", rx, ry, rw, rh, ok)
	}

	// Single-line selection via glyph layout ("hello" on line 1).
	w.SetInputSelection(effID, 1, 5)
	sx, sy, sw, sh, ok := w.InputSelectionRect(effID)
	if !ok || sx <= rx || sy < ry || sw <= 0 || sh != 16 {
		t.Fatalf("InputSelectionRect single-line = (%v, %v, %v, %v, %v), box=(%v,%v,%v,%v)",
			sx, sy, sw, sh, ok, rx, ry, rw, rh)
	}

	// Multi-line selection spans wrapped lines.
	w.SetInputSelection(effID, 2, 21)
	mx, my, mw, mh, ok := w.InputSelectionRect(effID)
	if !ok || mx < rx || my < ry || mw <= 0 || mh <= sh {
		t.Fatalf("InputSelectionRect multi-line = (%v, %v, %v, %v, %v), singleH=%v",
			mx, my, mw, mh, ok, sh)
	}

	// Fallback path without a text measurer still computes a valid rect.
	w.textMeasurer = nil
	fx, fy, fw, fh, ok := w.InputSelectionRect(effID)
	if !ok || fx < rx || fy < ry || fw <= 0 || fh <= 0 {
		t.Fatalf("InputSelectionRect fallback = (%v, %v, %v, %v, %v)", fx, fy, fw, fh, ok)
	}
}

func TestWindowSelectionUTF8ClampingAndZeroAllocMiss(t *testing.T) {
	w := NewTestWindow(t, WindowCfg{Width: 400, Height: 200})
	w.textMeasurer = &caretStubMeasurer{charWidth: 8, fontHeight: 16}

	val := "a😀b" // byte offsets: 'a'=0, '😀'=1..5, 'b'=5..6
	render := func(*Window) View {
		return Row(ContainerCfg{
			Sizing: FillFill,
			Content: []View{
				Column(ContainerCfg{
					ID: "left",
					Content: []View{
						Input(InputCfg{ID: "editor", Text: val, Width: 150, Height: 30, Sizing: FixedFixed}),
					},
				}),
				Column(ContainerCfg{
					ID: "right",
					Content: []View{
						Input(InputCfg{ID: "editor", Text: "other", Width: 150, Height: 30, Sizing: FixedFixed}),
					},
				}),
			},
		})
	}
	w.TestRender(render)

	// Missing ID lookup must allocate 0 bytes.
	allocs := testing.AllocsPerRun(50, func() {
		_, _, _, _, _ = w.ElementBounds("does-not-exist")
		_, _, _ = w.InputSelection("does-not-exist")
		_, _, _, _, _ = w.InputSelectionRect("does-not-exist")
	})
	if allocs != 0 {
		t.Fatalf("missing ID lookup allocs = %v, want 0", allocs)
	}

	// Seed stale inputState fields and verify SetInputSelection clamps, snaps mid-rune offsets,
	// and resets cursorOffset/cursorTrailing/lastEditOp.
	StateMap[string, inputState](w, nsInput, capMany).Set("left:editor", inputState{
		CursorPos:      99,
		cursorOffset:   42,
		cursorTrailing: true,
		lastEditOp:     inputOpInsert,
	})
	w.SetInputSelection("left:editor", 2, 999) // byte 2 is mid-'😀' -> snaps to 1; 999 clamps to 6
	s, e, ok := w.InputSelection("left:editor")
	if !ok || s != 1 || e != len(val) {
		t.Fatalf("UTF-8 snapped & clamped selection = (%d, %d, %v), want (1, %d, true)", s, e, ok, len(val))
	}
	st, _ := StateMap[string, inputState](w, nsInput, capMany).Get("left:editor")
	if st.cursorOffset != -1 || st.cursorTrailing || st.lastEditOp != inputOpNone {
		t.Fatalf("stale inputState fields not reset: offset=%v trailing=%v op=%v",
			st.cursorOffset, st.cursorTrailing, st.lastEditOp)
	}

	// Shortening the text later must cause InputSelection to clamp rather than return OOB offsets.
	val = "a"
	w.TestRender(nil)
	s, e, ok = w.InputSelection("left:editor")
	if !ok || s != 1 || e != 1 {
		t.Fatalf("selection after text shortened = (%d, %d, %v), want (1, 1, true)", s, e, ok)
	}
}

func TestWindowSelectionExcludesRichTextAndPreservesPlaceholderCache(t *testing.T) {
	w := NewTestWindow(t, WindowCfg{Width: 400, Height: 200})
	w.textMeasurer = &caretStubMeasurer{charWidth: 8, fontHeight: 16}

	w.TestRender(func(*Window) View {
		return Column(ContainerCfg{
			Sizing: FillFill,
			Content: []View{
				RTF(RTFCfg{
					ID:        "rich-doc",
					Focusable: true,
					RichText:  RichText{Runs: []RichTextRun{{Text: "selectable rich text"}}},
				}),
				Input(InputCfg{
					ID:          "empty-ph",
					Text:        "",
					Placeholder: "Type something here...",
					Width:       200,
					Height:      32,
					Sizing:      FixedFixed,
				}),
			},
		})
	})

	// Selectable RichText is NOT an editable Input.
	w.SetInputSelection("rich-doc", 0, 5)
	if _, _, ok := w.InputSelection("rich-doc"); ok {
		t.Fatal("InputSelection matched a RichText shape")
	}
	if _, _, _, _, ok := w.InputSelectionRect("rich-doc"); ok {
		t.Fatal("InputSelectionRect matched a RichText shape")
	}

	// Placeholder input must NOT clobber its cached placeholder textBlock.
	ly, found := w.layout.findByID("empty-ph")
	if !found {
		t.Fatal("empty-ph layout not found")
	}
	textLy := findInputTextLayout(ly, "empty-ph")
	if textLy == nil || textLy.Shape.TC == nil || !textLy.Shape.TC.textIsPlaceholder {
		t.Fatal("expected placeholder text shape")
	}
	placeholderText := textLy.Shape.TC.Text
	beforeBlk := textLy.Shape.TC.block

	cx, cy, cw, ch, ok := w.InputSelectionRect("empty-ph")
	if !ok || cw != 0 || ch <= 0 {
		t.Fatalf("placeholder InputSelectionRect = (%v,%v %vx%v, %v), want zero-width caret", cx, cy, cw, ch, ok)
	}
	if textLy.Shape.TC.block != beforeBlk {
		t.Fatal("InputSelectionRect mutated textShape.TC.block on placeholder input")
	}
	if beforeBlk != nil && beforeBlk.text != placeholderText {
		t.Fatalf("placeholder block text clobbered to %q, want %q", beforeBlk.text, placeholderText)
	}
}

func TestWindowSelectionRectClipScrollJumpTransformAndTrailing(t *testing.T) {
	oldEager, oldChunk := textBlockEagerBytes, textChunkBytes
	textBlockEagerBytes = 128
	textChunkBytes = 64
	defer func() {
		textBlockEagerBytes = oldEager
		textChunkBytes = oldChunk
	}()

	var sb strings.Builder
	for range 40 {
		sb.WriteString("line of text here\n")
	}
	longText := sb.String()

	w := NewTestWindow(t, WindowCfg{Width: 400, Height: 300})
	w.textMeasurer = &caretStubMeasurer{charWidth: 8, fontHeight: 16}
	// Nested transforms: outer Translate(30, 20) + inner Translate(20, 10) = (50, 30) total.
	w.TestRender(func(*Window) View {
		return Column(ContainerCfg{
			ID:        "outer-xf",
			Transform: Translate(30, 20),
			Content: []View{
				Column(ContainerCfg{
					ID:        "inner-xf",
					Transform: Translate(20, 10),
					Content: []View{
						Input(InputCfg{
							ID:     "long-in",
							Text:   longText,
							Mode:   InputMultiline,
							Sizing: FixedFixed,
							Width:  160,
							Height: 64,
						}),
					},
				}),
			},
		})
	})

	const effID = "outer-xf:inner-xf:long-in"
	// ElementBounds maps through BOTH nested transforms (+50, +30).
	bx, by, bw, bh, ok := w.ElementBounds(effID)
	if !ok || bx < 50 || by < 30 || bw != 160 || bh != 64 {
		t.Fatalf("nested transformed ElementBounds = (%v,%v %vx%v, %v), want x>=50 y>=30 160x64",
			bx, by, bw, bh, ok)
	}

	ly, _ := w.layout.findByID(effID)
	textLy := findInputTextLayout(ly, effID)
	if textLy == nil || textLy.Shape.TC == nil || textLy.Shape.TC.block == nil {
		t.Fatal("missing textBlock for long-in")
	}
	blk := textLy.Shape.TC.block
	lastChunk := &blk.chunks[len(blk.chunks)-1]
	if lastChunk.layout != nil {
		t.Fatal("expected tail chunk to start unshaped")
	}

	// Range selection deep off-screen returns ok=false WITHOUT shaping unseen tail chunks.
	w.SetInputSelection(effID, len(longText)-20, len(longText)-5)
	if rx, ry, rw, rh, ok := w.InputSelectionRect(effID); ok {
		t.Fatalf("off-screen selection returned (%v,%v %vx%v), want ok=false", rx, ry, rw, rh)
	}
	if lastChunk.layout != nil {
		t.Fatal("InputSelectionRect shaped an unseen off-screen chunk (scroll-jump violation)")
	}

	// Collapsed caret deep off-screen also returns ok=false without shaping the tail chunk.
	w.SetInputSelection(effID, len(longText)-10, len(longText)-10)
	if rx, ry, rw, rh, ok := w.InputSelectionRect(effID); ok {
		t.Fatalf("off-screen caret returned (%v,%v %vx%v), want ok=false", rx, ry, rw, rh)
	}
	if lastChunk.layout != nil {
		t.Fatal("collapsed off-screen InputSelectionRect shaped an unseen chunk")
	}

	// Spanning selection clips to the 64px viewport and maps through BOTH nested transforms.
	w.SetInputSelection(effID, 0, len(longText)-1)
	sx, sy, sw, sh, ok := w.InputSelectionRect(effID)
	if !ok {
		t.Fatal("visible portion of spanning selection under nested transforms returned ok=false")
	}
	if sx < bx || sy < by || sx+sw > bx+bw+1 || sy+sh > by+bh+1 {
		t.Fatalf("clipped nested-transformed selection (%v,%v %vx%v) escaped window box (%v,%v %vx%v)",
			sx, sy, sw, sh, bx, by, bw, bh)
	}
	if lastChunk.layout != nil {
		t.Fatal("spanning selection shaped unseen off-screen tail chunk")
	}

	// Soft-wrap cursorTrailing distinguishes end-of-line-0 vs start-of-line-1.
	w2 := NewTestWindow(t, WindowCfg{Width: 300, Height: 200})
	w2.textMeasurer = &caretStubMeasurer{charWidth: 8, fontHeight: 16}
	w2.TestRender(func(*Window) View {
		return Input(InputCfg{
			ID:     "wrap-in",
			Text:   "hello world",
			Mode:   InputMultiline,
			Sizing: FixedFixed,
			Width:  72, // forces wrap between "hello " and "world"
			Height: 80,
		})
	})
	sm2 := StateMap[string, inputState](w2, nsInput, capMany)
	sm2.Set("wrap-in", inputState{CursorPos: 6, cursorTrailing: false})
	leadX, leadY, _, _, okLead := w2.InputSelectionRect("wrap-in")
	sm2.Set("wrap-in", inputState{CursorPos: 6, cursorTrailing: true})
	trailX, trailY, _, _, okTrail := w2.InputSelectionRect("wrap-in")
	if !okLead || !okTrail {
		t.Fatalf("wrap caret okLead=%v okTrail=%v, want both true", okLead, okTrail)
	}
	if trailY >= leadY || trailX <= leadX {
		t.Fatalf("cursorTrailing ignored at soft-wrap: lead=(%v,%v) trail=(%v,%v)",
			leadX, leadY, trailX, trailY)
	}
}

func TestWindowSelectionRectScrolledRTLAndInertAncestor(t *testing.T) {
	// 1a. Horizontally scrolled multiline input (scrollX < 0) with scrollOverflowX:
	// textShape.shapeClip collapses to empty when scrolled past its own box width,
	// yet InputSelectionRect must still report visible ink via the input's content clip.
	w := NewTestWindow(t, WindowCfg{Width: 400, Height: 300})
	w.textMeasurer = &caretStubMeasurer{charWidth: 8, fontHeight: 16}
	longToken := strings.Repeat("A", 80) // 640px wide unbroken token -> triggers scrollOverflowX
	w.TestRender(func(*Window) View {
		return Input(InputCfg{
			ID:         "scroll-h",
			Text:       longToken,
			Mode:       InputMultiline,
			Scrollable: true,
			Sizing:     FixedFixed,
			Width:      120,
			Height:     64,
		})
	})
	w.ScrollHorizontalTo("scroll-h", -200)
	w.TestRender(nil)
	if got := w.ScrollHorizontalOffset("scroll-h"); got >= 0 {
		t.Fatalf("ScrollHorizontalOffset = %v, want < 0", got)
	}
	hx, hy, hw, hh, ok := w.ElementBounds("scroll-h")
	if !ok {
		t.Fatal("ElementBounds failed for scroll-h")
	}
	// Columns 0..5 are scrolled off the left edge -> ok=false.
	w.SetInputSelection("scroll-h", 0, 5)
	if rx, ry, rw, rh, hit := w.InputSelectionRect("scroll-h"); hit {
		t.Fatalf("horizontally scrolled-away selection returned (%v,%v %vx%v), want ok=false", rx, ry, rw, rh)
	}
	// Columns 28..35 (x=224..280, shifted by -200 -> 24..80 inside 98px content box) must be visible.
	w.SetInputSelection("scroll-h", 28, 35)
	sx, sy, sw, sh, hit := w.InputSelectionRect("scroll-h")
	if !hit || sw <= 0 || sh <= 0 {
		t.Fatalf("horizontally scrolled-into-view selection = (%v,%v %vx%v, %v), want visible rect", sx, sy, sw, sh, hit)
	}
	if sx < hx || sy < hy || sx+sw > hx+hw+1 || sy+sh > hy+hh+1 {
		t.Fatalf("horizontally scrolled selection (%v,%v %vx%v) escaped box (%v,%v %vx%v)",
			sx, sy, sw, sh, hx, hy, hw, hh)
	}

	// 1b. Vertically scrolled multiline input (scrollY < 0): wrapped words span 20+ lines.
	words := make([]string, 30)
	for i := range words {
		words[i] = "abcdefghij" // 80px each -> wraps one per line inside ~98px content width
	}
	wrappedText := strings.Join(words, " ")
	wV := NewTestWindow(t, WindowCfg{Width: 400, Height: 300})
	wV.textMeasurer = &caretStubMeasurer{charWidth: 8, fontHeight: 16}
	wV.TestRender(func(*Window) View {
		return Input(InputCfg{
			ID:         "scroll-v",
			Text:       wrappedText,
			Mode:       InputMultiline,
			Scrollable: true,
			Sizing:     FixedFixed,
			Width:      120,
			Height:     64,
		})
	})
	wV.ScrollVerticalTo("scroll-v", -160)
	wV.TestRender(nil)
	if got := wV.ScrollVerticalOffset("scroll-v"); got >= 0 {
		t.Fatalf("ScrollVerticalOffset = %v, want < 0", got)
	}
	vx, vy, vw, vh, ok := wV.ElementBounds("scroll-v")
	if !ok {
		t.Fatal("ElementBounds failed for scroll-v")
	}
	// First word (line 0) is scrolled off the top -> ok=false.
	wV.SetInputSelection("scroll-v", 0, 5)
	if rx, ry, rw, rh, hit := wV.InputSelectionRect("scroll-v"); hit {
		t.Fatalf("vertically scrolled-away line 0 selection returned (%v,%v %vx%v), want ok=false", rx, ry, rw, rh)
	}
	// Word 10 (y=160, shifted by -160 -> visible at top of viewport) must be visible and clipped.
	word10Start := 10 * (len("abcdefghij") + 1)
	wV.SetInputSelection("scroll-v", word10Start, word10Start+6)
	vsx, vsy, vsw, vsh, hit := wV.InputSelectionRect("scroll-v")
	if !hit || vsw <= 0 || vsh <= 0 {
		t.Fatalf("vertically scrolled-into-view selection = (%v,%v %vx%v, %v), want visible rect", vsx, vsy, vsw, vsh, hit)
	}
	if vsx < vx || vsy < vy || vsx+vsw > vx+vw+1 || vsy+vsh > vy+vh+1 {
		t.Fatalf("vertically scrolled selection (%v,%v %vx%v) escaped box (%v,%v %vx%v)",
			vsx, vsy, vsw, vsh, vx, vy, vw, vh)
	}

	// 2. Inert ancestor hides descendant from both ElementBounds and InputSelectionRect.
	wInert := NewTestWindow(t, WindowCfg{Width: 300, Height: 200})
	wInert.TestRender(func(*Window) View {
		return Column(ContainerCfg{
			ID:    "inert-parent",
			inert: true,
			Content: []View{
				Input(InputCfg{ID: "child-in", Text: "hidden", Width: 120, Height: 32, Sizing: FixedFixed}),
			},
		})
	})
	if _, _, _, _, ok := wInert.ElementBounds("inert-parent:child-in"); ok {
		t.Fatal("ElementBounds returned ok=true for descendant of inert container")
	}
	if _, _, _, _, ok := wInert.InputSelectionRect("inert-parent:child-in"); ok {
		t.Fatal("InputSelectionRect returned ok=true for descendant of inert container")
	}

	// 3. RTL / BiDi text input selection returns valid UTF-8 byte offsets and visible rect.
	wRTL := NewTestWindow(t, WindowCfg{Width: 400, Height: 200})
	wRTL.textMeasurer = &caretStubMeasurer{charWidth: 8, fontHeight: 16}
	bidi := "שלום world" // Hebrew "שלום" (8 bytes) + " world" (6 bytes) = 14 bytes
	wRTL.TestRender(func(*Window) View {
		return Column(ContainerCfg{
			TextDir: TextDirRTL,
			Content: []View{
				Input(InputCfg{
					ID:     "rtl-in",
					Text:   bidi,
					Width:  200,
					Height: 32,
					Sizing: FixedFixed,
				}),
			},
		})
	})
	wRTL.SetInputSelection("rtl-in", 1, 9) // byte 1 is mid-'ש' -> snaps to 0; byte 9 is after ' '
	rs, re, ok := wRTL.InputSelection("rtl-in")
	if !ok || rs != 0 || re != 9 {
		t.Fatalf("RTL InputSelection = (%d, %d, %v), want (0, 9, true)", rs, re, ok)
	}
	rx, ry, rw, rh, ok := wRTL.InputSelectionRect("rtl-in")
	if !ok || rw <= 0 || rh <= 0 {
		t.Fatalf("RTL InputSelectionRect = (%v,%v %vx%v, %v), want positive visible rect", rx, ry, rw, rh, ok)
	}
}
