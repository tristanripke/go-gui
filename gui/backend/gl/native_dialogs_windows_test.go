//go:build windows && !js

package gl

import "testing"

func TestNativePlatformOwnerHWND(t *testing.T) {
	var nilNP *nativePlatform
	if got := nilNP.ownerHWND(); got != 0 {
		t.Fatalf("nil nativePlatform ownerHWND = %#x, want 0", got)
	}
	emptyNP := &nativePlatform{}
	if got := emptyNP.ownerHWND(); got != 0 {
		t.Fatalf("nil backend ownerHWND = %#x, want 0", got)
	}
	b := &Backend{}
	b.plat.hwnd = 0x12345
	np := &nativePlatform{b: b}
	if got := np.ownerHWND(); got != 0x12345 {
		t.Fatalf("ownerHWND = %#x, want 0x12345", got)
	}
}
