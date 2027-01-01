//go:build linux && !js && !android

package gl

import (
	"encoding/binary"
	"testing"

	"github.com/jezek/xgb/xproto"
)

func TestXdndEnterPositionLeaveState(t *testing.T) {
	b := &Backend{}
	b.plat.xdnd.atoms = x11XdndAtoms{
		enter:     100,
		position:  101,
		leave:     102,
		drop:      103,
		selection: 104,
		uriList:   200,
	}

	// XdndEnter with version 5 and text/uri-list in slot 3.
	enterEv := xproto.ClientMessageEvent{
		Format: 32,
		Type:   100,
		Data: xproto.ClientMessageDataUnionData32New([]uint32{
			42,      // source window
			5 << 24, // version 5, <=3 types
			199,     // other type
			200,     // text/uri-list
			0,
		}),
	}
	if !b.handleXdndClientMessage(enterEv) {
		t.Fatal("expected XdndEnter to be handled")
	}
	if b.plat.xdnd.source != 42 || b.plat.xdnd.version != 5 || !b.plat.xdnd.hasURIList {
		t.Fatalf("unexpected xdnd state after enter: %+v", b.plat.xdnd)
	}

	// XdndPosition packs (x<<16)|y in Data32[2].
	posEv := xproto.ClientMessageEvent{
		Format: 32,
		Type:   101,
		Data: xproto.ClientMessageDataUnionData32New([]uint32{
			42,
			0,
			(uint32(320) << 16) | uint32(140),
			0,
			0,
		}),
	}
	if !b.handleXdndClientMessage(posEv) {
		t.Fatal("expected XdndPosition to be handled")
	}
	if b.plat.xdnd.dropRootX != 320 || b.plat.xdnd.dropRootY != 140 {
		t.Fatalf("drop coords = (%d, %d), want (320, 140)",
			b.plat.xdnd.dropRootX, b.plat.xdnd.dropRootY)
	}

	// XdndLeave from an unrelated source must not clear the active drag.
	otherLeave := xproto.ClientMessageEvent{
		Format: 32,
		Type:   102,
		Data:   xproto.ClientMessageDataUnionData32New([]uint32{99, 0, 0, 0, 0}),
	}
	if !b.handleXdndClientMessage(otherLeave) {
		t.Fatal("expected XdndLeave to be handled")
	}
	if b.plat.xdnd.source != 42 {
		t.Fatalf("unrelated XdndLeave cleared active source: %+v", b.plat.xdnd)
	}

	// XdndLeave clears all active drag state including drop coordinates.
	leaveEv := xproto.ClientMessageEvent{
		Format: 32,
		Type:   102,
		Data:   xproto.ClientMessageDataUnionData32New([]uint32{42, 0, 0, 0, 0}),
	}
	if !b.handleXdndClientMessage(leaveEv) {
		t.Fatal("expected XdndLeave to be handled")
	}
	if b.plat.xdnd.source != 0 || b.plat.xdnd.hasURIList ||
		b.plat.xdnd.dropRootX != 0 || b.plat.xdnd.dropRootY != 0 ||
		b.plat.xdnd.dropPending {
		t.Fatalf("expected xdnd state cleared after leave: %+v", b.plat.xdnd)
	}
}

func TestXdndFailedSelectionNotifyClearsState(t *testing.T) {
	b := &Backend{}
	b.plat.xdnd.atoms = x11XdndAtoms{selection: 104}
	b.plat.xdnd.source = 42
	b.plat.xdnd.version = 5
	b.plat.xdnd.hasURIList = true
	b.plat.xdnd.dropPending = true
	b.plat.xdnd.dropRootX = 500
	b.plat.xdnd.dropRootY = 600

	b.handleXdndSelectionNotify(xproto.SelectionNotifyEvent{
		Selection: 104,
		Property:  0,
	})
	if b.plat.xdnd.source != 0 || b.plat.xdnd.version != 0 ||
		b.plat.xdnd.hasURIList || b.plat.xdnd.dropPending ||
		b.plat.xdnd.dropRootX != 0 || b.plat.xdnd.dropRootY != 0 {
		t.Fatalf("expected xdnd state cleared on failed SelectionNotify: %+v", b.plat.xdnd)
	}
}

func TestXdndUnsolicitedSelectionNotifyPreservesHoverState(t *testing.T) {
	b := &Backend{}
	b.plat.window = 77
	b.plat.xdnd.atoms = x11XdndAtoms{selection: 104, prop: 105}
	b.plat.xdnd.source = 42
	b.plat.xdnd.version = 5
	b.plat.xdnd.hasURIList = true
	b.plat.xdnd.dropPending = false
	b.plat.xdnd.dropRootX = 120
	b.plat.xdnd.dropRootY = 240

	// Late or unsolicited SelectionNotify while hovering (not dropped) must not wipe active drag state.
	b.handleXdndSelectionNotify(xproto.SelectionNotifyEvent{
		Requestor: 77,
		Selection: 104,
		Property:  105,
	})
	if b.plat.xdnd.source != 42 || b.plat.xdnd.version != 5 || !b.plat.xdnd.hasURIList ||
		b.plat.xdnd.dropRootX != 120 || b.plat.xdnd.dropRootY != 240 {
		t.Fatalf("unsolicited SelectionNotify mutated active hover state: %+v", b.plat.xdnd)
	}

	// Wrong Requestor window must also be ignored even when dropPending is true.
	b.plat.xdnd.dropPending = true
	b.handleXdndSelectionNotify(xproto.SelectionNotifyEvent{
		Requestor: 999,
		Selection: 104,
		Property:  105,
	})
	if !b.plat.xdnd.dropPending || b.plat.xdnd.source != 42 {
		t.Fatalf("SelectionNotify for wrong Requestor mutated pending drop: %+v", b.plat.xdnd)
	}
}

func TestXdndDropLocalXYNoInt16Overflow(t *testing.T) {
	b := &Backend{}
	b.plat.lastRootX = -20000
	b.plat.lastRootY = 20000

	x, y := b.xdndDropLocalXY(20000, -20000)
	if x != 40000 || y != -40000 {
		t.Fatalf("xdndDropLocalXY = (%d, %d), want (40000, -40000)", x, y)
	}

	// Negative packed coordinates unpack cleanly as signed int16.
	negX, negY := int16(-120), int16(-45)
	packed := (uint32(uint16(negX)) << 16) | uint32(uint16(negY))
	rx, ry := unpackXdndRootCoords(packed)
	if rx != -120 || ry != -45 {
		t.Fatalf("unpackXdndRootCoords = (%d, %d), want (-120, -45)", rx, ry)
	}
}

func TestAtomListContains(t *testing.T) {
	buf := make([]byte, 12)
	binary.LittleEndian.PutUint32(buf[0:4], 10)
	binary.LittleEndian.PutUint32(buf[4:8], 200)
	binary.LittleEndian.PutUint32(buf[8:12], 30)
	if !atomListContains(buf, 200) {
		t.Fatal("expected atom 200 to be found")
	}
	if atomListContains(buf, 999) {
		t.Fatal("did not expect atom 999 to be found")
	}
}
