//go:build darwin && arm64 && !ios

package metal

import (
	"sync"

	"github.com/ebitengine/purego/objc"

	"github.com/go-gui-org/go-gui/gui/internal/darwinffi"
)

// macOS desktop AppKit exposes no global OS user text-scaling factor
// equivalent to Windows TextScaleFactor or GNOME text-scaling-factor;
// NSFont.systemFontSize is always the constant 13pt desktop baseline.
// High contrast IS exposed via NSWorkspace.accessibilityDisplayShouldIncreaseContrast
// with live updates delivered on NSWorkspaceAccessibilityDisplayOptionsDidChangeNotification.

var (
	macA11yPrefsMu     sync.Mutex
	macHighContrastCBs = make(map[*nativePlatform]func(bool))
	macContrastKnown   bool
	macContrastLast    bool
	macContrastObs     objc.ID
)

// SystemTextScale returns 1.0 because macOS AppKit exposes no global OS
// text-scaling factor for desktop windows.
func (n *nativePlatform) SystemTextScale() float32 {
	return 1.0
}

// SystemHighContrast reports NSWorkspace.accessibilityDisplayShouldIncreaseContrast.
func (n *nativePlatform) SystemHighContrast() bool {
	return readMacHighContrast()
}

// SetSystemTextScaleCallback is a no-op on macOS because AppKit emits no
// global desktop text-scale change notification.
func (n *nativePlatform) SetSystemTextScaleCallback(_ func(float32)) {}

// SetSystemHighContrastCallback registers cb for live macOS Increase Contrast
// changes delivered via NSWorkspaceAccessibilityDisplayOptionsDidChangeNotification.
// A nil cb unregisters.
func (n *nativePlatform) SetSystemHighContrastCallback(cb func(bool)) {
	macA11yPrefsMu.Lock()
	defer macA11yPrefsMu.Unlock()
	if cb == nil {
		delete(macHighContrastCBs, n)
		if len(macHighContrastCBs) == 0 {
			macContrastWatchStopLocked()
			macContrastKnown = false
		}
		return
	}
	if !macContrastKnown {
		macContrastLast = readMacHighContrast()
		macContrastKnown = true
	}
	macHighContrastCBs[n] = cb
	macContrastWatchStartLocked()
}

func readMacHighContrast() bool {
	loadObjc()
	pool := darwinffi.PoolPush()
	defer darwinffi.PoolPop(pool)
	ws := darwinffi.Class("NSWorkspace").Send(darwinffi.Sel("sharedWorkspace"))
	if ws == 0 {
		return false
	}
	return objc.Send[bool](ws, darwinffi.Sel("accessibilityDisplayShouldIncreaseContrast"))
}

func goMacHighContrastChanged(on bool) {
	macA11yPrefsMu.Lock()
	if macContrastKnown && on == macContrastLast {
		macA11yPrefsMu.Unlock()
		return
	}
	macContrastKnown = true
	macContrastLast = on
	cbs := make([]func(bool), 0, len(macHighContrastCBs))
	for _, cb := range macHighContrastCBs {
		cbs = append(cbs, cb)
	}
	macA11yPrefsMu.Unlock()
	for _, cb := range cbs {
		cb(on)
	}
}

var macContrastObserverClass = sync.OnceValue(func() objc.Class {
	cls, err := objc.RegisterClass("GoGuiA11yPrefsObserver",
		objc.GetClass("NSObject"), nil, nil, []objc.MethodDef{{
			Cmd: darwinffi.Sel("accessibilityDisplayOptionsDidChange:"),
			Fn: func(_ objc.ID, _ objc.SEL, _ objc.ID) {
				goMacHighContrastChanged(readMacHighContrast())
			},
		}})
	if err != nil {
		panic("metal: " + err.Error())
	}
	return cls
})

func macContrastWatchStartLocked() {
	if macContrastObs != 0 {
		return
	}
	loadObjc()
	pool := darwinffi.PoolPush()
	defer darwinffi.PoolPop(pool)
	appkit := darwinffi.Open(darwinffi.PathAppKit)
	notifName := objc.ID(darwinffi.Data(appkit, "NSWorkspaceAccessibilityDisplayOptionsDidChangeNotification"))
	if notifName == 0 {
		return
	}
	ws := darwinffi.Class("NSWorkspace").Send(darwinffi.Sel("sharedWorkspace"))
	if ws == 0 {
		return
	}
	nc := ws.Send(darwinffi.Sel("notificationCenter"))
	if nc == 0 {
		return
	}
	obs := objc.ID(macContrastObserverClass()).Send(darwinffi.Sel("new"))
	nc.Send(darwinffi.Sel("addObserver:selector:name:object:"),
		obs,
		darwinffi.Sel("accessibilityDisplayOptionsDidChange:"),
		notifName,
		objc.ID(0))
	macContrastObs = obs
}

func macContrastWatchStopLocked() {
	if macContrastObs == 0 {
		return
	}
	pool := darwinffi.PoolPush()
	defer darwinffi.PoolPop(pool)
	ws := darwinffi.Class("NSWorkspace").Send(darwinffi.Sel("sharedWorkspace"))
	if ws != 0 {
		if nc := ws.Send(darwinffi.Sel("notificationCenter")); nc != 0 {
			nc.Send(darwinffi.Sel("removeObserver:"), macContrastObs)
		}
	}
	macContrastObs.Send(darwinffi.Sel("release"))
	macContrastObs = 0
}
