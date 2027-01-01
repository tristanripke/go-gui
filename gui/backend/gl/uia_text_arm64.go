//go:build windows && !js && arm64

package gl

import (
	"math"
	"syscall"
)

var uiaRangeFromPointCallback uintptr //nolint:unused // read by uia_arm64.s

func uiaRangeFromPointThunk()             //nolint:unused // address taken in uia_arm64.s
func uiaRangeFromPointThunkAddr() uintptr // implemented in uia_arm64.s

// On Windows ARM64, UiaPoint (two doubles) is an HFA in D0/D1 with
// this in X0 and pRetVal in X1. uiaRangeFromPointThunk moves those
// into X0..X3 before branching to uiaRangeFromPointCallback.
func makeRangeFromPointMethod(alive func(this uintptr) (*uiaElement, uintptr)) uintptr {
	uiaRangeFromPointCallback = syscall.NewCallback(func(this, xbits, ybits, pp uintptr) uintptr {
		if pp == 0 {
			return ePointer
		}
		*(*uintptr)(ptrFromLParam(pp)) = 0
		e, hr := alive(this)
		if e == nil {
			return hr
		}
		return uiaRangeFromPointXY(e, math.Float64frombits(uint64(xbits)), math.Float64frombits(uint64(ybits)), pp)
	})
	return uiaRangeFromPointThunkAddr()
}
