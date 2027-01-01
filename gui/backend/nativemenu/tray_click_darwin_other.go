//go:build darwin && !arm64 && !ios

package nativemenu

import "github.com/ebitengine/purego/objc"

func trayButtonScreenPos(_ objc.ID) (float32, float32, bool) {
	return 0, 0, false
}
