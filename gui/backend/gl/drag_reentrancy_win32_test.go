//go:build windows && !js

package gl

import (
	"runtime"
	"testing"

	"github.com/go-gui-org/go-gui/gui"
)

func TestStartWindowDragAndResizeArePostedAndVerifyPrimaryButton(t *testing.T) {
	runtime.LockOSThread()
	t.Cleanup(runtime.UnlockOSThread)

	origPrimary, origSend := primaryMouseDownFunc, sendSysCommandFunc
	t.Cleanup(func() {
		primaryMouseDownFunc, sendSysCommandFunc = origPrimary, origSend
	})

	b := newPlacedWindow(t)
	registerWindow(b.plat.hwnd, b)
	t.Cleanup(func() { unregisterWindow(b.plat.hwnd) })
	n := &nativePlatform{b: b}

	var sent []uintptr
	primaryMouseDownFunc = func() bool { return true }
	sendSysCommandFunc = func(_ uintptr, cmd uintptr) {
		sent = append(sent, cmd)
	}

	var cancelled int
	b.plat.w.MouseLock(gui.MouseLockCfg{
		MouseMove: func(_ gui.EventCtx) {},
		Cancel:    func(_ *gui.Window) { cancelled++ },
	})
	b.plat.capturing = true
	b.plat.buttonsDown = 1 << gui.MouseLeft

	// StartWindowDrag must post wmWindowOp, never call SendMessageW inline.
	n.StartWindowDrag()
	if len(sent) != 0 {
		t.Fatalf("StartWindowDrag ran SendMessageW inline: sent=%v, want empty", sent)
	}

	var msg msgW
	pumpMessages(&msg)
	if len(sent) != 1 || sent[0] != scMove|htCaption {
		t.Fatalf("StartWindowDrag after pump: sent=%#x, want [%#x]", sent, scMove|htCaption)
	}
	if b.plat.capturing || b.plat.buttonsDown != 0 {
		t.Fatalf("capture not cleared before SC_MOVE: capturing=%v buttonsDown=%d",
			b.plat.capturing, b.plat.buttonsDown)
	}
	if cancelled != 1 {
		t.Fatalf("MouseCancel calls = %d, want 1", cancelled)
	}

	// StartWindowResize posts windowOpStartResize with the matching WMSZ edge.
	sent = nil
	n.StartWindowResize(gui.EdgeBottomRight)
	if len(sent) != 0 {
		t.Fatalf("StartWindowResize ran SendMessageW inline: sent=%v, want empty", sent)
	}
	pumpMessages(&msg)
	if len(sent) != 1 || sent[0] != scSize|wmszBottomRight {
		t.Fatalf("StartWindowResize after pump: sent=%#x, want [%#x]", sent, scSize|wmszBottomRight)
	}

	// If the primary button was already released before the posted op ran
	// (fast click-release), SC_MOVE must be skipped so Windows does not
	// enter sticky keyboard-move mode.
	sent = nil
	primaryMouseDownFunc = func() bool { return false }
	n.StartWindowDrag()
	pumpMessages(&msg)
	if len(sent) != 0 {
		t.Fatalf("StartWindowDrag with button released sent=%#x, want empty", sent)
	}

	// If a MouseLock.Cancel hook hides the window during capture teardown,
	// SC_MOVE must not run on the now-hidden window.
	sent = nil
	primaryMouseDownFunc = func() bool { return true }
	b.plat.w.MouseLock(gui.MouseLockCfg{
		MouseMove: func(_ gui.EventCtx) {},
		Cancel:    func(win *gui.Window) { win.Hide() },
	})
	n.StartWindowDrag()
	pumpMessages(&msg)
	if len(sent) != 0 {
		t.Fatalf("StartWindowDrag after Cancel hid window sent=%#x, want empty", sent)
	}

	// Hidden windows must ignore posted drag/resize ops.
	n.StartWindowDrag()
	pumpMessages(&msg)
	if len(sent) != 0 {
		t.Fatalf("StartWindowDrag on hidden window sent=%#x, want empty", sent)
	}
}

func TestNestedEmitPreservesOuterEventAndStopsWalk(t *testing.T) {
	w := gui.NewTestWindow(t, gui.WindowCfg{Width: 400, Height: 100})
	b := &Backend{plat: platformState{w: w}}

	var spacerDown, tabCloseHits int
	w.SetView(func(_ *gui.Window) gui.View {
		return gui.Stack(gui.ContainerCfg{
			Sizing:     gui.FillFill,
			Padding:    gui.NoPadding,
			SizeBorder: gui.NoBorder,
			Content: []gui.View{
				gui.Column(gui.ContainerCfg{
					ID:         "tab_close",
					Sizing:     gui.FillFill,
					Padding:    gui.NoPadding,
					SizeBorder: gui.NoBorder,
					OnMouseDown: func(_ gui.EventCtx) {
						tabCloseHits++
					},
					OnClick: func(_ gui.EventCtx) {
						tabCloseHits++
					},
				}),
				gui.Column(gui.ContainerCfg{
					ID:         "spacer",
					Sizing:     gui.FillFill,
					Padding:    gui.NoPadding,
					SizeBorder: gui.NoBorder,
					OnMouseDown: func(ctx gui.EventCtx) {
						spacerDown++
						ctx.Consume()
						// Simulate a nested modal Win32 loop emitting
						// EventResized and rebuilding the layout mid-dispatch.
						b.emit(gui.Event{
							Type:         gui.EventResized,
							WindowWidth:  800,
							WindowHeight: 400,
						})
						ctx.Window.InvalidateLayout()
						ctx.Window.FrameFn()
					},
				}),
			},
		})
	})
	w.FrameFn()

	b.emit(gui.Event{
		Type:        gui.EventMouseDown,
		MouseX:      50,
		MouseY:      50,
		MouseButton: gui.MouseLeft,
	})

	if spacerDown != 1 {
		t.Fatalf("spacer OnMouseDown = %d, want 1", spacerDown)
	}
	if tabCloseHits != 0 {
		t.Fatalf("sibling tab_close fired %d times during nested resize/rebuild, want 0", tabCloseHits)
	}
	if b.plat.emitDepth != 0 {
		t.Fatalf("b.plat.emitDepth = %d after nested emit, want 0", b.plat.emitDepth)
	}
	if b.plat.evt.Type != gui.EventMouseDown || !b.plat.evt.IsHandled ||
		b.plat.evt.MouseButton != gui.MouseLeft {
		t.Fatalf("outer b.plat.evt clobbered: got {Type:%v IsHandled:%v Btn:%v}",
			b.plat.evt.Type, b.plat.evt.IsHandled, b.plat.evt.MouseButton)
	}
}

func TestKillFocusClearsLingeringCaptureAndCancelsMouseLock(t *testing.T) {
	w := gui.NewTestWindow(t, gui.WindowCfg{Width: 200, Height: 100})
	b := &Backend{plat: platformState{
		w:           w,
		capturing:   true,
		buttonsDown: 1 << gui.MouseLeft,
	}}
	var cancelled int
	w.MouseLock(gui.MouseLockCfg{
		MouseMove: func(_ gui.EventCtx) {},
		Cancel:    func(_ *gui.Window) { cancelled++ },
	})

	b.handleMessage(wmKillFocus, 0, 0)

	if b.plat.capturing || b.plat.buttonsDown != 0 {
		t.Fatalf("wmKillFocus left capture state: capturing=%v buttonsDown=%d",
			b.plat.capturing, b.plat.buttonsDown)
	}
	if cancelled != 1 {
		t.Fatalf("wmKillFocus MouseCancel calls = %d, want 1", cancelled)
	}
}
