//go:build windows && !js

package gl

import (
	"testing"
	"unsafe"
)

func TestWin32A11yStructSizes(t *testing.T) {
	if got := unsafe.Sizeof(logFontW{}); got != 92 {
		t.Fatalf("sizeof(logFontW) = %d, want 92", got)
	}
	if got := unsafe.Sizeof(nonClientMetricsW{}); got != 504 {
		t.Fatalf("sizeof(nonClientMetricsW) = %d, want 504", got)
	}
	if got := unsafe.Sizeof(highContrastW{}); got != 16 {
		t.Fatalf("sizeof(highContrastW) = %d, want 16", got)
	}
}

func TestWin32LiveA11yPrefQueries(t *testing.T) {
	scale, ok := queryNonClientMetricsTextScale()
	if !ok {
		t.Fatal("queryNonClientMetricsTextScale failed on Windows host")
	}
	if scale < 0.5 || scale > 4.0 {
		t.Fatalf("unexpected live NCM text scale: %v", scale)
	}
	if _, ok := querySystemHighContrast(); !ok {
		t.Fatal("querySystemHighContrast failed on Windows host")
	}
}

func TestCombineWindowsTextScale(t *testing.T) {
	tests := []struct {
		name   string
		reg    float32
		regOK  bool
		ncm    float32
		ncmOK  bool
		want   float32
		wantOK bool
	}{
		{"reg_override", 1.5, true, 1.0, true, 1.5, true},
		{"ncm_fallback_when_reg_default", 1.0, true, 1.25, true, 1.25, true},
		{"ncm_only", 1.0, false, 1.25, true, 1.25, true},
		{"neither", 1.0, false, 1.0, false, 1.0, false},
		{"ncm_larger_than_reg", 1.25, true, 1.5, true, 1.5, true},
	}
	for _, tc := range tests {
		got, ok := combineWindowsTextScale(tc.reg, tc.regOK, tc.ncm, tc.ncmOK)
		if ok != tc.wantOK || got != tc.want {
			t.Errorf("%s: got (%v, %v), want (%v, %v)", tc.name, got, ok, tc.want, tc.wantOK)
		}
	}
}

func TestWin32A11yPrefsCallbacksDeduplicate(t *testing.T) {
	origScale := winTextScaleQuery
	origContrast := winHighContrastQuery
	t.Cleanup(func() {
		winTextScaleQuery = origScale
		winHighContrastQuery = origContrast
		winA11yPrefsMu.Lock()
		winTextScaleKnown = false
		winContrastKnown = false
		winTextScaleCBs = make(map[*nativePlatform]func(float32))
		winHighContrastCBs = make(map[*nativePlatform]func(bool))
		winA11yPrefsMu.Unlock()
	})

	curScale := float32(1.0)
	curContrast := false
	winTextScaleQuery = func() (float32, bool) { return curScale, true }
	winHighContrastQuery = func() (bool, bool) { return curContrast, true }

	np := &nativePlatform{}
	var scales []float32
	var contrasts []bool
	np.SetSystemTextScaleCallback(func(s float32) { scales = append(scales, s) })
	np.SetSystemHighContrastCallback(func(on bool) { contrasts = append(contrasts, on) })

	// Unchanged broadcast must not fire.
	systemA11yPrefsChanged()
	if len(scales) != 0 || len(contrasts) != 0 {
		t.Fatalf("unexpected callbacks on unchanged values: scales=%v contrasts=%v", scales, contrasts)
	}

	// Flip both -> fires once each.
	curScale = 1.5
	curContrast = true
	systemA11yPrefsChanged()
	systemA11yPrefsChanged()
	if len(scales) != 1 || scales[0] != 1.5 {
		t.Fatalf("scales = %v, want [1.5]", scales)
	}
	if len(contrasts) != 1 || !contrasts[0] {
		t.Fatalf("contrasts = %v, want [true]", contrasts)
	}

	// Unregistering the last callback resets baseline so re-subscribing re-seeds.
	np.SetSystemTextScaleCallback(nil)
	np.SetSystemHighContrastCallback(nil)
	curScale = 2.0
	curContrast = false
	np.SetSystemTextScaleCallback(func(s float32) { scales = append(scales, s) })
	np.SetSystemHighContrastCallback(func(on bool) { contrasts = append(contrasts, on) })
	systemA11yPrefsChanged()
	if len(scales) != 1 || len(contrasts) != 1 {
		t.Fatalf("re-seeded unchanged values fired callbacks: scales=%v contrasts=%v", scales, contrasts)
	}
}
