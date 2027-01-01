//go:build linux && !js && !android

package gl

import (
	"encoding/binary"
	"errors"
	"fmt"

	"github.com/jezek/xgb/xproto"
)

// Linux X11 Xdnd v5 file drag-out (and Wayland dispatch entry point).
//
// When running on Wayland, StartFileDrag delegates to wlSeat.startFileDrag.
// On X11, it claims XdndSelection, grabs pointer motion and button
// release, tracks the topmost XdndAware window under the pointer with
// XdndEnter / XdndPosition / XdndLeave / XdndDrop client messages, and
// serves text/uri-list in SelectionRequest.

const xdndOutVersion = 5

type xdndOutAtoms struct {
	selection  xproto.Atom
	aware      xproto.Atom
	proxy      xproto.Atom
	enter      xproto.Atom
	position   xproto.Atom
	status     xproto.Atom
	leave      xproto.Atom
	drop       xproto.Atom
	finished   xproto.Atom
	actionCopy xproto.Atom
	uriList    xproto.Atom
}

type xdndOutState struct {
	atoms          xdndOutAtoms
	active         bool
	button         byte
	payload        string
	target         xproto.Window
	msgTarget      xproto.Window
	targetVer      uint32
	accepted       bool
	awaitingStatus bool
	pendingPos     bool
	pendingRootX   int16
	pendingRootY   int16
	// sendMsgHook overrides sendXdndOutClientMessage in unit tests.
	sendMsgHook func(target, dst xproto.Window, typ xproto.Atom, d0, d1, d2, d3, d4 uint32)
}

// xdndNegotiateVersion returns min(xdndOutVersion, targetVer), or (0, false)
// when the target advertises an invalid version (0).
func xdndNegotiateVersion(targetVer uint32) (uint32, bool) {
	if targetVer == 0 {
		return 0, false
	}
	return min(uint32(xdndOutVersion), targetVer), true
}

// recordEventTime stores the latest non-zero X11 server timestamp from
// input events so SetSelectionOwner, GrabPointer, and Xdnd messages can
// pass a real timestamp instead of CurrentTime (0).
func (p *platformState) recordEventTime(t xproto.Timestamp) {
	if t != xproto.TimeCurrentTime {
		p.lastEventTime = t
	}
}

// eventTimestamp returns the last seen X11 server timestamp, falling
// back to TimeCurrentTime only when no input event has arrived yet.
func (p *platformState) eventTimestamp() xproto.Timestamp {
	if p.lastEventTime != 0 {
		return p.lastEventTime
	}
	return xproto.TimeCurrentTime
}

// xdndOutShouldEndOnRelease reports whether releasing the given X11
// button should finish the active Xdnd drag. Scroll wheel buttons (4-7)
// and extra buttons (8+) never end a drag; only the dragged primary
// mouse button (1-3) does.
func xdndOutShouldEndOnRelease(dragButton, released byte) bool {
	if released < 1 || released > 3 {
		return false
	}
	if dragButton >= 1 && dragButton <= 3 {
		return released == dragButton
	}
	return true
}

// StartFileDrag implements gui's optional nativeFileDrag hook on Linux
// (both Wayland and X11).
func (n *nativePlatform) StartFileDrag(paths []string) error {
	if n.b == nil {
		return errors.New("gl: StartFileDrag requires an active window")
	}
	if ww := n.b.plat.wl; ww != nil {
		return ww.startFileDrag(paths)
	}
	return n.b.startX11FileDrag(paths)
}

func (p *platformState) ensureXdndOutAtoms() bool {
	a := &p.xdndOut.atoms
	if a.selection != 0 {
		return true
	}
	if p.conn == nil {
		return false
	}
	a.selection = internAtom(p.conn, "XdndSelection")
	a.aware = internAtom(p.conn, "XdndAware")
	a.proxy = internAtom(p.conn, "XdndProxy")
	a.enter = internAtom(p.conn, "XdndEnter")
	a.position = internAtom(p.conn, "XdndPosition")
	a.status = internAtom(p.conn, "XdndStatus")
	a.leave = internAtom(p.conn, "XdndLeave")
	a.drop = internAtom(p.conn, "XdndDrop")
	a.finished = internAtom(p.conn, "XdndFinished")
	a.actionCopy = internAtom(p.conn, "XdndActionCopy")
	a.uriList = internAtom(p.conn, "text/uri-list")
	return a.selection != 0 && a.enter != 0 && a.uriList != 0
}

