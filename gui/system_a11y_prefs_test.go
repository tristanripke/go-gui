package gui

import (
	"math"
	"testing"
)

type stubA11yPrefsPlatform struct {
	noopNativePlatform
	scale      float32
	contrast   bool
	scaleCB    func(float32)
	contrastCB func(bool)
}

func (s *stubA11yPrefsPlatform) SystemTextScale() float32 { return s.scale }
func (s *stubA11yPrefsPlatform) SystemHighContrast() bool { return s.contrast }
func (s *stubA11yPrefsPlatform) SetSystemTextScaleCallback(cb func(float32)) {
	s.scaleCB = cb
}
func (s *stubA11yPrefsPlatform) SetSystemHighContrastCallback(cb func(bool)) {
	s.contrastCB = cb
}

func TestSystemTextScaleAndHighContrastDefaults(t *testing.T) {
	var nilWin *Window
	if got := nilWin.SystemTextScale(); got != 1.0 {
		t.Fatalf("nil window SystemTextScale = %v, want 1.0", got)
	}
	if nilWin.SystemHighContrast() {
		t.Fatal("nil window SystemHighContrast = true, want false")
	}
	nilWin.OnSystemTextScale(func(float32) {})
	nilWin.OnSystemHighContrast(func(bool) {})

	w := NewTestWindow(t, WindowCfg{Width: 200, Height: 200})
	if got := w.SystemTextScale(); got != 1.0 {
		t.Fatalf("nil platform SystemTextScale = %v, want 1.0", got)
	}
	if w.SystemHighContrast() {
		t.Fatal("nil platform SystemHighContrast = true, want false")
	}
}

func TestSystemTextScaleClampingAndHighContrast(t *testing.T) {
	w := NewTestWindow(t, WindowCfg{Width: 200, Height: 200})
	plat := &stubA11yPrefsPlatform{scale: 1.5, contrast: true}
	w.SetNativePlatform(plat)

	if got := w.SystemTextScale(); got != 1.5 {
		t.Fatalf("SystemTextScale = %v, want 1.5", got)
	}
	if !w.SystemHighContrast() {
		t.Fatal("SystemHighContrast = false, want true")
	}

	cases := []struct {
		in   float32
		want float32
	}{
		{float32(math.NaN()), 1.0},
		{float32(math.Inf(1)), 1.0},
		{-2.0, 1.0},
		{0, 1.0},
		{0.2, 0.5},
		{10.0, 4.0},
	}
	for _, c := range cases {
		plat.scale = c.in
		if got := w.SystemTextScale(); got != c.want {
			t.Errorf("SystemTextScale(%v) = %v, want %v", c.in, got, c.want)
		}
	}
}

func TestSystemA11yPrefsCallbacksReplayAndDispatch(t *testing.T) {
	w := NewTestWindow(t, WindowCfg{Width: 200, Height: 200})

	var gotScale float32
	var gotContrast bool
	var contrastCalls int

	// Register before backend attaches; SetNativePlatform must replay.
	w.OnSystemTextScale(func(s float32) { gotScale = s })
	w.OnSystemHighContrast(func(on bool) {
		gotContrast = on
		contrastCalls++
	})

	plat := &stubA11yPrefsPlatform{scale: 1.0}
	w.SetNativePlatform(plat)

	if plat.scaleCB == nil || plat.contrastCB == nil {
		t.Fatalf("callbacks not replayed on SetNativePlatform: scale=%v contrast=%v",
			plat.scaleCB != nil, plat.contrastCB != nil)
	}

	plat.scaleCB(1.75)
	plat.contrastCB(true)
	w.flushCommands()

	if gotScale != 1.75 {
		t.Fatalf("scale callback got %v, want 1.75", gotScale)
	}
	if !gotContrast || contrastCalls != 1 {
		t.Fatalf("contrast callback got (%v, %d), want (true, 1)", gotContrast, contrastCalls)
	}

	w.OnSystemTextScale(nil)
	w.OnSystemHighContrast(nil)
	if plat.scaleCB != nil || plat.contrastCB != nil {
		t.Fatal("nil callbacks should unregister from platform")
	}
}

func TestWindowCleanupUnregistersA11yPrefsCallbacks(t *testing.T) {
	w := NewWindow(WindowCfg{Width: 200, Height: 200})
	plat := &stubA11yPrefsPlatform{scale: 1.0}
	w.SetNativePlatform(plat)

	w.OnSystemTextScale(func(float32) {})
	w.OnSystemHighContrast(func(bool) {})
	if plat.scaleCB == nil || plat.contrastCB == nil {
		t.Fatal("expected callbacks registered before WindowCleanup")
	}

	w.WindowCleanup()
	if plat.scaleCB != nil || plat.contrastCB != nil {
		t.Fatalf("WindowCleanup leaked callbacks: scale=%v contrast=%v",
			plat.scaleCB != nil, plat.contrastCB != nil)
	}

	// Post-cleanup calls must not re-subscribe and leak OS monitors/observers.
	w.OnSystemTextScale(func(float32) {})
	w.OnSystemHighContrast(func(bool) {})
	w.refreshA11yPrefsSubscription()
	if plat.scaleCB != nil || plat.contrastCB != nil {
		t.Fatalf("post-cleanup registration leaked callbacks: scale=%v contrast=%v",
			plat.scaleCB != nil, plat.contrastCB != nil)
	}
}
