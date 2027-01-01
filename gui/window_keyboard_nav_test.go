package gui

import (
	"sync"
	"testing"
)

func TestWindowKeyboardNavEvents(t *testing.T) {
	var nilWin *Window
	if nilWin.KeyboardNav() {
		t.Fatal("nil Window.KeyboardNav() = true, want false")
	}

	w := NewTestWindow(t, WindowCfg{Width: 320, Height: 200})
	w.TestRender(func(*Window) View {
		return Row(ContainerCfg{
			Sizing: FillFill,
			Content: []View{
				Button(ButtonCfg{
					ID:      "first",
					Content: []View{Text(TextCfg{Text: "First"})},
					OnClick: func(EventCtx) {},
				}),
				Button(ButtonCfg{
					ID:      "second",
					Content: []View{Text(TextCfg{Text: "Second"})},
					OnClick: func(EventCtx) {},
				}),
			},
		})
	})

	// Fresh window starts in keyboard mode so startup focus shows a ring.
	if !w.KeyboardNav() {
		t.Fatal("fresh Window.KeyboardNav() = false, want true")
	}

	// Real mouse click switches to pointer mode.
	if err := w.TestClick("first"); err != nil {
		t.Fatal(err)
	}
	if w.KeyboardNav() {
		t.Fatal("after mouse click, KeyboardNav() = true, want false")
	}

	// Modifier-only key does not re-enter keyboard mode.
	w.EventFn(&Event{Type: EventKeyDown, KeyCode: KeyLeftShift, Modifiers: ModShift})
	if w.KeyboardNav() {
		t.Fatal("after Shift-only key, KeyboardNav() = true, want false")
	}

	// Shortcut chords (Ctrl+C / Super+C) do not re-enter keyboard mode.
	w.EventFn(&Event{Type: EventKeyDown, KeyCode: KeyC, Modifiers: ModCtrl})
	if w.KeyboardNav() {
		t.Fatal("after Ctrl+C chord, KeyboardNav() = true, want false")
	}
	w.EventFn(&Event{Type: EventKeyDown, KeyCode: KeyC, Modifiers: ModSuper})
	if w.KeyboardNav() {
		t.Fatal("after Super+C chord, KeyboardNav() = true, want false")
	}

	// Programmatic SetFocus preserves the last input device.
	w.SetFocus("second")
	if w.KeyboardNav() {
		t.Fatal("after SetFocus following click, KeyboardNav() = true, want false")
	}

	// Tab re-enters keyboard mode.
	w.EventFn(&Event{Type: EventKeyDown, KeyCode: KeyTab})
	if !w.KeyboardNav() {
		t.Fatal("after Tab key, KeyboardNav() = false, want true")
	}

	// Real touch tap switches back to pointer mode.
	x, y := hitPoint(t, w, "first")
	w.EventFn(touchEvent(EventTouchesBegan, 1, x, y))
	w.settle()
	w.EventFn(touchEvent(EventTouchesEnded, 1, x, y))
	w.settle()
	if w.KeyboardNav() {
		t.Fatal("after touch tap, KeyboardNav() = true, want false")
	}

	// Navigation arrow keys with modifiers still count as keyboard nav.
	w.EventFn(&Event{Type: EventKeyDown, KeyCode: KeyDown, Modifiers: ModAlt})
	if !w.KeyboardNav() {
		t.Fatal("after Alt+Down, KeyboardNav() = false, want true")
	}

	// Click again, then verify assistive-technology action restores keyboard mode.
	if err := w.TestClick("first"); err != nil {
		t.Fatal(err)
	}
	if w.KeyboardNav() {
		t.Fatal("after second click, KeyboardNav() = true, want false")
	}
	var live []liveNode
	w.a11y.nodes = w.a11y.nodes[:0]
	a11yCollect(&w.layout, -1, &w.a11y.nodes, "", &live)
	idx := -1
	for i := range w.a11y.nodes {
		if l := a11yFindLayout(&w.layout, i); l != nil && l.Shape.ID == "first" {
			idx = i
			break
		}
	}
	if idx < 0 {
		t.Fatal("accessibility node for button not found")
	}
	a11yActionCallback(w, A11yActionPress, idx)
	if !w.KeyboardNav() {
		t.Fatal("after a11y press, KeyboardNav() = false, want true")
	}
}

func TestWindowKeyboardNavConcurrentReads(t *testing.T) {
	w := NewTestWindow(t, WindowCfg{Width: 200, Height: 100})
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		for i := range 200 {
			w.viewState.pointerInput.Store(i%2 == 0)
		}
	}()
	go func() {
		defer wg.Done()
		for range 200 {
			_ = w.KeyboardNav()
		}
	}()
	wg.Wait()
}
