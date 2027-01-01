//go:build js && wasm

package web

import (
	"math"
	"strconv"
	"strings"
	"sync"
	"syscall/js"
)

const highContrastMediaQuery = "(forced-colors: active), (prefers-contrast: more)"

var (
	webA11yMu          sync.Mutex
	webHighContrastCBs = make(map[*nativePlatform]func(bool))
	webContrastMQ      js.Value
	webContrastFn      js.Func
	webContrastModern  bool
)

// SystemTextScale reads the browser's root computed font size relative
// to the standard 16px CSS default.
func (n *nativePlatform) SystemTextScale() float32 {
	win := js.Global()
	doc := win.Get("document")
	if !doc.Truthy() {
		return 1.0
	}
	root := doc.Get("documentElement")
	getStyle := win.Get("getComputedStyle")
	if !root.Truthy() || getStyle.IsUndefined() || getStyle.IsNull() {
		return 1.0
	}
	fs := getStyle.Invoke(root).Get("fontSize").String()
	fs = strings.TrimSpace(strings.TrimSuffix(fs, "px"))
	px, err := strconv.ParseFloat(fs, 64)
	if err != nil || math.IsNaN(px) || math.IsInf(px, 0) || px <= 0 {
		return 1.0
	}
	return float32(px / 16.0)
}

// SystemHighContrast checks the CSS forced-colors:active and
// prefers-contrast:more media queries.
func (n *nativePlatform) SystemHighContrast() bool {
	matchMedia := js.Global().Get("matchMedia")
	if matchMedia.IsUndefined() || matchMedia.IsNull() {
		return false
	}
	mq := matchMedia.Invoke(highContrastMediaQuery)
	return mq.Truthy() && mq.Get("matches").Bool()
}

// SetSystemTextScaleCallback is a no-op on the web backend because browsers
// expose no DOM event for root computed font-size changes.
func (n *nativePlatform) SetSystemTextScaleCallback(_ func(float32)) {}

// SetSystemHighContrastCallback registers cb for live CSS forced-colors and
// prefers-contrast media query changes. A nil cb unregisters and releases
// the listener when no subscribers remain.
func (n *nativePlatform) SetSystemHighContrastCallback(cb func(bool)) {
	webA11yMu.Lock()
	defer webA11yMu.Unlock()
	if cb == nil {
		delete(webHighContrastCBs, n)
		if len(webHighContrastCBs) == 0 {
			stopWebHighContrastListenerLocked()
		}
		return
	}
	webHighContrastCBs[n] = cb
	startWebHighContrastListenerLocked()
}

func startWebHighContrastListenerLocked() {
	if webContrastMQ.Truthy() {
		return
	}
	matchMedia := js.Global().Get("matchMedia")
	if matchMedia.IsUndefined() || matchMedia.IsNull() {
		return
	}
	mq := matchMedia.Invoke(highContrastMediaQuery)
	if !mq.Truthy() {
		return
	}
	fn := js.FuncOf(func(_ js.Value, args []js.Value) any {
		on := mq.Get("matches").Bool()
		if len(args) > 0 && args[0].Truthy() {
			if m := args[0].Get("matches"); !m.IsUndefined() {
				on = m.Bool()
			}
		}
		dispatchWebHighContrast(on)
		return nil
	})
	if add := mq.Get("addEventListener"); !add.IsUndefined() && !add.IsNull() {
		mq.Call("addEventListener", "change", fn)
		webContrastModern = true
	} else if addLegacy := mq.Get("addListener"); !addLegacy.IsUndefined() && !addLegacy.IsNull() {
		mq.Call("addListener", fn)
		webContrastModern = false
	} else {
		fn.Release()
		return
	}
	webContrastMQ = mq
	webContrastFn = fn
}

func stopWebHighContrastListenerLocked() {
	if !webContrastMQ.Truthy() {
		return
	}
	if webContrastModern {
		webContrastMQ.Call("removeEventListener", "change", webContrastFn)
	} else {
		webContrastMQ.Call("removeListener", webContrastFn)
	}
	webContrastFn.Release()
	webContrastMQ = js.Value{}
	webContrastFn = js.Func{}
}

func dispatchWebHighContrast(on bool) {
	webA11yMu.Lock()
	cbs := make([]func(bool), 0, len(webHighContrastCBs))
	for _, cb := range webHighContrastCBs {
		cbs = append(cbs, cb)
	}
	webA11yMu.Unlock()
	for _, cb := range cbs {
		cb(on)
	}
}
