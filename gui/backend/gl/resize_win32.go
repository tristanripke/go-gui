//go:build windows && !js

package gl

import (
	"github.com/go-gui-org/go-gui/gui"
	"github.com/go-gui-org/go-gui/gui/backend/internal/devscale"
)

// Seams overridden in unit tests to verify modal resize, DPI-change, and
// WM_PAINT repaint ordering without requiring a live WGL context.
var (
	livePresentWin32Func = (*Backend).presentWin32
	resizeWin32Func      = (*Backend).resizeWin32
	dpiScalePinnedFunc   = func() bool { _, pinned := devscale.Override(); return pinned }
)

func (b *Backend) canPresentWin32() bool {
	return b.plat.hwnd != 0 && (b.plat.soft != nil || b.plat.hglrc != 0)
}

// pumpAndPresentWin32 runs a re-entrancy-safe frame pump (Window.PumpFrame)
// and presents it when a frame was produced. Guarding the entire pump and
// present with b.plat.painting prevents nested WndProc messages (e.g. a
// WGL driver pumping WM_PAINT or WM_SIZE inside SwapBuffers) from
// re-entering renderFrame/SwapBuffers, while PumpFrame avoids deadlocking
// on w.mu or clobbering scratch state when Win32 re-enters during FrameFn.
// When forcePresent is true, InvalidateRender ensures PumpFrame produces a
// frame for the newly exposed or resized surface even if layout is clean.
func (b *Backend) pumpAndPresentWin32(w *gui.Window, forcePresent bool) {
	if b.plat.painting || w == nil || !b.canPresentWin32() || b.physW <= 0 || b.physH <= 0 {
		return
	}
	b.plat.painting = true
	defer func() { b.plat.painting = false }()
	if forcePresent {
		w.InvalidateRender()
	}
	if w.PumpFrame() {
		livePresentWin32Func(b, w)
	}
}

// refreshSizeAndScaleWin32 refreshes physical size and DPI scale from hwnd,
// syncs w.BackingScale before layout runs, and emits EventResized when the
// logical client size or DPI scale changed.
func (b *Backend) refreshSizeAndScaleWin32(w *gui.Window) {
	prevScale := b.dpiScale
	resizeWin32Func(b)
	dpiChanged := b.dpiScale != prevScale
	b.syncBackingScale(w)
	if w == nil || b.physW <= 0 || b.physH <= 0 {
		return
	}
	scale := b.dpiScale
	if scale <= 0 {
		scale = 1
	}
	gw, gh := w.WindowSize()
	if gw > 0 && gh > 0 &&
		b.physW == clientExtent(gw, scale) &&
		b.physH == clientExtent(gh, scale) {
		if dpiChanged {
			b.emit(gui.Event{
				Type:         gui.EventResized,
				WindowWidth:  gw,
				WindowHeight: gh,
			})
		}
		return
	}
	lw, lh := b.logicalXY(b.physW, b.physH)
	if int(lw) <= 0 || int(lh) <= 0 {
		return
	}
	if dpiChanged || gw != int(lw) || gh != int(lh) {
		b.emit(gui.Event{
			Type:         gui.EventResized,
			WindowWidth:  int(lw),
			WindowHeight: int(lh),
		})
	}
}

