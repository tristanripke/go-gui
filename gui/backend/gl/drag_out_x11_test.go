//go:build linux && !js && !android

package gl

import (
	"testing"

	"github.com/jezek/xgb/xproto"
)

func TestX11EventTimestampTracking(t *testing.T) {
	var p platformState
	if got := p.eventTimestamp(); got != xproto.TimeCurrentTime {
		t.Fatalf("initial eventTimestamp() = %d, want CurrentTime(0)", got)
	}
	p.recordEventTime(123456)
	if got := p.eventTimestamp(); got != 123456 {
		t.Fatalf("eventTimestamp() = %d, want 123456", got)
	}
	// CurrentTime(0) must never clobber a real server timestamp.
	p.recordEventTime(xproto.TimeCurrentTime)
	if got := p.eventTimestamp(); got != 123456 {
		t.Fatalf("after CurrentTime, eventTimestamp() = %d, want 123456", got)
	}
	p.recordEventTime(234567)
	if got := p.eventTimestamp(); got != 234567 {
		t.Fatalf("eventTimestamp() = %d, want 234567", got)
	}
}

func TestXdndOutShouldEndOnRelease(t *testing.T) {
	cases := []struct {
		name     string
		dragBtn  byte
		released byte
		want     bool
	}{
		{"left ends left drag", 1, 1, true},
		{"right ignored during left drag", 1, 3, false},
		{"scroll up ignored", 1, 4, false},
		{"scroll down ignored", 1, 5, false},
		{"scroll left ignored", 1, 6, false},
		{"scroll right ignored", 1, 7, false},
		{"extra button 8 ignored", 1, 8, false},
		{"unknown drag button ends on left", 0, 1, true},
		{"unknown drag button ends on middle", 0, 2, true},
		{"unknown drag button ends on right", 0, 3, true},
		{"unknown drag button ignores scroll 4", 0, 4, false},
		{"unknown drag button ignores scroll 7", 0, 7, false},
	}
	for _, tc := range cases {
		if got := xdndOutShouldEndOnRelease(tc.dragBtn, tc.released); got != tc.want {
			t.Errorf("%s: xdndOutShouldEndOnRelease(%d, %d) = %v, want %v",
				tc.name, tc.dragBtn, tc.released, got, tc.want)
		}
	}
}

func TestX11DragOutIgnoresScrollWheelRelease(t *testing.T) {
	b := newOcclusionTestBackend(t, 7)
	b.plat.xdndOut.active = true
	b.plat.xdndOut.button = 1
	b.plat.xdndOut.payload = "file:///tmp/a.txt\r\n"

	for _, btn := range []xproto.Button{4, 5, 6, 7, 8, 9} {
		b.handleXEvent(xproto.ButtonReleaseEvent{Detail: btn, Time: 9001})
		if !b.plat.xdndOut.active {
			t.Fatalf("ButtonRelease for button %d prematurely ended Xdnd drag", btn)
		}
	}
	if b.plat.eventTimestamp() != 9001 {
		t.Fatalf("eventTimestamp = %d, want 9001", b.plat.eventTimestamp())
	}
}

