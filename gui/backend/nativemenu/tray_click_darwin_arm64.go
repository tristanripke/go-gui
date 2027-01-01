//go:build darwin && arm64 && !ios

package nativemenu

import (
	"github.com/ebitengine/purego/objc"

	"github.com/go-gui-org/go-gui/gui/internal/darwinffi"
)

// trayFC is a heap-allocated FCaller reused on the AppKit main thread.
// darwinffi.FCaller must never live on the Go stack (see gui/backend/CLAUDE.md).
var trayFC = new(darwinffi.FCaller)

func trayButtonScreenPos(button objc.ID) (x, y float32, ok bool) {
	if button == 0 {
		return 0, 0, false
	}
	win := button.Send(sel("window"))
	if win == 0 {
		return 0, 0, false
	}
	trayFC.Send(uintptr(win), uintptr(sel("frame")))
	fx, fy, fw, fh := trayFC.RD[0], trayFC.RD[1], trayFC.RD[2], trayFC.RD[3]

	// Flip AppKit y-up coordinates into y-down desktop coordinates using the
	// primary screen height (screens[0].frame.size.height). If screen height
	// is unavailable, report HasPos=false rather than emitting unflipped y-up coords.
	screens := class("NSScreen").Send(sel("screens"))
	if screens == 0 || objc.Send[uint](screens, sel("count")) == 0 {
		return 0, 0, false
	}
	primary := screens.Send(sel("objectAtIndex:"), uint(0))
	if primary == 0 {
		return 0, 0, false
	}
	trayFC.Send(uintptr(primary), uintptr(sel("frame")))
	desktopH := trayFC.RD[3]
	if desktopH <= 0 {
		return 0, 0, false
	}
	cx := fx + fw/2
	cy := desktopH - (fy + fh/2)
	return float32(cx), float32(cy), true
}
