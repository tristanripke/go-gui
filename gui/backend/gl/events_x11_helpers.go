//go:build linux && !js && !android

package gl

import (
	"github.com/jezek/xgb/xproto"

	"github.com/go-gui-org/go-gui/gui"
	"github.com/go-gui-org/go-gui/gui/backend/internal/x11key"
)

func (b *Backend) handleXButtonPress(e xproto.ButtonPressEvent) {
	switch e.Detail {
	case 4:
		b.emitScroll(0, x11ScrollLines, e.EventX, e.EventY, e.State)
	case 5:
		b.emitScroll(0, -x11ScrollLines, e.EventX, e.EventY, e.State)
	case 6:
		b.emitScroll(x11ScrollLines, 0, e.EventX, e.EventY, e.State)
	case 7:
		b.emitScroll(-x11ScrollLines, 0, e.EventX, e.EventY, e.State)
	default:
		btn := x11key.MapButton(byte(e.Detail))
		// Back, forward and other extra buttons send no release
		// (that case passes 1-3 only), so they are not presses:
		// recording one would hand button 8 to a later window drag,
		// and gui drops MouseInvalid anyway (#1098).
		if btn == gui.MouseInvalid {
			return
		}
		// Remember the press for a later StartWindowDrag /
		// StartWindowResize, which reports it to the WM.
		b.plat.pressRootX = e.RootX
		b.plat.pressRootY = e.RootY
		b.plat.pressButton = byte(e.Detail)
		b.plat.havePress = true
		x, y := b.logicalXY(int32(e.EventX), int32(e.EventY))
		b.emit(gui.Event{
			Type:        gui.EventMouseDown,
			MouseX:      x,
			MouseY:      y,
			MouseButton: btn,
			Modifiers:   b.plat.modifiers(e.State),
		})
	}
}

func (b *Backend) handleXConfigureNotify(e xproto.ConfigureNotifyEvent) {
	w := b.plat.w
	// The root window's: RandR sends it for a logical monitor that was
	// set or deleted (xrandr --setmonitor), with no screen change event.
	if e.Window == b.plat.root {
		gui.DispatchScreensChanged(w)
		return
	}
	scaleChanged := b.maybeRescaleDPI()
	if !b.plat.perMonitorDPI() {
		// maybeRescaleDPI refreshes the cached root position only
		// when it tracks per-monitor DPI. Otherwise invalidate here so
		// the IME caret rect is recomputed against the new position.
		b.plat.haveLastPos = false
	}
	nw, nh := int32(e.Width), int32(e.Height)
	if !scaleChanged && nw == b.plat.physW && nh == b.plat.physH {
		// A move only: no frame follows.
		b.imeResendRect()
		return
	}
	b.plat.physW = nw
	b.plat.physH = nh
	b.resizeX11()
	lw, lh := b.logicalXY(b.physW, b.physH)
	b.emit(gui.Event{
		Type:         gui.EventResized,
		WindowWidth:  int(lw),
		WindowHeight: int(lh),
	})
	w.FrameFn()
	b.presentX11(w)
}
