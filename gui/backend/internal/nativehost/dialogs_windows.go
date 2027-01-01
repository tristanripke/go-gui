//go:build windows

package nativehost

import (
	"github.com/go-gui-org/go-gui/gui"
	"github.com/go-gui-org/go-gui/gui/backend/internal/windialog"
)

// WindowDialogs dispatches native file dialogs and alert boxes owned by a
// specific backend window handle when supported by the host OS.
type WindowDialogs struct {
	owner uintptr
}

// NewWindowDialogs returns a dialog dispatcher bound to owner.
func NewWindowDialogs(owner uintptr) WindowDialogs {
	return WindowDialogs{owner: owner}
}

// ShowOpenDialog opens a file-open dialog parented to the window when valid.
func (d WindowDialogs) ShowOpenDialog(title, startDir string, extensions []string, allowMultiple bool) gui.PlatformDialogResult {
	return windialog.ShowOpenDialog(d.owner, title, startDir, extensions, allowMultiple)
}

// ShowSaveDialog opens a file-save dialog parented to the window when valid.
func (d WindowDialogs) ShowSaveDialog(title, startDir, defaultName, defaultExt string, extensions []string, confirmOverwrite bool) gui.PlatformDialogResult {
	return windialog.ShowSaveDialog(d.owner, title, startDir, defaultName, defaultExt, extensions, confirmOverwrite)
}

// ShowFolderDialog opens a folder picker parented to the window when valid.
func (d WindowDialogs) ShowFolderDialog(title, startDir string) gui.PlatformDialogResult {
	return windialog.ShowFolderDialog(d.owner, title, startDir)
}

// ShowMessageDialog opens a message box parented to the window when valid.
func (d WindowDialogs) ShowMessageDialog(title, body string, level gui.NativeAlertLevel) gui.NativeAlertResult {
	return windialog.ShowMessageDialog(d.owner, title, body, level)
}

// ShowConfirmDialog opens an OK/Cancel message box parented to the window when valid.
func (d WindowDialogs) ShowConfirmDialog(title, body string, level gui.NativeAlertLevel) gui.NativeAlertResult {
	return windialog.ShowConfirmDialog(d.owner, title, body, level)
}

// ShowSaveDiscardDialog opens a Save/Discard/Cancel message box parented to the window when valid.
func (d WindowDialogs) ShowSaveDiscardDialog(title, body string, level gui.NativeAlertLevel) gui.NativeAlertResult {
	return windialog.ShowSaveDiscardDialog(d.owner, title, body, level)
}