func (b *Backend) startX11FileDrag(paths []string) error {
	p := &b.plat
	if p.conn == nil || p.window == 0 {
		return errors.New("gl: x11: StartFileDrag requires an active window")
	}
	if p.xdndOut.active {
		return errors.New("gl: x11: StartFileDrag already in progress")
	}
	if !p.ensureXdndOutAtoms() {
		return errors.New("gl: x11: failed to intern Xdnd atoms")
	}
	ts := p.eventTimestamp()
	const grabMask = xproto.EventMaskPointerMotion | xproto.EventMaskButtonRelease
	reply, err := xproto.GrabPointer(p.conn, false, p.window, grabMask,
		xproto.GrabModeAsync, xproto.GrabModeAsync,
		xproto.WindowNone, xproto.CursorNone, ts).Reply()
	if err != nil {
		return fmt.Errorf("gl: x11: GrabPointer: %w", err)
	}
	if reply == nil || reply.Status != xproto.GrabStatusSuccess {
		status := byte(0)
		if reply != nil {
			status = reply.Status
		}
		return fmt.Errorf("gl: x11: GrabPointer failed with status %d", status)
	}

	var dragButton byte
	if p.havePress && p.pressButton >= 1 && p.pressButton <= 3 {
		dragButton = p.pressButton
	}
	p.xdndOut.payload = formatURIList(paths)
	p.xdndOut.active = true
	p.xdndOut.button = dragButton
	p.xdndOut.target = 0
	p.xdndOut.msgTarget = 0
	p.xdndOut.targetVer = 0
	p.xdndOut.accepted = false
	p.xdndOut.awaitingStatus = false
	p.xdndOut.pendingPos = false

	if p.w != nil {
		p.w.MouseCancel()
	}

	xproto.SetSelectionOwner(p.conn, p.window, p.xdndOut.atoms.selection, ts)
	p.conn.Sync()
	return nil
}

func (b *Backend) handleXdndOutButtonRelease(detail byte) bool {
	if !b.plat.xdndOut.active {
		return false
	}
	if xdndOutShouldEndOnRelease(b.plat.xdndOut.button, detail) {
		b.handleXdndOutRelease()
	}
	return true
}

func (b *Backend) handleXdndOutSelectionClear(sel xproto.Atom) bool {
	if b.plat.xdndOut.atoms.selection == 0 || sel != b.plat.xdndOut.atoms.selection {
		return false
	}
	b.cancelXdndOutSelection()
	return true
}

func (b *Backend) cancelXdndOutSelection() {
	p := &b.plat
	p.xdndOut.payload = ""
	if p.xdndOut.active {
		leaveTarget := p.xdndOut.target
		leaveDst := p.xdndOut.msgTarget
		if leaveDst == 0 {
			leaveDst = leaveTarget
		}
		if leaveDst != 0 {
			p.sendXdndOutClientMessage(leaveTarget, leaveDst, p.xdndOut.atoms.leave,
				uint32(p.window), 0, 0, 0, 0)
		}
		if p.conn != nil {
			xproto.UngrabPointer(p.conn, p.eventTimestamp())
			p.conn.Sync()
		}
		p.xdndOut.active = false
		p.xdndOut.button = 0
		p.xdndOut.target = 0
		p.xdndOut.msgTarget = 0
		p.xdndOut.targetVer = 0
		p.xdndOut.accepted = false
		p.xdndOut.awaitingStatus = false
		p.xdndOut.pendingPos = false
	}
}

func (p *platformState) sendXdndOutPosition(target, dst xproto.Window, rootX, rootY int16) {
	pos := (uint32(uint16(rootX)) << 16) | uint32(uint16(rootY))
	p.sendXdndOutClientMessage(target, dst, p.xdndOut.atoms.position,
		uint32(p.window), 0, pos, uint32(p.eventTimestamp()),
		uint32(p.xdndOut.atoms.actionCopy))
	p.xdndOut.awaitingStatus = true
	p.xdndOut.pendingPos = false
}

func (b *Backend) handleXdndOutMotion(rootX, rootY int16) {
	p := &b.plat
	if !p.xdndOut.active {
		return
	}
	target, msgTarget, ver := p.findXdndAwareWindow(rootX, rootY)
	b.updateXdndOutTarget(target, msgTarget, ver, rootX, rootY)
}

