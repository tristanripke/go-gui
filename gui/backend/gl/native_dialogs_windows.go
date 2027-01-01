//go:build windows && !js

package gl

import "github.com/go-gui-org/go-gui/gui/backend/internal/nativehost"

func (n *nativePlatform) ownerHWND() uintptr {
	if n == nil || n.b == nil {
		return 0
	}
	return n.b.plat.hwnd
}

func (n *nativePlatform) dialogs() nativehost.WindowDialogs {
	return nativehost.NewWindowDialogs(n.ownerHWND())
}
