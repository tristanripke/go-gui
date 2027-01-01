//go:build windows

// Package filedialog provides native file dialog support for Windows.
package filedialog

import (
	"github.com/go-gui-org/go-gui/gui"
	"github.com/go-gui-org/go-gui/gui/backend/internal/windialog"
)

// ShowOpenDialog shows a Win32 file-open dialog.
func ShowOpenDialog(title, startDir string, extensions []string,
	allowMultiple bool) gui.PlatformDialogResult {
	return windialog.ShowOpenDialog(0, title, startDir, extensions, allowMultiple)
}

// ShowSaveDialog shows a Win32 file-save dialog.
func ShowSaveDialog(title, startDir, defaultName, defaultExt string,
	extensions []string,
	confirmOverwrite bool) gui.PlatformDialogResult {
	return windialog.ShowSaveDialog(0, title, startDir, defaultName, defaultExt, extensions, confirmOverwrite)
}

// ShowFolderDialog shows a Win32 folder picker.
func ShowFolderDialog(title, startDir string) gui.PlatformDialogResult {
	return windialog.ShowFolderDialog(0, title, startDir)
}

// ShowMessageDialog shows a Win32 message box. Windows writes the buttons
// of every message box in its own language, not in the app's.
func ShowMessageDialog(title, body string,
	level gui.NativeAlertLevel) gui.NativeAlertResult {
	return windialog.ShowMessageDialog(0, title, body, level)
}

// ShowConfirmDialog shows a Win32 OK/Cancel message box.
func ShowConfirmDialog(title, body string,
	level gui.NativeAlertLevel) gui.NativeAlertResult {
	return windialog.ShowConfirmDialog(0, title, body, level)
}

// ShowSaveDiscardDialog shows a Save/Discard/Cancel dialog via
// MessageBoxW with MB_YESNOCANCEL. Maps: Yes→Save, No→Discard,
// Cancel→Cancel.
func ShowSaveDiscardDialog(title, body string,
	level gui.NativeAlertLevel) gui.NativeAlertResult {
	return windialog.ShowSaveDiscardDialog(0, title, body, level)
}

func buildFilter(extensions []string) *uint16 {
	return windialog.BuildFilter(extensions)
}