func (b *Backend) updateXdndOutTarget(target, msgTarget xproto.Window, ver uint32, rootX, rootY int16) {
	p := &b.plat
	if !p.xdndOut.active {
		return
	}
	if target != p.xdndOut.target || msgTarget != p.xdndOut.msgTarget {
		if prevDst := p.xdndOut.msgTarget; prevDst != 0 {
			p.sendXdndOutClientMessage(p.xdndOut.target, prevDst, p.xdndOut.atoms.leave,
				uint32(p.window), 0, 0, 0, 0)
		}
		p.xdndOut.target = target
		p.xdndOut.msgTarget = msgTarget
		p.xdndOut.targetVer = ver
		p.xdndOut.accepted = false
		p.xdndOut.awaitingStatus = false
		p.xdndOut.pendingPos = false
		if msgTarget != 0 {
			p.sendXdndOutClientMessage(target, msgTarget, p.xdndOut.atoms.enter,
				uint32(p.window),
				ver<<24,
				uint32(p.xdndOut.atoms.uriList), 0, 0)
			p.sendXdndOutPosition(target, msgTarget, rootX, rootY)
		}
		return
	}
	if msgTarget == 0 {
		return
	}
	if p.xdndOut.awaitingStatus {
		p.xdndOut.pendingPos = true
		p.xdndOut.pendingRootX = rootX
		p.xdndOut.pendingRootY = rootY
		return
	}
	p.sendXdndOutPosition(target, msgTarget, rootX, rootY)
}

func (b *Backend) handleXdndOutRelease() {
	p := &b.plat
	if !p.xdndOut.active {
		return
	}
	ts := p.eventTimestamp()
	if p.conn != nil {
		xproto.UngrabPointer(p.conn, ts)
	}
	target := p.xdndOut.target
	dst := p.xdndOut.msgTarget
	if dst == 0 {
		dst = target
	}
	accepted := p.xdndOut.accepted
	p.xdndOut.active = false
	p.xdndOut.button = 0
	p.xdndOut.target = 0
	p.xdndOut.msgTarget = 0
	p.xdndOut.targetVer = 0
	p.xdndOut.accepted = false
	p.xdndOut.awaitingStatus = false
	p.xdndOut.pendingPos = false
	if dst != 0 && accepted {
		p.sendXdndOutClientMessage(target, dst, p.xdndOut.atoms.drop,
			uint32(p.window), 0, uint32(ts), 0, 0)
	} else if dst != 0 {
		p.sendXdndOutClientMessage(target, dst, p.xdndOut.atoms.leave,
			uint32(p.window), 0, 0, 0, 0)
		p.xdndOut.payload = ""
	} else {
		p.xdndOut.payload = ""
	}
	if p.conn != nil {
		p.conn.Sync()
	}
}

func (b *Backend) handleXdndOutClientMessage(e xproto.ClientMessageEvent) bool {
	p := &b.plat
	a := &p.xdndOut.atoms
	if a.status == 0 {
		return false
	}
	switch e.Type {
	case a.status:
		if p.xdndOut.active && e.Format == 32 && len(e.Data.Data32) >= 2 {
			sender := xproto.Window(e.Data.Data32[0])
			if sender == p.xdndOut.target || sender == p.xdndOut.msgTarget {
				p.xdndOut.accepted = e.Data.Data32[1]&1 != 0
				p.xdndOut.awaitingStatus = false
				if p.xdndOut.pendingPos && p.xdndOut.msgTarget != 0 {
					rx, ry := p.xdndOut.pendingRootX, p.xdndOut.pendingRootY
					p.sendXdndOutPosition(p.xdndOut.target, p.xdndOut.msgTarget, rx, ry)
				}
			}
		}
		return true
	case a.finished:
		p.xdndOut.payload = ""
		return true
	}
	return false
}

