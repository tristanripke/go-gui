//go:build windows && !js

package gl

import (
	"errors"
	"runtime"
	"testing"
	"unsafe"

	"github.com/go-gui-org/go-gui/gui"
	gogl "github.com/go-gui-org/go-gui/gui/backend/internal/glbind"
)

func TestHandleSizeWin32SyncsBackingScaleBeforeFrameFn(t *testing.T) {
	origResize, origPresent, origPinned := resizeWin32Func, livePresentWin32Func, dpiScalePinnedFunc
	t.Cleanup(func() {
		resizeWin32Func, livePresentWin32Func, dpiScalePinnedFunc = origResize, origPresent, origPinned
	})

	w := gui.NewTestWindow(t, gui.WindowCfg{Width: 1120, Height: 760})
	w.BackingScale = 1.0
	var seenScales []float32
	w.SetView(func(win *gui.Window) gui.View {
		seenScales = append(seenScales, win.BackingScale)
		return gui.Column(gui.ContainerCfg{})
	})
	// Render initial frame at 1.0 so layout is clean before DPI changes.
	w.FrameFn()
	if len(seenScales) != 1 || seenScales[0] != 1.0 {
		t.Fatalf("initial view scales = %v, want [1]", seenScales)
	}

	b := &Backend{
		physW:    1120,
		physH:    760,
		dpiScale: 1.0,
		plat:     platformState{w: w, hwnd: 1, hglrc: 1},
	}

	// Simulate crossing from 100% -> 175% DPI: logical size stays 1120x760
	// while physical size grows to 1960x1330 and dpiScale becomes 1.75.
	resizeWin32Func = func(bk *Backend) {
		bk.physW = 1960
		bk.physH = 1330
		bk.dpiScale = 1.75
	}
	var presented int
	livePresentWin32Func = func(bk *Backend, win *gui.Window) {
		presented++
		// Re-entrant WM_SIZE / WM_PAINT during SwapBuffers must not re-enter
		// presentation recursively.
		bk.handleSizeWin32(win, 0)
		bk.paintWin32()
	}

	b.plat.inSizeMove = true
	b.handleSizeWin32(w, 0)

	if b.plat.painting {
		t.Fatal("b.plat.painting remained true after handleSizeWin32 returned")
	}
	if w.BackingScale != 1.75 {
		t.Fatalf("w.BackingScale = %v, want 1.75", w.BackingScale)
	}
	if len(seenScales) != 2 || seenScales[1] != 1.75 {
		t.Fatalf("view did not rebuild at new BackingScale during WM_SIZE: seen=%v, want [1 1.75]", seenScales)
	}
	if presented != 1 {
		t.Fatalf("present count = %d, want 1 (re-entrant WM_SIZE/WM_PAINT blocked)", presented)
	}

	// If w.mu is already held up the call stack AND BackingScale differs,
	// handleSizeWin32 must neither deadlock nor present.
	presented = 0
	resizeWin32Func = func(bk *Backend) {
		bk.physW = 2240
		bk.physH = 1520
		bk.dpiScale = 2.0
	}
	w.Lock()
	b.handleSizeWin32(w, 0)
	w.Unlock()
	if presented != 0 {
		t.Fatalf("handleSizeWin32 while w.mu held presented %d times, want 0", presented)
	}
	if w.BackingScale != 1.75 {
		t.Fatalf("w.BackingScale mutated while w.mu held: got %v, want 1.75", w.BackingScale)
	}
}

