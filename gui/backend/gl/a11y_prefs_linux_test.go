//go:build linux && !js && !android

package gl

import (
	"math"
	"sync/atomic"
	"testing"
	"time"
)

func TestLinuxTextScaleRejectsInvalidValues(t *testing.T) {
	t.Cleanup(func() {
		textScaleCache.bits.Store(0)
		textScaleCache.readAt.Store(0)
	})
	for _, bad := range []float32{
		float32(math.NaN()),
		float32(math.Inf(1)),
		float32(math.Inf(-1)),
		0,
		-1.5,
	} {
		storeLinuxTextScale(bad, true)
		got := math.Float32frombits(textScaleCache.bits.Load())
		if got != 1.0 {
			t.Fatalf("storeLinuxTextScale(%v, true) stored %v, want 1.0", bad, got)
		}
	}
}

func TestLinuxA11yPrefsNotifyDedup(t *testing.T) {
	t.Cleanup(func() {
		linuxA11yMu.Lock()
		linuxTextScaleCBs = make(map[*nativePlatform]func(float32))
		linuxContrastCBs = make(map[*nativePlatform]func(bool))
		linuxScaleKnown = false
		linuxContrastKnow = false
		linuxA11yMu.Unlock()
	})
	np := &nativePlatform{}
	var scales []float32
	var contrasts []bool
	linuxA11yMu.Lock()
	linuxTextScaleCBs[np] = func(s float32) { scales = append(scales, s) }
	linuxContrastCBs[np] = func(on bool) { contrasts = append(contrasts, on) }
	linuxA11yMu.Unlock()

	notifyLinuxTextScale(float32(math.NaN()))
	notifyLinuxTextScale(float32(math.Inf(1)))
	notifyLinuxTextScale(0)
	if len(scales) != 0 {
		t.Fatalf("invalid text scales notified: %v", scales)
	}
	notifyLinuxTextScale(1.25)
	notifyLinuxTextScale(1.25)
	if len(scales) != 1 || scales[0] != 1.25 {
		t.Fatalf("scales = %v, want [1.25]", scales)
	}
	notifyLinuxHighContrast(true)
	notifyLinuxHighContrast(true)
	if len(contrasts) != 1 || !contrasts[0] {
		t.Fatalf("contrasts = %v, want [true]", contrasts)
	}
}

func TestLinuxA11yPrefsTTLAndCache(t *testing.T) {
	origScaleQ := linuxTextScaleQuery
	origContrastQ := linuxHighContrastQuery
	origTTL := a11yPrefsTTL
	t.Cleanup(func() {
		linuxTextScaleQuery = origScaleQ
		linuxHighContrastQuery = origContrastQ
		a11yPrefsTTL = origTTL
		for textScaleCache.refreshing.Load() || highContrastCache.refreshing.Load() {
			time.Sleep(time.Millisecond)
		}
		textScaleCache.bits.Store(0)
		textScaleCache.readAt.Store(0)
		highContrastCache.value.Store(hcUnread)
		highContrastCache.readAt.Store(0)
	})

	a11yPrefsTTL = time.Hour
	var scaleCalls, contrastCalls atomic.Int32
	linuxTextScaleQuery = func() (float32, bool) {
		scaleCalls.Add(1)
		return 1.25, true
	}
	linuxHighContrastQuery = func() (bool, bool) {
		contrastCalls.Add(1)
		return true, true
	}

	np := &nativePlatform{}
	for range 5 {
		if got := np.SystemTextScale(); got != 1.25 {
			t.Fatalf("SystemTextScale = %v, want 1.25", got)
		}
		if !np.SystemHighContrast() {
			t.Fatal("SystemHighContrast = false, want true")
		}
	}
	if scaleCalls.Load() != 1 || contrastCalls.Load() != 1 {
		t.Fatalf("expected 1 cached query each, got scale=%d contrast=%d",
			scaleCalls.Load(), contrastCalls.Load())
	}
}

func TestLinuxA11yMonitorStopAndMissingSchema(t *testing.T) {
	origScaleCmd := textScaleMonCmd
	origContrastCmd := highContrastMonCmd
	origDelay := a11yMonRestartDelay
	t.Cleanup(func() {
		np := &nativePlatform{}
		np.SetSystemTextScaleCallback(nil)
		np.SetSystemHighContrastCallback(nil)
		linuxA11yMu.Lock()
		for k := range linuxTextScaleCBs {
			delete(linuxTextScaleCBs, k)
		}
		for k := range linuxContrastCBs {
			delete(linuxContrastCBs, k)
		}
		m1 := detachMonitorLocked(&linuxScaleMon)
		m2 := detachMonitorLocked(&linuxContrastMon)
		linuxScaleDisabled = false
		linuxContrastDisable = false
		linuxScaleKnown = false
		linuxContrastKnow = false
		linuxA11yMu.Unlock()
		if m1 != nil {
			<-m1.reaped
		}
		if m2 != nil {
			<-m2.reaped
		}
		textScaleMonCmd = origScaleCmd
		highContrastMonCmd = origContrastCmd
		a11yMonRestartDelay = origDelay
	})

	a11yMonRestartDelay = 5 * time.Millisecond

	// 1. Live monitor delivers values and stops cleanly with reader-owned Wait().
	textScaleMonCmd = []string{"sh", "-c", "echo 'text-scaling-factor: 1.5'; exec sleep 30"}
	gotScale := make(chan float32, 1)
	np := &nativePlatform{}
	np.SetSystemTextScaleCallback(func(s float32) {
		select {
		case gotScale <- s:
		default:
		}
	})
	select {
	case s := <-gotScale:
		if s != 1.5 {
			t.Fatalf("monitor emitted scale %v, want 1.5", s)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for monitor text-scale emission")
	}
	np.SetSystemTextScaleCallback(nil)
	linuxA11yMu.Lock()
	activeMon := linuxScaleMon
	linuxA11yMu.Unlock()
	if activeMon != nil {
		t.Fatal("linuxScaleMon was not cleared after unsubscribe")
	}

	// 2. Missing GNOME schema exits non-zero, gets reaped, and disables retries permanently.
	highContrastMonCmd = []string{"sh", "-c", "echo \"No such schema 'org.gnome.desktop.a11y.interface'\" >&2; exit 1"}
	np.SetSystemHighContrastCallback(func(bool) {})
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		linuxA11yMu.Lock()
		disabled := linuxContrastDisable
		mon := linuxContrastMon
		linuxA11yMu.Unlock()
		if disabled && mon == nil {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	linuxA11yMu.Lock()
	disabled := linuxContrastDisable
	mon := linuxContrastMon
	linuxA11yMu.Unlock()
	if !disabled || mon != nil {
		t.Fatalf("missing schema monitor state = (disabled=%v, mon=%v), want (true, nil)", disabled, mon)
	}
}
