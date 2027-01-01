//go:build windows

package windialog

import "testing"

func TestResolveOwner(t *testing.T) {
	origVisible := isWindowVisibleFn
	origIconic := isIconicFn
	origEnabled := isWindowEnabledFn
	t.Cleanup(func() {
		isWindowVisibleFn = origVisible
		isIconicFn = origIconic
		isWindowEnabledFn = origEnabled
	})

	if got := ResolveOwner(0); got != 0 {
		t.Fatalf("ResolveOwner(0) = %#x, want 0", got)
	}

	const hwnd = uintptr(0x12345)
	cases := []struct {
		name    string
		visible bool
		iconic  bool
		enabled bool
		want    uintptr
	}{
		{name: "visible_restored_enabled", visible: true, iconic: false, enabled: true, want: hwnd},
		{name: "hidden", visible: false, iconic: false, enabled: true, want: 0},
		{name: "minimized", visible: true, iconic: true, enabled: true, want: 0},
		{name: "disabled", visible: true, iconic: false, enabled: false, want: 0},
		{name: "hidden_minimized_disabled", visible: false, iconic: true, enabled: false, want: 0},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			isWindowVisibleFn = func(uintptr) bool { return tc.visible }
			isIconicFn = func(uintptr) bool { return tc.iconic }
			isWindowEnabledFn = func(uintptr) bool { return tc.enabled }
			if got := ResolveOwner(hwnd); got != tc.want {
				t.Fatalf("ResolveOwner(%#x) = %#x, want %#x", hwnd, got, tc.want)
			}
		})
	}
}

func TestResolveOwnerInvalidRealHWND(t *testing.T) {
	if got := ResolveOwner(0xDEADBEEF); got != 0 {
		t.Fatalf("ResolveOwner(invalid hwnd) = %#x, want 0", got)
	}
}
