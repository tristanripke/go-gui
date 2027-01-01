//go:build windows

package sni

import (
	"testing"

	"github.com/go-gui-org/go-gui/gui"
)

func TestTrayFireTrayClickOnClickAtAndFallback(t *testing.T) {
	var gotEvents []gui.TrayClickEvent
	var gotActions []string

	tr := &Tray{
		entries: map[int]*entry{
			1: {
				id: 1,
				actionCb: func(id string) {
					gotActions = append(gotActions, id)
				},
				clickAtCb: func(ev gui.TrayClickEvent) {
					gotEvents = append(gotEvents, ev)
				},
			},
			2: {
				id: 2,
				actionCb: func(id string) {
					gotActions = append(gotActions, id)
				},
			},
		},
	}

	// Negative coordinates from a monitor left/above primary must survive int16 sign extension.
	tr.fireTrayClick(1, ninSelect, -120, 48)
	tr.fireTrayClick(1, ninKeySelect, 1900, 1060)

	if len(gotActions) != 0 {
		t.Fatalf("expected OnClickAt to suppress legacy OnAction(\"\"), got %v", gotActions)
	}
	if len(gotEvents) != 2 {
		t.Fatalf("expected 2 click events, got %d", len(gotEvents))
	}
	if gotEvents[0] != (gui.TrayClickEvent{X: -120, Y: 48, HasPos: true, Button: gui.MouseLeft}) {
		t.Fatalf("event[0] = %+v, want (-120, 48, HasPos:true, MouseLeft)", gotEvents[0])
	}
	if gotEvents[1] != (gui.TrayClickEvent{X: 1900, Y: 1060, HasPos: true, Button: gui.MouseInvalid}) {
		t.Fatalf("event[1] = %+v, want (1900, 1060, HasPos:true, MouseInvalid)", gotEvents[1])
	}

	// Entry 2 has no OnClickAt: must fall back to OnAction("").
	tr.fireTrayClick(2, ninSelect, 50, 60)
	if len(gotActions) != 1 || gotActions[0] != "" {
		t.Fatalf("expected fallback OnAction(\"\"), got %v", gotActions)
	}
}
