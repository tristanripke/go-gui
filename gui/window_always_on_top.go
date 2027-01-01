package gui

// SetAlwaysOnTop pins or unpins the window above ordinary windows.
//
// Best-effort: honored on Windows (HWND_TOPMOST / HWND_NOTOPMOST),
// X11 (_NET_WM_STATE_ABOVE), and macOS (NSFloatingWindowLevel /
// NSNormalWindowLevel); ignored on platforms without a z-order level
// API (Wayland, web, mobile).
//
// Safe to call before the backend attaches — the value is cached and
// replayed when the native window is created. Otherwise call it from
// the UI thread or Window.QueueCommand.
// exportaudit:keep — public window z-order API
func (w *Window) SetAlwaysOnTop(onTop bool) {
	if w == nil || w.destroyed.Load() {
		return
	}
	w.alwaysOnTop.Store(onTop)
	if p, ok := w.nativePlatform.(nativeAlwaysOnTop); ok {
		p.SetAlwaysOnTop(onTop)
	}
}

// DispatchWindowAlwaysOnTop updates the cached always-on-top flag from
// the platform's window-manager state (for example X11 _NET_WM_STATE_ABOVE
// toggled externally via the window manager).
func DispatchWindowAlwaysOnTop(w *Window, onTop bool) {
	if w == nil || w.destroyed.Load() {
		return
	}
	w.alwaysOnTop.Store(onTop)
}

// AlwaysOnTop reports whether always-on-top is currently enabled on
// the window (from WindowCfg.AlwaysOnTop or the last SetAlwaysOnTop).
// Safe to call from any goroutine.
// exportaudit:keep — public window z-order getter
func (w *Window) AlwaysOnTop() bool {
	if w == nil {
		return false
	}
	return w.alwaysOnTop.Load()
}
