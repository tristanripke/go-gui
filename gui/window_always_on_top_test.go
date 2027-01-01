package gui

import "testing"

type alwaysOnTopRecorder struct {
	noopNativePlatform
	calls []bool
}

func (r *alwaysOnTopRecorder) SetAlwaysOnTop(onTop bool) {
	r.calls = append(r.calls, onTop)
}

func TestWindowAlwaysOnTopDefaultAndConfig(t *testing.T) {
	w := NewTestWindow(t, WindowCfg{Width: 400, Height: 300})
	if w.AlwaysOnTop() {
		t.Fatal("default AlwaysOnTop = true, want false")
	}

	wTop := NewTestWindow(t, WindowCfg{Width: 400, Height: 300, AlwaysOnTop: true})
	if !wTop.AlwaysOnTop() {
		t.Fatal("WindowCfg.AlwaysOnTop:true -> AlwaysOnTop = false, want true")
	}
}

func TestWindowSetAlwaysOnTopForwardsAndCaches(t *testing.T) {
	w := NewTestWindow(t, WindowCfg{Width: 400, Height: 300})
	// Before native platform attaches, caches cleanly without panic.
	w.SetAlwaysOnTop(true)
	if !w.AlwaysOnTop() {
		t.Fatal("expected AlwaysOnTop = true before platform attach")
	}

	rec := &alwaysOnTopRecorder{}
	w.SetNativePlatform(rec)
	w.SetAlwaysOnTop(false)
	w.SetAlwaysOnTop(true)

	if !w.AlwaysOnTop() {
		t.Fatal("expected AlwaysOnTop = true after toggle")
	}
	if len(rec.calls) != 3 || !rec.calls[0] || rec.calls[1] || !rec.calls[2] {
		t.Fatalf("platform calls = %v, want [true false true]", rec.calls)
	}

	// External WM state sync updates getter cleanly.
	DispatchWindowAlwaysOnTop(w, false)
	if w.AlwaysOnTop() {
		t.Fatal("expected AlwaysOnTop = false after DispatchWindowAlwaysOnTop(false)")
	}
}

func TestWindowSetAlwaysOnTopIgnoredWhenDestroyed(t *testing.T) {
	w := NewTestWindow(t, WindowCfg{Width: 400, Height: 300})
	rec := &alwaysOnTopRecorder{}
	w.SetNativePlatform(rec)
	w.WindowCleanup()

	w.SetAlwaysOnTop(true)
	if w.AlwaysOnTop() {
		t.Fatal("destroyed window accepted SetAlwaysOnTop(true)")
	}
	if len(rec.calls) != 0 {
		t.Fatalf("destroyed window forwarded SetAlwaysOnTop: %v", rec.calls)
	}
}

func TestWindowAlwaysOnTopNilReceiver(t *testing.T) {
	var w *Window
	w.SetAlwaysOnTop(true)
	DispatchWindowAlwaysOnTop(w, true)
	if w.AlwaysOnTop() {
		t.Fatal("nil Window.AlwaysOnTop() = true, want false")
	}
}

func TestWindowSetAlwaysOnTopUnsupportedPlatformNoop(t *testing.T) {
	w := NewTestWindow(t, WindowCfg{Width: 400, Height: 300})
	w.SetNativePlatform(noopNativePlatform{})
	w.SetAlwaysOnTop(true)
	if !w.AlwaysOnTop() {
		t.Fatal("expected cached AlwaysOnTop = true on unsupported platform")
	}
}
