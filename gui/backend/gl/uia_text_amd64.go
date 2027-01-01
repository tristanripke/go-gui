//go:build windows && !js && amd64

package gl

import "syscall"

// On Windows x64, UiaPoint (16 bytes) is passed by pointer in RDX:
// RCX = this, RDX = *uiaPoint, R8 = **ITextRangeProvider.
func makeRangeFromPointMethod(alive func(this uintptr) (*uiaElement, uintptr)) uintptr {
	return syscall.NewCallback(func(this, ptPtr, pp uintptr) uintptr {
		if pp == 0 {
			return ePointer
		}
		*(*uintptr)(ptrFromLParam(pp)) = 0
		e, hr := alive(this)
		if e == nil {
			return hr
		}
		if ptPtr == 0 {
			return eInvalidArg
		}
		pt := *(*uiaPoint)(ptrFromLParam(ptPtr))
		return uiaRangeFromPointXY(e, pt.x, pt.y, pp)
	})
}
