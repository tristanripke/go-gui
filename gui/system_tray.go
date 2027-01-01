package gui

// TrayClickEvent carries details of a click or activation on a system
// tray icon.
// exportaudit:keep — public callback parameter of SystemTrayCfg.OnClickAt
type TrayClickEvent struct {
	// X and Y are the screen coordinates of the click or tray icon
	// anchor, in the same desktop coordinate space as Window.Position.
	// Valid only when HasPos is true.
	X, Y float32
	// HasPos reports whether the platform supplied screen coordinates.
	// Some tray hosts (for example, Linux StatusNotifier hosts that
	// pass 0,0) omit coordinates and leave HasPos false.
	HasPos bool
	// Button identifies the mouse button that triggered the click
	// (MouseLeft, MouseMiddle, MouseRight), or MouseInvalid for
	// keyboard activation (such as Win32 NIN_KEYSELECT).
	Button MouseButton
}

// SystemTrayCfg configures a system tray icon and menu.
type SystemTrayCfg struct {
	// OnAction handles tray menu item clicks (and on Windows, default
	// icon activation with id "" when OnClickAt is nil).
	OnAction func(id string)
	// OnClickAt handles direct clicks or activations on the tray icon
	// with desktop coordinates when the platform reports them. When
	// set, tray icon activation invokes OnClickAt instead of
	// OnAction(""), while menu item clicks still invoke OnAction.
	OnClickAt func(TrayClickEvent)
	Tooltip   string
	IconPNG   []byte // PNG icon data
	Menu      []NativeMenuItemCfg
}

// SystemTrayHandle identifies an active system tray entry.
type SystemTrayHandle struct{ id int }
