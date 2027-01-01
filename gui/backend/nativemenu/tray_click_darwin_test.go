//go:build darwin && !ios

package nativemenu

import (
	"testing"

	"github.com/go-gui-org/go-gui/gui"
)

func TestClassifyTrayClickButton(t *testing.T) {
	cases := []struct {
		name     string
		evType   uint
		modFlags uint
		want     gui.MouseButton
	}{
		{name: "left_up", evType: eventTypeLeftMouseUp, want: gui.MouseLeft},
		{name: "right_up", evType: eventTypeRightMouseUp, want: gui.MouseRight},
		{name: "right_down", evType: eventTypeRightMouseDown, want: gui.MouseRight},
		{name: "ctrl_left_up", evType: eventTypeLeftMouseUp, modFlags: modifierFlagControl, want: gui.MouseRight},
		{name: "unknown", evType: 0, want: gui.MouseLeft},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := classifyTrayClickButton(tc.evType, tc.modFlags); got != tc.want {
				t.Fatalf("classifyTrayClickButton(%d, %#x) = %v, want %v", tc.evType, tc.modFlags, got, tc.want)
			}
		})
	}
}