func TestHandleDPIChangedWin32RepaintsOnceAfterSetWindowPos(t *testing.T) {
	runtime.LockOSThread()
	t.Cleanup(runtime.UnlockOSThread)

	origResize, origPresent, origPinned := resizeWin32Func, livePresentWin32Func, dpiScalePinnedFunc
	t.Cleanup(func() {
		resizeWin32Func, livePresentWin32Func, dpiScalePinnedFunc = origResize, origPresent, origPinned
	})

	b := newPlacedWindow(t)
	// newPlacedWindow leaves hwnd unregistered; register it so SetWindowPos
	// synchronously routes WM_SIZE through wndProc -> handleSizeWin32.
	registerWindow(b.plat.hwnd, b)
	t.Cleanup(func() { unregisterWindow(b.plat.hwnd) })
	w := b.plat.w
	w.BackingScale = 1.0
	b.plat.hglrc = 1 // mark GL context attached for canPresentWin32
	t.Cleanup(func() { b.plat.hglrc = 0 })

	var presents int
	var nestedSizeCalls int
	var presentWhileInDPIChanged bool
	resizeWin32Func = func(bk *Backend) {
		if bk.plat.inDPIChanged {
			nestedSizeCalls++
		}
		bk.physW, bk.physH = clientSize(bk.plat.hwnd)
		bk.dpiScale = 1.75
	}
	livePresentWin32Func = func(bk *Backend, _ *gui.Window) {
		presents++
		if bk.plat.inDPIChanged {
			presentWhileInDPIChanged = true
		}
	}

	// Pass a real rectW that grows the window so SetWindowPos synchronously
	// emits WM_SIZE through wndProc. GL must skip the nested swap and
	// present exactly once after SetWindowPos returns.
	var cur rectW
	pGetWindowRect.Call(b.plat.hwnd, uintptr(unsafe.Pointer(&cur)))
	suggested := rectW{
		left:   cur.left,
		top:    cur.top,
		right:  cur.right + 120,
		bottom: cur.bottom + 80,
	}
	b.handleDPIChangedWin32(uintptr(unsafe.Pointer(&suggested)))

	if nestedSizeCalls == 0 {
		t.Fatal("SetWindowPos did not deliver synchronous WM_SIZE to wndProc")
	}
	if b.plat.inDPIChanged {
		t.Fatal("b.plat.inDPIChanged remained true after handleDPIChangedWin32")
	}
	if presentWhileInDPIChanged {
		t.Fatal("GL presented inside SetWindowPos instead of after it returned")
	}
	if w.BackingScale != 1.75 {
		t.Fatalf("w.BackingScale = %v, want 1.75", w.BackingScale)
	}
	if presents != 1 {
		t.Fatalf("GL present count across WM_DPICHANGED = %d, want 1 (no double swap)", presents)
	}

	// Soft windows present once inside the nested WM_SIZE and must not do a
	// second post-SetWindowPos render.
	presents = 0
	nestedSizeCalls = 0
	b.plat.soft = &softPresentWin32{}
	t.Cleanup(func() { b.plat.soft = nil })
	suggested.right += 40
	b.handleDPIChangedWin32(uintptr(unsafe.Pointer(&suggested)))
	if nestedSizeCalls == 0 {
		t.Fatal("SetWindowPos did not deliver synchronous WM_SIZE for soft window")
	}
	if presents != 1 {
		t.Fatalf("soft present count across WM_DPICHANGED = %d, want 1", presents)
	}
	b.plat.soft = nil

	// When GOGUI_DEVICE_SCALE pins the scale, WM_DPICHANGED must return
	// early without resizing or presenting.
	dpiScalePinnedFunc = func() bool { return true }
	presents = 0
	nestedSizeCalls = 0
	suggested.right += 40
	b.handleDPIChangedWin32(uintptr(unsafe.Pointer(&suggested)))
	if nestedSizeCalls != 0 || presents != 0 {
		t.Fatalf("pinned GOGUI_DEVICE_SCALE got size=%d presents=%d, want 0/0", nestedSizeCalls, presents)
	}
}

