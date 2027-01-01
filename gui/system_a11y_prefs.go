package gui

// System text scaling and high-contrast accessibility preferences.
//
// Backends opt in by implementing the unexported nativeTextScale,
// nativeHighContrast, and nativeA11yPrefsCallback interfaces on their
// NativePlatform implementation, following the same pattern as
// PrefersReducedMotion and nativeTitlebar. Where a backend does not
// report a setting (or in headless tests), SystemTextScale returns 1.0
// and SystemHighContrast returns false.

const (
	minSystemTextScale float32 = 0.5
	maxSystemTextScale float32 = 4.0
)

type nativeTextScale interface {
	SystemTextScale() float32
}

type nativeHighContrast interface {
	SystemHighContrast() bool
}

type nativeA11yPrefsCallback interface {
	SetSystemTextScaleCallback(cb func(float32))
	SetSystemHighContrastCallback(cb func(bool))
}

// clampSystemTextScale normalizes a backend-reported scale factor into
// [0.5, 4.0], falling back to 1.0 on invalid readings.
func clampSystemTextScale(scale float32) float32 {
	if !f32IsFinite(scale) || scale <= 0 {
		return 1.0
	}
	return f32Clamp(scale, minSystemTextScale, maxSystemTextScale)
}

// SystemTextScale returns the OS user text-size scale factor (1.0 for
// normal text, >1.0 when the user enlarged system text in OS
// accessibility or font settings). Display DPI is reported separately
// via BackingScale; this factor captures user text-size preference
// without double-counting monitor DPI. Returns 1.0 when unavailable.
// exportaudit:keep — documented app API for OS text scaling preference
func (w *Window) SystemTextScale() float32 {
	if w == nil {
		return 1.0
	}
	np := w.NativePlatformBackend()
	if np == nil {
		return 1.0
	}
	ts, ok := np.(nativeTextScale)
	if !ok {
		return 1.0
	}
	return clampSystemTextScale(ts.SystemTextScale())
}

// SystemHighContrast reports whether the OS high-contrast or
// increased-contrast accessibility mode is currently enabled. Returns
// false when disabled or unavailable.
// exportaudit:keep — documented app API for OS high-contrast preference
func (w *Window) SystemHighContrast() bool {
	if w == nil {
		return false
	}
	np := w.NativePlatformBackend()
	if np == nil {
		return false
	}
	hc, ok := np.(nativeHighContrast)
	if !ok {
		return false
	}
	return hc.SystemHighContrast()
}

// OnSystemTextScale registers cb for OS text-scale changes. The
// callback runs on the frame thread with the clamped scale factor.
// Replaces any previous callback; nil unregisters.
// exportaudit:keep — documented app API for OS text scaling preference
func (w *Window) OnSystemTextScale(cb func(float32)) {
	if w == nil || w.destroyed.Load() {
		return
	}
	w.appearanceMu.Lock()
	w.textScaleHook = cb
	w.appearanceMu.Unlock()
	w.refreshA11yPrefsSubscription()
}

// OnSystemHighContrast registers cb for OS high-contrast changes. The
// callback runs on the frame thread with the new setting. Replaces any
// previous callback; nil unregisters.
// exportaudit:keep — documented app API for OS high-contrast preference
func (w *Window) OnSystemHighContrast(cb func(bool)) {
	if w == nil || w.destroyed.Load() {
		return
	}
	w.appearanceMu.Lock()
	w.highContrastHook = cb
	w.appearanceMu.Unlock()
	w.refreshA11yPrefsSubscription()
}

func (w *Window) dispatchSystemTextScale(scale float32) {
	clamped := clampSystemTextScale(scale)
	w.QueueCommand(func(win *Window) {
		win.appearanceMu.RLock()
		hook := win.textScaleHook
		win.appearanceMu.RUnlock()
		if hook != nil {
			hook(clamped)
		}
	})
}

func (w *Window) dispatchSystemHighContrast(on bool) {
	w.QueueCommand(func(win *Window) {
		win.appearanceMu.RLock()
		hook := win.highContrastHook
		win.appearanceMu.RUnlock()
		if hook != nil {
			hook(on)
		}
	})
}

func (w *Window) refreshA11yPrefsSubscription() {
	if w == nil || w.destroyed.Load() {
		return
	}
	np := w.NativePlatformBackend()
	if np == nil {
		return
	}
	cbPlat, ok := np.(nativeA11yPrefsCallback)
	if !ok {
		return
	}
	w.appearanceMu.RLock()
	hasScale := w.textScaleHook != nil
	hasContrast := w.highContrastHook != nil
	w.appearanceMu.RUnlock()
	if hasScale {
		cbPlat.SetSystemTextScaleCallback(w.dispatchSystemTextScale)
	} else {
		cbPlat.SetSystemTextScaleCallback(nil)
	}
	if hasContrast {
		cbPlat.SetSystemHighContrastCallback(w.dispatchSystemHighContrast)
	} else {
		cbPlat.SetSystemHighContrastCallback(nil)
	}
}

func (w *Window) clearA11yPrefsSubscription() {
	w.appearanceMu.Lock()
	w.textScaleHook = nil
	w.highContrastHook = nil
	w.appearanceMu.Unlock()
	if cbPlat, ok := w.nativePlatform.(nativeA11yPrefsCallback); ok {
		cbPlat.SetSystemTextScaleCallback(nil)
		cbPlat.SetSystemHighContrastCallback(nil)
	}
}
