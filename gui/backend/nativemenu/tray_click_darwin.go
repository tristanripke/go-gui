//go:build darwin && !ios

package nativemenu

import (
	"github.com/ebitengine/purego/objc"

	"github.com/go-gui-org/go-gui/gui"
)

const (
	eventTypeLeftMouseUp    = 2
	eventTypeRightMouseDown = 3
	eventTypeRightMouseUp   = 4
	eventMaskLeftMouseUp    = 1 << eventTypeLeftMouseUp
	eventMaskRightMouseUp   = 1 << eventTypeRightMouseUp
	modifierFlagControl     = 1 << 18
)

func classifyTrayClickButton(evType, modFlags uint) gui.MouseButton {
	if evType == eventTypeRightMouseDown || evType == eventTypeRightMouseUp {
		return gui.MouseRight
	}
	if evType == eventTypeLeftMouseUp && modFlags&modifierFlagControl != 0 {
		return gui.MouseRight
	}
	return gui.MouseLeft
}

// configureTrayClick wires the status item menu and optional OnClickAt
// button action. When OnClickAt is nil, macOS attaches the NSMenu directly
// to the status item (standard behavior). When OnClickAt is set, left-click
// invokes OnClickAt with desktop anchor coordinates; right-click (or
// Ctrl+click) pops any configured menu via popUpStatusItemMenu:, or invokes
// OnClickAt with gui.MouseRight when no menu is attached.
func configureTrayClick(si, button objc.ID, trayID int, cfg gui.SystemTrayCfg) {
	mu.Lock()
	hasClickAt := trayClickCbs[trayID] != nil
	mu.Unlock()

	if !hasClickAt {
		if len(cfg.Menu) > 0 {
			si.Send(sel("setMenu:"), buildMenu("", cfg.Menu, trayID))
		}
		return
	}

	if len(cfg.Menu) > 0 {
		menu := buildMenu("", cfg.Menu, trayID).Send(sel("retain"))
		mu.Lock()
		old := trayMenus[trayID]
		trayMenus[trayID] = menu
		mu.Unlock()
		if old != 0 {
			old.Send(sel("release"))
		}
	} else if existing := si.Send(sel("menu")); existing != 0 {
		// Preserve a menu attached by an earlier SetSystemTray without OnClickAt.
		retained := existing.Send(sel("retain"))
		mu.Lock()
		old := trayMenus[trayID]
		trayMenus[trayID] = retained
		mu.Unlock()
		if old != 0 {
			old.Send(sel("release"))
		}
	}
	// Detach automatic menu so left-click triggers trayButtonClicked:.
	si.Send(sel("setMenu:"), objc.ID(0))
	if button != 0 {
		button.Send(sel("setTarget:"), menuTarget())
		button.Send(sel("setAction:"), sel("trayButtonClicked:"))
		button.Send(sel("setTag:"), trayID)
		button.Send(sel("sendActionOn:"), uint(eventMaskLeftMouseUp|eventMaskRightMouseUp))
	}
}

func trayButtonClicked(_ objc.ID, _ objc.SEL, sender objc.ID) {
	trayID := objc.Send[int](sender, sel("tag"))
	if trayID == 0 {
		return
	}
	mu.Lock()
	cb := trayClickCbs[trayID]
	si := trays[trayID]
	menu := trayMenus[trayID]
	if si != 0 {
		si.Send(sel("retain"))
	}
	if menu != 0 {
		menu.Send(sel("retain"))
	}
	mu.Unlock()
	defer func() {
		if menu != 0 {
			menu.Send(sel("release"))
		}
		if si != 0 {
			si.Send(sel("release"))
		}
	}()

	btn := gui.MouseLeft
	if ev := nsApp().Send(sel("currentEvent")); ev != 0 {
		evType := objc.Send[uint](ev, sel("type"))
		modFlags := objc.Send[uint](ev, sel("modifierFlags"))
		btn = classifyTrayClickButton(evType, modFlags)
	}
	if btn == gui.MouseRight && menu != 0 && si != 0 {
		si.Send(sel("popUpStatusItemMenu:"), menu)
		return
	}
	if cb == nil {
		return
	}
	x, y, ok := trayButtonScreenPos(sender)
	cb(gui.TrayClickEvent{
		X:      x,
		Y:      y,
		HasPos: ok,
		Button: btn,
	})
}
