//go:build !windows

package nativehost

import (
	"github.com/go-gui-org/go-gui/gui"
	"github.com/go-gui-org/go-gui/gui/backend/filedialog"
)

// WindowDialogs dispatches native file dialogs and alert boxes owned by a
// specific backend window handle when supported by the host OS.
type WindowDialogs struct{}

// NewWindowDialogs returns a dialog dispatcher bound to owner.
func NewWindowDialogs(_ uintptr) WindowDialogs {
	return WindowDialogs{}
}

// ShowOpenDialog forwards to filedialog.ShowOpenDialog.
func (WindowDialogs) ShowOpenDialog(title, startDir string, extensions []string, allowMultiple bool) gui.PlatformDialogResult {
	return filedialog.ShowOpenDialog(title, startDir, extensions, allowMultiple)
}

// ShowSaveDialog forwards to filedialog.ShowSaveDialog.
func (WindowDialogs) ShowSaveDialog(title, startDir, defaultName, defaultExt string, extensions []string, confirmOverwrite bool) gui.PlatformDialogResult {
	return filedialog.ShowSaveDialog(title, startDir, defaultName, defaultExt, extensions, confirmOverwrite)
}

// ShowFolderDialog forwards to filedialog.ShowFolderDialog.
func (WindowDialogs) ShowFolderDialog(title, startDir string) gui.PlatformDialogResult {
	return filedialog.ShowFolderDialog(title, startDir)
}

// ShowMessageDialog forwards to filedialog.ShowMessageDialog.
func (WindowDialogs) ShowMessageDialog(title, body string, level gui.NativeAlertLevel) gui.NativeAlertResult {
	return filedialog.ShowMessageDialog(title, body, level)
}

// ShowConfirmDialog forwards to filedialog.ShowConfirmDialog.
func (WindowDialogs) ShowConfirmDialog(title, body string, level gui.NativeAlertLevel) gui.NativeAlertResult {
	return filedialog.ShowConfirmDialog(title, body, level)
}

// ShowSaveDiscardDialog forwards to filedialog.ShowSaveDiscardDialog.
func (WindowDialogs) ShowSaveDiscardDialog(title, body string, level gui.NativeAlertLevel) gui.NativeAlertResult {
	return filedialog.ShowSaveDiscardDialog(title, body, level)
}