// handleSizeWin32 handles WM_SIZE: updates occluded/maximized state,
// refreshes physical size and BackingScale *before* layout runs so
// scale-dependent layouts rebuild immediately, and repaints live during
// modal drag-resize.
func (b *Backend) handleSizeWin32(w *gui.Window, wparam uintptr) (uintptr, bool) {
	// Minimized: stop asking for animation frames until restore
	// (issue #943). True occlusion by other windows has no cheap
	// Win32 signal, so only minimize counts.
	if wparam == sizeMinimized {
		gui.DispatchWindowOccluded(w, true)
		return 0, true
	}
	// Restored or maximized. Before the frame pump below, so that frame
	// is the full refresh the show asks for.
	gui.DispatchWindowOccluded(w, false)
	b.syncWindowState()
	// Refresh physical size + DPI and adopt BackingScale before layout
	// runs, then derive the logical size from the authoritative client
	// rect rather than lParam's 16-bit words (which sign-extend past 32767).
	resizeWin32Func(b)
	b.syncBackingScale(w)
	lw, lh := b.logicalXY(b.physW, b.physH)
	b.emit(gui.Event{
		Type:         gui.EventResized,
		WindowWidth:  int(lw),
		WindowHeight: int(lh),
	})
	// While SetWindowPos is running inside WM_DPICHANGED on a GL window,
	// defer the swap until SetWindowPos returns so we present once into
	// the resized WGL backbuffer instead of swapping twice.
	if b.plat.inDPIChanged && b.plat.soft == nil {
		return 0, true
	}
	// Repaint live during modal drag-resize.
	b.pumpAndPresentWin32(w, true)
	return 0, true
}

func (b *Backend) applyDPIChangedRect(lparam uintptr) {
	x, y, cx, cy, ok := dpiChangedBounds(lparam)
	if !ok {
		return
	}
	b.plat.inDPIChanged = true
	defer func() { b.plat.inDPIChanged = false }()
	pSetWindowPos.Call(b.plat.hwnd, 0,
		uintptr(x), uintptr(y), uintptr(cx), uintptr(cy),
		swpNoZOrder|swpNoActivate)
}

// handleDPIChangedWin32 handles WM_DPICHANGED: adopts the suggested monitor
// rect (unless GOGUI_DEVICE_SCALE pins the scale), then refreshes size/scale
// and presents a GL frame *after* SetWindowPos returns so WGL drivers whose
// default backbuffer resizes after SetWindowPos never leave exposed regions
// black during a modal cross-monitor drag.
func (b *Backend) handleDPIChangedWin32(lparam uintptr) (uintptr, bool) {
	w := b.plat.w
	// The scale in Screens can change with it. The check is queued, so it
	// reads the scale after the resize below.
	gui.DispatchScreensChanged(w)
	// GOGUI_DEVICE_SCALE pins the scale, so the window keeps its size.
	// The suggested rect is scaled by the real DPI ratio and would
	// change the logical size (#971).
	if dpiScalePinnedFunc() {
		return 0, true
	}
	b.applyDPIChangedRect(lparam)
	// Soft windows already presented synchronously in the nested WM_SIZE
	// above and do not defer backbuffer reallocation; GL windows skipped
	// the nested swap and present once here after SetWindowPos returns.
	if b.plat.soft != nil || w == nil || !b.canPresentWin32() || isIconic(b.plat.hwnd) {
		return 0, true
	}
	b.refreshSizeAndScaleWin32(w)
	b.pumpAndPresentWin32(w, true)
	return 0, true
}

// paintWin32GL answers WM_PAINT for GL windows. It always validates the
// update region so Windows does not re-deliver WM_PAINT continuously.
// During a modal SC_MOVE / SC_SIZE loop (inSizeMove), the Go event loop
// is blocked, so it pumps and presents live to repaint exposed or newly
// enlarged WGL backbuffer regions. Outside a modal size/move loop, it
// invalidates render so the normal run loop paints on its next turn
// without blocking WndProc on SwapBuffers or presenting before OnInit.
func (b *Backend) paintWin32GL() {
	if b.plat.hwnd != 0 {
		pValidateRect.Call(b.plat.hwnd, 0)
	}
	w := b.plat.w
	if b.plat.painting || w == nil || !b.canPresentWin32() || isIconic(b.plat.hwnd) {
		return
	}
	if !b.plat.inSizeMove {
		w.InvalidateRender()
		return
	}
	cw, ch := clientSize(b.plat.hwnd)
	if cw <= 0 || ch <= 0 {
		return
	}
	if cw != b.physW || ch != b.physH || windowScale(b.plat.hwnd) != b.dpiScale {
		b.refreshSizeAndScaleWin32(w)
	}
	b.pumpAndPresentWin32(w, true)
}
