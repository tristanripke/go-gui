//go:build windows && !js

package gl

import (
	"runtime"
	"testing"
	"unsafe"

	"github.com/go-gui-org/go-gui/gui"
)

func TestSendStartResizeReconcilesInitialSizeMismatch(t *testing.T) {
	t.Parallel()

	var events []gui.Event
	w := gui.NewTestWindow(t, gui.WindowCfg{
		Width:  1120,
		Height: 760,
		OnEvent: func(e *gui.Event, _ *gui.Window) {
			if e.Type == gui.EventResized {
				events = append(events, *e)
			}
		},
	})

	b := &Backend{
		physW:    1968,
		physH:    1291,
		dpiScale: 1.0,
		plat:     platformState{w: w},
	}

	// Reconciles even when attachWin32 saw no post-New resize.
	b.sendStartResize()
	if gw, gh := w.WindowSize(); gw != 1968 || gh != 1291 {
		t.Fatalf("WindowSize = (%d, %d), want (1968, 1291)", gw, gh)
	}
	if len(events) != 1 || events[0].WindowWidth != 1968 || events[0].WindowHeight != 1291 {
		t.Fatalf("EventResized = %+v, want single 1968x1291 event", events)
	}

	// Calling again once sizes match emits no duplicate event.
	b.sendStartResize()
	if len(events) != 1 {
		t.Fatalf("duplicate EventResized emitted: %+v", events)
	}

	// Zero client size is ignored.
	b.physW, b.physH = 0, 0
	b.sendStartResize()
	if len(events) != 1 {
		t.Fatalf("EventResized emitted for zero size: %+v", events)
	}
}

func TestSendStartResizeNoSpuriousShrinkAtFractionalDPI(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name  string
		w, h  int
		scale float32
	}{
		{"125pct_odd", 801, 603, 1.25},
		{"150pct_odd", 801, 601, 1.5},
		{"175pct_750", 750, 501, 1.75},
		{"130pct_default", 640, 480, 1.3},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var resizes int
			w := gui.NewTestWindow(t, gui.WindowCfg{
				Width:  tc.w,
				Height: tc.h,
				OnEvent: func(e *gui.Event, _ *gui.Window) {
					if e.Type == gui.EventResized {
						resizes++
					}
				},
			})
			b := &Backend{
				physW:    clientExtent(tc.w, tc.scale),
				physH:    clientExtent(tc.h, tc.scale),
				dpiScale: tc.scale,
				plat:     platformState{w: w},
			}
			b.sendStartResize()
			if resizes != 0 {
				t.Fatalf("spurious EventResized (%d) at scale=%v for %dx%d", resizes, tc.scale, tc.w, tc.h)
			}
			if gw, gh := w.WindowSize(); gw != tc.w || gh != tc.h {
				t.Fatalf("WindowSize shrank to (%d,%d), want (%d,%d)", gw, gh, tc.w, tc.h)
			}
		})
	}
}

func TestAttachWin32SyncsInitialMaximizedState(t *testing.T) {
	runtime.LockOSThread()
	t.Cleanup(runtime.UnlockOSThread)

	w := gui.NewTestWindow(t, gui.WindowCfg{Width: 400, Height: 300})
	w.Hide()
	var rep windowReports
	b, err := newSoftWin32(w, &rep, nil)
	if err != nil {
		t.Skipf("newSoftWin32 unavailable: %v", err)
	}
	t.Cleanup(func() { b.Destroy() })

	// Simulate shell launching the window maximized before attachWin32.
	pShowWindow.Call(b.plat.hwnd, swMaximize)
	if !isZoomed(b.plat.hwnd) {
		t.Skip("WM did not maximize test window")
	}

	b.attachWin32(w)
	if !w.IsMaximized() {
		t.Fatal("w.IsMaximized() = false after attachWin32 on maximized HWND, want true")
	}
}

func TestOpenWin32WindowRefitsOnMixedDPI(t *testing.T) {
	runtime.LockOSThread()
	t.Cleanup(runtime.UnlockOSThread)

	origSys, origWin := dpiForSystemFunc, dpiForWindowFunc
	dpiForSystemFunc = func() uint32 { return 168 } // 175% primary monitor
	dpiForWindowFunc = func(uintptr) uint32 { return 96 }
	t.Cleanup(func() {
		dpiForSystemFunc, dpiForWindowFunc = origSys, origWin
	})

	cfg := gui.WindowCfg{
		Width:     640,
		Height:    400,
		MinWidth:  320,
		MinHeight: 200,
		MaxWidth:  900,
		MaxHeight: 700,
	}
	w := gui.NewTestWindow(t, cfg)
	var rep windowReports
	b, err := openWin32Window(w, true, &rep)
	if err != nil {
		t.Skipf("openWin32Window unavailable: %v", err)
	}
	t.Cleanup(func() { b.plat.destroy() })

	style := windowStyleFor(cfg)
	wantW, wantH, wantMin, wantMax := initialWindowMetrics(cfg, cfg.Width, cfg.Height, style, 96)
	hiW, hiH, _, _ := initialWindowMetrics(cfg, cfg.Width, cfg.Height, style, 168)
	if wantW == hiW || wantH == hiH {
		t.Fatalf("expected 96 DPI (%dx%d) and 168 DPI (%dx%d) outer sizes to differ",
			wantW, wantH, hiW, hiH)
	}

	var wr rectW
	pGetWindowRect.Call(b.plat.hwnd, uintptr(unsafe.Pointer(&wr)))
	gotW, gotH := wr.right-wr.left, wr.bottom-wr.top
	if gotW != wantW || gotH != wantH {
		t.Fatalf("outer window size = %dx%d, want 96-DPI %dx%d (not 168-DPI %dx%d)",
			gotW, gotH, wantW, wantH, hiW, hiH)
	}
	if b.plat.minTrack != wantMin || b.plat.maxTrack != wantMax {
		t.Fatalf("track limits = (%+v, %+v), want 96-DPI (%+v, %+v)",
			b.plat.minTrack, b.plat.maxTrack, wantMin, wantMax)
	}

	// Simulate growing on a 168-DPI monitor pushing the window back across
	// a monitor boundary onto 96 DPI: track limits and size must converge.
	dpiCalls := 0
	dpiForSystemFunc = func() uint32 { return 96 }
	dpiForWindowFunc = func(uintptr) uint32 {
		dpiCalls++
		if dpiCalls == 1 {
			return 168
		}
		return 96
	}
	w2 := gui.NewTestWindow(t, cfg)
	var rep2 windowReports
	b2, err := openWin32Window(w2, true, &rep2)
	if err != nil {
		t.Skipf("openWin32Window unavailable: %v", err)
	}
	t.Cleanup(func() { b2.plat.destroy() })
	if b2.plat.minTrack != wantMin || b2.plat.maxTrack != wantMax {
		t.Fatalf("boundary-flip track limits = (%+v, %+v), want 96-DPI (%+v, %+v)",
			b2.plat.minTrack, b2.plat.maxTrack, wantMin, wantMax)
	}
	pGetWindowRect.Call(b2.plat.hwnd, uintptr(unsafe.Pointer(&wr)))
	if wr.right-wr.left != wantW || wr.bottom-wr.top != wantH {
		t.Fatalf("boundary-flip outer size = %dx%d, want 96-DPI %dx%d",
			wr.right-wr.left, wr.bottom-wr.top, wantW, wantH)
	}
}