func TestPaintWin32GLLiveRepaintsOnlyInSizeMoveAndGuardsReentrancy(t *testing.T) {
	runtime.LockOSThread()
	t.Cleanup(runtime.UnlockOSThread)

	origResize, origPresent, origPinned := resizeWin32Func, livePresentWin32Func, dpiScalePinnedFunc
	t.Cleanup(func() {
		resizeWin32Func, livePresentWin32Func, dpiScalePinnedFunc = origResize, origPresent, origPinned
	})

	b := newPlacedWindow(t)
	w := b.plat.w
	b.physW, b.physH = clientSize(b.plat.hwnd)
	b.dpiScale = windowScale(b.plat.hwnd)

	var presents int
	resizeWin32Func = func(bk *Backend) {
		bk.physW, bk.physH = clientSize(bk.plat.hwnd)
		bk.dpiScale = windowScale(bk.plat.hwnd)
	}
	livePresentWin32Func = func(bk *Backend, _ *gui.Window) {
		presents++
		// Re-entrant WM_PAINT while already painting must be ignored.
		bk.paintWin32()
	}

	// Without a live GL context (hglrc == 0), paintWin32 must not call present.
	b.plat.inSizeMove = true
	b.paintWin32()
	if presents != 0 {
		t.Fatalf("paintWin32 with hglrc==0 called present %d times, want 0", presents)
	}

	b.plat.hglrc = 1
	t.Cleanup(func() { b.plat.hglrc = 0 })

	// Outside a modal size/move loop, WM_PAINT must NOT block WndProc with a
	// synchronous swap; it only invalidates render for the normal event loop.
	b.plat.inSizeMove = false
	var woken bool
	w.SetWakeMainFn(func() { woken = true })
	b.paintWin32()
	if presents != 0 {
		t.Fatalf("paintWin32 outside inSizeMove presented %d times, want 0", presents)
	}
	if !woken {
		t.Fatal("paintWin32 outside inSizeMove did not wake main loop via InvalidateRender")
	}

	// Inside a modal size/move loop (WM_ENTERSIZEMOVE..WM_EXITSIZEMOVE),
	// paintWin32 presents once and blocks re-entrancy.
	b.handleMessage(wmEnterSizeMove, 0, 0)
	if !b.plat.inSizeMove {
		t.Fatal("WM_ENTERSIZEMOVE did not set inSizeMove")
	}
	b.paintWin32()
	if presents != 1 {
		t.Fatalf("paintWin32 inside inSizeMove presented %d times, want 1", presents)
	}
	if b.plat.painting {
		t.Fatal("b.plat.painting remained true after paintWin32 returned")
	}

	// If w.mu is already held up the call stack AND size/scale differs
	// (forcing refreshSizeAndScaleWin32 -> syncBackingScale), paintWin32 must
	// bail out cleanly without deadlocking or presenting.
	presents = 0
	b.physW--
	b.dpiScale = 2.0
	w.Lock()
	b.paintWin32()
	w.Unlock()
	if presents != 0 {
		t.Fatalf("paintWin32 while w.mu held presented %d times, want 0", presents)
	}

	b.handleMessage(wmExitSizeMove, 0, 0)
	if b.plat.inSizeMove {
		t.Fatal("WM_EXITSIZEMOVE did not clear inSizeMove")
	}
}

func TestDrawFrameSetsGLViewportAfterClobber(t *testing.T) {
	runtime.LockOSThread()
	t.Cleanup(runtime.UnlockOSThread)
	t.Setenv("GOGUI_RENDERER", "gl")

	w := gui.NewTestWindow(t, gui.WindowCfg{
		Width:   240,
		Height:  160,
		BgColor: gui.Black,
	})
	w.Hide()
	b, err := New(w)
	if err != nil {
		if errors.Is(err, ErrNoGPUContext) {
			t.Skipf("no GPU context: %v", err)
		}
		t.Skipf("GL window unavailable: %v", err)
	}
	t.Cleanup(func() { b.Destroy() })
	b.attachWin32(w)

	w.SetView(func(_ *gui.Window) gui.View {
		return gui.Rectangle(gui.RectangleCfg{
			Sizing: gui.FillFill,
			Color:  gui.RGB(0, 200, 0),
		})
	})
	w.FrameFn()

	// Clobber glViewport to a tiny stale rect; drawFrame must restore the full
	// physical viewport so the bottom-right corner paints green instead of black.
	b.plat.makeCurrent()
	gogl.Viewport(0, 0, 16, 16)
	b.drawFrame(w)

	var px [4]byte
	gogl.BindFramebuffer(gogl.READ_FRAMEBUFFER, 0)
	gogl.ReadPixels(b.physW-8, 8, 1, 1, gogl.RGBA, gogl.UNSIGNED_BYTE, unsafe.Pointer(&px[0]))
	if px[1] < 150 || px[0] > 30 || px[2] > 30 {
		t.Fatalf("bottom-right pixel after clobbered viewport = %v, want green (~[0 200 0 255])", px)
	}
}
