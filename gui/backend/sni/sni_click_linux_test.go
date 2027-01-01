//go:build linux

package sni

import (
	"testing"

	"github.com/go-gui-org/go-gui/gui"
)

func TestSNIActivateDeliversCoordinates(t *testing.T) {
	var got []gui.TrayClickEvent
	tr := &Tray{
		entries: map[int]*entry{
			1: {
				id: 1,
				clickAtCb: func(ev gui.TrayClickEvent) {
					got = append(got, ev)
				},
			},
		},
	}
	h := &sniHandler{tray: tr, entryID: 1}
	_ = h.Activate(1820, 18)
	_ = h.SecondaryActivate(1820, 18)
	_ = h.Activate(0, 0)

	if len(got) != 3 {
		t.Fatalf("expected 3 events, got %d", len(got))
	}
	if got[0] != (gui.TrayClickEvent{X: 1820, Y: 18, HasPos: true, Button: gui.MouseLeft}) {
		t.Fatalf("got[0] = %+v", got[0])
	}
	if got[1] != (gui.TrayClickEvent{X: 1820, Y: 18, HasPos: true, Button: gui.MouseMiddle}) {
		t.Fatalf("got[1] = %+v", got[1])
	}
	if got[2] != (gui.TrayClickEvent{X: 0, Y: 0, HasPos: false, Button: gui.MouseLeft}) {
		t.Fatalf("got[2] = %+v", got[2])
	}
}
