package gui

import "testing"

func TestA11yInputTextValueSelectionAndSetValue(t *testing.T) {
	textVal := "hello world"
	var gotCtx EventCtx
	w := NewTestWindow(t, WindowCfg{Width: 400, Height: 300})
	render := func(_ *Window) View {
		return Column(ContainerCfg{
			Sizing: FillFill,
			Content: []View{
				Input(InputCfg{
					ID:   "note",
					Text: textVal,
					OnTextChanged: func(next string, ctx EventCtx) {
						textVal = next
						gotCtx = ctx
					},
				}),
				Input(InputCfg{
					ID:         "secret",
					Text:       "hunter2",
					IsPassword: true,
				}),
				Input(InputCfg{
					ID:       "ro",
					Text:     "locked",
					ReadOnly: true,
					OnTextChanged: func(next string, _ EventCtx) {
						textVal = next
					},
				}),
			},
		})
	}
	w.TestRender(render)

	// Set a selection on "note" and collect a11y nodes.
	StateMap[string, inputState](w, nsInput, capMany).Set("note", inputState{
		CursorPos: 5,
		selectBeg: 0,
		selectEnd: 5,
	})
	var nodes []A11yNode
	var live []liveNode
	a11yCollectWindow(w, &w.layout, -1, &nodes, "", &live)
	w.a11y.nodes = nodes

	noteIdx, secretIdx, roIdx := -1, -1, -1
	for i, n := range nodes {
		if n.Role != AccessRoleTextField {
			continue
		}
		switch n.Value {
		case "hello world":
			noteIdx = i
		case "locked":
			roIdx = i
		default:
			secretIdx = i
		}
	}
	if noteIdx < 0 || secretIdx < 0 || roIdx < 0 {
		t.Fatalf("missing text field nodes: %+v", nodes)
	}
	if nodes[noteIdx].TextSelStart != 0 || nodes[noteIdx].TextSelEnd != 5 {
		t.Fatalf("note selection = (%d, %d), want (0, 5)",
			nodes[noteIdx].TextSelStart, nodes[noteIdx].TextSelEnd)
	}
	if nodes[secretIdx].Value != "" {
		t.Fatalf("password field exposed Value = %q, want empty", nodes[secretIdx].Value)
	}

	// A11yActionFocus focuses the node.
	a11yActionCallback(w, A11yActionFocus, noteIdx)
	if w.FocusID() != "note" {
		t.Fatalf("FocusID = %q, want %q", w.FocusID(), "note")
	}

	// a11ySetTextCallback updates editable Input with non-nil EventCtx.Window/Layout and ignores ReadOnly.
	a11ySetTextCallback(w, noteIdx, "café😀!")
	if textVal != "café😀!" {
		t.Fatalf("textVal = %q, want %q", textVal, "café😀!")
	}
	if gotCtx.Window != w || gotCtx.Layout == nil {
		t.Fatalf("OnTextChanged EventCtx = %+v, want non-nil Window and Layout", gotCtx)
	}
	st := StateReadOr(w, nsInput, "note", inputState{})
	if st.CursorPos != len("café😀!") {
		t.Fatalf("CursorPos after SetText = %d bytes, want %d bytes", st.CursorPos, len("café😀!"))
	}
	a11ySetTextCallback(w, roIdx, "tampered")
	if textVal != "café😀!" {
		t.Fatalf("readonly input modified textVal to %q", textVal)
	}

	// a11ySetSelectionCallback converts rune offsets to UTF-8 byte offsets.
	// "café😀!" bytes: c(0) a(1) f(2) é(3..5) 😀(5..9) !(9..10)
	// runes:          0    1    2    3       4        5
	a11ySetSelectionCallback(w, noteIdx, 3, 5)
	st = StateReadOr(w, nsInput, "note", inputState{})
	if st.selectBeg != 3 || st.selectEnd != 9 || st.CursorPos != 9 {
		t.Fatalf("forward selection state = %+v, want bytes [3,9] cursor=9", st)
	}
	if got := textVal[st.selectBeg:st.selectEnd]; got != "é😀" {
		t.Fatalf("selected substring = %q, want %q", got, "é😀")
	}

	// Re-collect a11y nodes and verify UTF-8 byte -> rune conversion.
	nodes = nodes[:0]
	live = live[:0]
	a11yCollectWindow(w, &w.layout, -1, &nodes, "", &live)
	w.a11y.nodes = nodes
	if nodes[noteIdx].TextSelStart != 3 || nodes[noteIdx].TextSelEnd != 5 {
		t.Fatalf("exposed forward selection = (%d, %d), want rune offsets (3, 5)",
			nodes[noteIdx].TextSelStart, nodes[noteIdx].TextSelEnd)
	}

	// Backwards selection (anchor > active cursor) must be preserved in both directions.
	a11ySetSelectionCallback(w, noteIdx, 5, 3)
	st = StateReadOr(w, nsInput, "note", inputState{})
	if st.selectBeg != 9 || st.selectEnd != 3 || st.CursorPos != 3 {
		t.Fatalf("backwards selection state = %+v, want bytes [9,3] cursor=3", st)
	}
	nodes = nodes[:0]
	live = live[:0]
	a11yCollectWindow(w, &w.layout, -1, &nodes, "", &live)
	if nodes[noteIdx].TextSelStart != 5 || nodes[noteIdx].TextSelEnd != 3 {
		t.Fatalf("exposed backwards selection = (%d, %d), want rune offsets (5, 3)",
			nodes[noteIdx].TextSelStart, nodes[noteIdx].TextSelEnd)
	}

	// Collapsed caret after multi-byte emoji maps cleanly to rune offset 5.
	a11ySetSelectionCallback(w, noteIdx, 5, 5)
	st = StateReadOr(w, nsInput, "note", inputState{})
	if st.CursorPos != 9 || st.selectBeg != 0 || st.selectEnd != 0 {
		t.Fatalf("collapsed caret state = %+v, want cursor=9 no selection", st)
	}
	nodes = nodes[:0]
	live = live[:0]
	a11yCollectWindow(w, &w.layout, -1, &nodes, "", &live)
	if nodes[noteIdx].TextSelStart != 5 || nodes[noteIdx].TextSelEnd != 5 {
		t.Fatalf("exposed caret = (%d, %d), want (5, 5)",
			nodes[noteIdx].TextSelStart, nodes[noteIdx].TextSelEnd)
	}
}