func (p *platformState) serveXdndOutSelectionRequest(e xproto.SelectionRequestEvent) bool {
	a := &p.xdndOut.atoms
	if a.selection == 0 || e.Selection != a.selection {
		return false
	}
	prop := e.Property
	if prop == xproto.AtomNone {
		prop = e.Target
	}
	var notifyProp xproto.Atom = xproto.AtomNone
	switch e.Target {
	case p.atomTargets:
		atoms := [1]xproto.Atom{a.uriList}
		buf := make([]byte, 4)
		buf[0] = byte(atoms[0])
		buf[1] = byte(atoms[0] >> 8)
		buf[2] = byte(atoms[0] >> 16)
		buf[3] = byte(atoms[0] >> 24)
		xproto.ChangeProperty(p.conn, xproto.PropModeReplace, e.Requestor,
			prop, xproto.AtomAtom, 32, 1, buf)
		notifyProp = prop
	case a.uriList:
		if p.xdndOut.payload != "" {
			data := []byte(p.xdndOut.payload)
			xproto.ChangeProperty(p.conn, xproto.PropModeReplace, e.Requestor,
				prop, a.uriList, 8, uint32(len(data)), data)
			notifyProp = prop
		}
	}
	ev := xproto.SelectionNotifyEvent{
		Time:      e.Time,
		Requestor: e.Requestor,
		Selection: e.Selection,
		Target:    e.Target,
		Property:  notifyProp,
	}
	xproto.SendEvent(p.conn, false, e.Requestor, 0, string(ev.Bytes()))
	p.conn.Sync()
	return true
}

func (p *platformState) findXdndAwareWindow(rootX, rootY int16) (target, msgTarget xproto.Window, ver uint32) {
	if p.conn == nil || p.root == 0 {
		return 0, 0, 0
	}
	cur := p.root
	for range 32 {
		if cur != p.root && cur != p.window {
			proxy := p.resolveXdndProxy(cur)
			if v, ok := p.xdndAwareVersion(proxy); ok {
				return cur, proxy, v
			}
		}
		reply, err := xproto.TranslateCoordinates(p.conn, p.root, cur, rootX, rootY).Reply()
		if err != nil || reply == nil || reply.Child == xproto.WindowNone || reply.Child == cur {
			break
		}
		cur = reply.Child
	}
	if cur != p.root && cur != p.window {
		proxy := p.resolveXdndProxy(cur)
		if v, ok := p.xdndAwareVersion(proxy); ok {
			return cur, proxy, v
		}
	}
	return 0, 0, 0
}

// resolveXdndProxy follows XdndProxy when win advertises a valid proxy
// window that points back to itself per the Xdnd specification.
func (p *platformState) resolveXdndProxy(win xproto.Window) xproto.Window {
	if p.conn == nil || p.xdndOut.atoms.proxy == 0 {
		return win
	}
	proxy := p.readWindowProp(win, p.xdndOut.atoms.proxy)
	if proxy == 0 || proxy == win {
		return win
	}
	if p.readWindowProp(proxy, p.xdndOut.atoms.proxy) == proxy {
		return proxy
	}
	return win
}

func (p *platformState) readWindowProp(win xproto.Window, atom xproto.Atom) xproto.Window {
	reply, err := xproto.GetProperty(p.conn, false, win, atom,
		xproto.AtomWindow, 0, 1).Reply()
	if err != nil || reply == nil || reply.Format != 32 || len(reply.Value) < 4 {
		return 0
	}
	return xproto.Window(binary.LittleEndian.Uint32(reply.Value[:4]))
}

func (p *platformState) xdndAwareVersion(win xproto.Window) (uint32, bool) {
	reply, err := xproto.GetProperty(p.conn, false, win, p.xdndOut.atoms.aware,
		xproto.GetPropertyTypeAny, 0, 1).Reply()
	if err != nil || reply == nil || reply.Format != 32 || len(reply.Value) < 4 {
		return 0, false
	}
	return xdndNegotiateVersion(binary.LittleEndian.Uint32(reply.Value[:4]))
}

func (p *platformState) sendXdndOutClientMessage(target, dst xproto.Window, typ xproto.Atom, d0, d1, d2, d3, d4 uint32) {
	win := target
	if win == 0 {
		win = dst
	}
	if p.xdndOut.sendMsgHook != nil {
		p.xdndOut.sendMsgHook(win, dst, typ, d0, d1, d2, d3, d4)
		return
	}
	if p.conn == nil {
		return
	}
	ev := xproto.ClientMessageEvent{
		Format: 32,
		Window: win,
		Type:   typ,
		Data: xproto.ClientMessageDataUnionData32New([]uint32{
			d0, d1, d2, d3, d4,
		}),
	}
	xproto.SendEvent(p.conn, false, dst, 0, string(ev.Bytes()))
	p.conn.Sync()
}
