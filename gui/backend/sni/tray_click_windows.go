//go:build windows

package sni

import "github.com/go-gui-org/go-gui/gui"

// fireTrayClick dispatches a NOTIFYICON_VERSION_4 NIN_SELECT or
// NIN_KEYSELECT activation. When the entry registered OnClickAt, it
// delivers the click coordinates and button there; otherwise it falls
// back to the legacy OnAction("") callback.
func (t *Tray) fireTrayClick(iconID uintptr, event uint16, x, y int32) {
	t.mu.Lock()
	var clickCb func(gui.TrayClickEvent)
	var actionCb func(string)
	for _, e := range t.entries {
		if uintptr(e.id) == iconID {
			clickCb = e.clickAtCb
			actionCb = e.actionCb
			break
		}
	}
	t.mu.Unlock()

	if clickCb != nil {
		btn := gui.MouseLeft
		if event == ninKeySelect {
			btn = gui.MouseInvalid
		}
		clickCb(gui.TrayClickEvent{
			X:      float32(x),
			Y:      float32(y),
			HasPos: true,
			Button: btn,
		})
		return
	}
	if actionCb != nil {
		actionCb("")
	}
}
