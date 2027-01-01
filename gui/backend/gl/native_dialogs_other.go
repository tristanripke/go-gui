//go:build !windows && !js && !darwin && !android

package gl

import "github.com/go-gui-org/go-gui/gui/backend/internal/nativehost"

func (n *nativePlatform) dialogs() nativehost.WindowDialogs {
	return nativehost.NewWindowDialogs(0)
}