func TestXdndOutVersionGatingAndCancel(t *testing.T) {
	if v, ok := xdndNegotiateVersion(0); ok || v != 0 {
		t.Fatalf("xdndNegotiateVersion(0) = (%d, %v), want (0, false)", v, ok)
	}
	if v, ok := xdndNegotiateVersion(3); !ok || v != 3 {
		t.Fatalf("xdndNegotiateVersion(3) = (%d, %v), want (3, true)", v, ok)
	}
	if v, ok := xdndNegotiateVersion(7); !ok || v != 5 {
		t.Fatalf("xdndNegotiateVersion(7) = (%d, %v), want (5, true)", v, ok)
	}

	b := newOcclusionTestBackend(t, 7)
	b.plat.window = 100
	b.plat.xdndOut.active = true
	b.plat.xdndOut.payload = "file:///tmp/a.txt\r\n"
	b.plat.xdndOut.atoms = xdndOutAtoms{
		enter:      1,
		position:   2,
		status:     3,
		leave:      4,
		drop:       5,
		finished:   6,
		actionCopy: 7,
		uriList:    8,
	}

	type msgRec struct {
		target xproto.Window
		dst    xproto.Window
		typ    xproto.Atom
		d      [5]uint32
	}
	var msgs []msgRec
	b.plat.xdndOut.sendMsgHook = func(target, dst xproto.Window, typ xproto.Atom, d0, d1, d2, d3, d4 uint32) {
		msgs = append(msgs, msgRec{target: target, dst: dst, typ: typ, d: [5]uint32{d0, d1, d2, d3, d4}})
	}

	// Entering target 200 via proxy 201 at negotiated version 4 sends XdndEnter(v4) + initial XdndPosition
	// with ClientMessageEvent.Window=200 delivered to proxy 201.
	b.updateXdndOutTarget(200, 201, 4, 10, 20)
	if len(msgs) != 2 || msgs[0].target != 200 || msgs[0].dst != 201 || msgs[0].typ != 1 || msgs[0].d[1] != 4<<24 ||
		msgs[1].target != 200 || msgs[1].dst != 201 || msgs[1].typ != 2 {
		t.Fatalf("after enter msgs = %+v, want Enter(v4) + Position for target 200 via proxy 201", msgs)
	}

	// Motion while awaiting XdndStatus must coalesce without flooding XdndPosition.
	b.updateXdndOutTarget(200, 201, 4, 30, 40)
	b.updateXdndOutTarget(200, 201, 4, 50, 60)
	if len(msgs) != 2 {
		t.Fatalf("expected XdndPosition gated on XdndStatus; got %d msgs", len(msgs))
	}

	// Receiving XdndStatus from target 200 flushes the coalesced position (50, 60) to proxy 201.
	statusEv := xproto.ClientMessageEvent{
		Format: 32,
		Type:   3,
		Data:   xproto.ClientMessageDataUnionData32New([]uint32{200, 1, 0, 0, 7}),
	}
	if !b.handleXdndOutClientMessage(statusEv) {
		t.Fatal("handleXdndOutClientMessage did not consume XdndStatus")
	}
	if !b.plat.xdndOut.accepted {
		t.Fatal("expected accepted=true after XdndStatus")
	}
	wantPos := (uint32(50) << 16) | uint32(60)
	if len(msgs) != 3 || msgs[2].typ != 2 || msgs[2].target != 200 || msgs[2].dst != 201 || msgs[2].d[2] != wantPos {
		t.Fatalf("after XdndStatus msgs = %+v, want flushed Position(50,60) for target 200 via 201", msgs)
	}

	// Cancelling via cancelXdndOutSelection must send XdndLeave for target 200 to proxy 201 and clear state.
	b.cancelXdndOutSelection()
	if b.plat.xdndOut.active || b.plat.xdndOut.payload != "" {
		t.Fatalf("drag still active after cancel: %+v", b.plat.xdndOut)
	}
	if len(msgs) != 4 || msgs[3].typ != 4 || msgs[3].target != 200 || msgs[3].dst != 201 {
		t.Fatalf("cancel did not send XdndLeave for 200 to proxy 201: msgs=%+v", msgs)
	}

	// Escape key during active drag cancels it and sends XdndLeave.
	b.plat.xdndOut.active = true
	b.plat.xdndOut.target = 300
	b.plat.xdndOut.msgTarget = 300
	b.plat.minKeycode = 9
	b.plat.keymap = &xproto.GetKeyboardMappingReply{
		KeysymsPerKeycode: 1,
		Keysyms:           []xproto.Keysym{0xff1b},
	}
	b.handleXEvent(xproto.KeyPressEvent{Detail: 9, Time: 9999})
	if b.plat.xdndOut.active {
		t.Fatal("Escape KeyPress did not cancel active Xdnd drag")
	}
	if len(msgs) != 5 || msgs[4].typ != 4 || msgs[4].target != 300 || msgs[4].dst != 300 {
		t.Fatalf("Escape cancel did not send XdndLeave to 300: msgs=%+v", msgs)
	}
}