func TestA11ySetTextInputPipeline(t *testing.T) {
	singleVal := "init"
	multiVal := "line1"
	maskedVal := ""
	preVal := "ok"
	passVal := "oldpw"
	preRejected := false

	w := NewTestWindow(t, WindowCfg{Width: 400, Height: 400})
	render := func(_ *Window) View {
		return Column(ContainerCfg{
			Sizing: FillFill,
			Content: []View{
				Input(InputCfg{
					ID:        "single",
					Text:      singleVal,
					MaxLength: 8,
					OnTextChanged: func(next string, _ EventCtx) {
						singleVal = next
					},
				}),
				Input(InputCfg{
					ID:   "multi",
					Mode: InputMultiline,
					Text: multiVal,
					OnTextChanged: func(next string, _ EventCtx) {
						multiVal = next
					},
				}),
				Input(InputCfg{
					ID:   "masked",
					Mask: "999-999",
					Text: maskedVal,
					OnTextChanged: func(next string, _ EventCtx) {
						maskedVal = next
					},
				}),
				Input(InputCfg{
					ID:        "pre",
					Text:      preVal,
					MaxLength: 5,
					PreTextChange: func(_, proposed string) (string, bool) {
						if proposed == "bad" {
							preRejected = true
							return "", false
						}
						if proposed == "grow" {
							return "123456789", true
						}
						return proposed, true
					},
					OnTextChanged: func(next string, _ EventCtx) {
						preVal = next
					},
				}),
				Input(InputCfg{
					ID:         "pw",
					Text:       passVal,
					IsPassword: true,
					OnTextChanged: func(next string, _ EventCtx) {
						passVal = next
					},
				}),
			},
		})
	}

	collect := func() map[string]int {
		w.TestRender(render)
		var nodes []A11yNode
		var live []liveNode
		a11yCollectWindow(w, &w.layout, -1, &nodes, "", &live)
		w.a11y.nodes = nodes
		idxByID := map[string]int{}
		for i := range nodes {
			if l := a11yFindLayout(&w.layout, i); l != nil && l.Shape != nil {
				idxByID[l.Shape.idKey()] = i
			}
		}
		return idxByID
	}

	idx := collect()

	// Seed a non-negative cursorOffset to verify editCommit and selection reset it to -1.
	st := inputStateOrDefault("single", w)
	st.cursorOffset = 42
	inputStoreState("single", w, st)

	// MaxLength refuses oversize text.
	a11ySetTextCallback(w, idx["single"], "123456789")
	if singleVal != "init" {
		t.Fatalf("MaxLength failed to refuse oversize text: got %q", singleVal)
	}

	// Single-line strips CR/LF and records undo + resets cursorOffset.
	a11ySetTextCallback(w, idx["single"], "ab\r\ncd")
	if singleVal != "abcd" {
		t.Fatalf("single-line filtering got %q, want %q", singleVal, "abcd")
	}
	st = inputStateOrDefault("single", w)
	if st.cursorOffset != -1 {
		t.Fatalf("cursorOffset after SetText = %v, want -1", st.cursorOffset)
	}
	if undone := inputUndo(singleVal, "single", w); undone != "init" {
		t.Fatalf("inputUndo after a11ySetText = %q, want %q", undone, "init")
	}

	// Selection callback also resets cursorOffset to -1.
	st = inputStateOrDefault("single", w)
	st.cursorOffset = 19
	inputStoreState("single", w, st)
	a11ySetSelectionCallback(w, idx["single"], 1, 3)
	if got := inputStateOrDefault("single", w).cursorOffset; got != -1 {
		t.Fatalf("cursorOffset after SetSelection = %v, want -1", got)
	}

	// Multiline preserves line breaks.
	a11ySetTextCallback(w, idx["multi"], "a\nb")
	if multiVal != "a\nb" {
		t.Fatalf("multiline got %q, want %q", multiVal, "a\nb")
	}

	// Mask formats valid input and rejects non-matching input.
	a11ySetTextCallback(w, idx["masked"], "123456")
	if maskedVal != "123-456" {
		t.Fatalf("masked got %q, want %q", maskedVal, "123-456")
	}
	idx = collect()
	a11ySetTextCallback(w, idx["masked"], "abcdef")
	if maskedVal != "123-456" {
		t.Fatalf("mask failed to reject invalid input: got %q", maskedVal)
	}

	// PreTextChange rejection and MaxLength-capped adjustment.
	a11ySetTextCallback(w, idx["pre"], "bad")
	if !preRejected || preVal != "ok" {
		t.Fatalf("PreTextChange reject: rejected=%v val=%q", preRejected, preVal)
	}
	a11ySetTextCallback(w, idx["pre"], "grow")
	if preVal != "12345" {
		t.Fatalf("PreTextChange adjusted cap got %q, want %q", preVal, "12345")
	}

	// Password field updates callback value without leaking plaintext to a11Y.Value.
	a11ySetTextCallback(w, idx["pw"], "newpw")
	if passVal != "newpw" {
		t.Fatalf("password OnTextChanged got %q, want %q", passVal, "newpw")
	}
	if pwLayout := a11yFindLayout(&w.layout, idx["pw"]); pwLayout.Shape.a11Y.Value != "" {
		t.Fatalf("password shape a11Y.Value leaked %q", pwLayout.Shape.a11Y.Value)
	}
}

func TestA11ySetSelectionIgnoresNonTextWidget(t *testing.T) {
	w := NewTestWindow(t, WindowCfg{Width: 400, Height: 200})
	w.TestRender(func(_ *Window) View {
		return Column(ContainerCfg{
			Content: []View{
				Button(ButtonCfg{ID: "btn"}),
			},
		})
	})
	var nodes []A11yNode
	var live []liveNode
	a11yCollectWindow(w, &w.layout, -1, &nodes, "", &live)
	w.a11y.nodes = nodes
	btnIdx := -1
	for i := range nodes {
		if l := a11yFindLayout(&w.layout, i); l != nil && l.Shape != nil && l.Shape.idKey() == "btn" {
			btnIdx = i
			break
		}
	}
	if btnIdx < 0 {
		t.Fatal("button not found in a11y tree")
	}
	a11ySetSelectionCallback(w, btnIdx, 0, 3)
	if w.IsFocus("btn") {
		t.Fatal("a11ySetSelectionCallback focused non-text button")
	}
	if _, ok := StateMap[string, inputState](w, nsInput, capMany).Get("btn"); ok {
		t.Fatal("a11ySetSelectionCallback wrote inputState for non-text button")
	}
}
