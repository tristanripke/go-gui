//go:build linux && !js && !android

package gl

import (
	"encoding/binary"

	"github.com/jezek/xgb/xproto"

	"github.com/go-gui-org/go-gui/gui"
)

const xdndProtocolVersion = 5

// x11XdndAtoms holds the Xdnd v5 atoms interned once when creating an X11 window.
type x11XdndAtoms struct {
	aware      xproto.Atom
	enter      xproto.Atom
	position   xproto.Atom
	status     xproto.Atom
	leave      xproto.Atom
	drop       xproto.Atom
	finished   xproto.Atom
	selection  xproto.Atom
	typeList   xproto.Atom
	actionCopy xproto.Atom
	uriList    xproto.Atom
	prop       xproto.Atom
}

// x11XdndState tracks an in-flight Xdnd drag over this X11 window.
type x11XdndState struct {
	atoms       x11XdndAtoms
	source      xproto.Window
	version     uint32
	hasURIList  bool
	dropPending bool
	dropRootX   int16
	dropRootY   int16
}

// setupXdnd interns the Xdnd v5 atoms and advertises XdndAware on p.window.
func (p *platformState) setupXdnd() {
	if p.conn == nil || p.window == 0 {
		return
	}
	a := x11XdndAtoms{
		aware:      internAtom(p.conn, "XdndAware"),
		enter:      internAtom(p.conn, "XdndEnter"),
		position:   internAtom(p.conn, "XdndPosition"),
		status:     internAtom(p.conn, "XdndStatus"),
		leave:      internAtom(p.conn, "XdndLeave"),
		drop:       internAtom(p.conn, "XdndDrop"),
		finished:   internAtom(p.conn, "XdndFinished"),
		selection:  internAtom(p.conn, "XdndSelection"),
		typeList:   internAtom(p.conn, "XdndTypeList"),
		actionCopy: internAtom(p.conn, "XdndActionCopy"),
		uriList:    internAtom(p.conn, "text/uri-list"),
		prop:       internAtom(p.conn, "_GOGUI_XDND_PROP"),
	}
	p.xdnd.atoms = a
	if a.aware == 0 {
		return
	}
	var ver [4]byte
	binary.LittleEndian.PutUint32(ver[:], xdndProtocolVersion)
	xproto.ChangeProperty(p.conn, xproto.PropModeReplace, p.window,
		a.aware, xproto.AtomAtom, 32, 1, ver[:])
}

func (p *platformState) resetXdnd() {
	p.xdnd.source = 0
	p.xdnd.version = 0
	p.xdnd.hasURIList = false
	p.xdnd.dropPending = false
	p.xdnd.dropRootX = 0
	p.xdnd.dropRootY = 0
}

// unpackXdndRootCoords decodes the packed XdndPosition coordinate word
// ((x << 16) | (y & 0xFFFF)) into signed 16-bit root coordinates.
func unpackXdndRootCoords(packed uint32) (int16, int16) {
	return int16(uint16(packed >> 16)), int16(uint16(packed & 0xFFFF))
}

// handleXdndClientMessage handles XdndEnter, XdndPosition, XdndLeave, and
// XdndDrop client messages. Reports true if e was an Xdnd message.
func (b *Backend) handleXdndClientMessage(e xproto.ClientMessageEvent) bool {
	if e.Format != 32 || len(e.Data.Data32) < 5 {
		return false
	}
	a := b.plat.xdnd.atoms
	if e.Type == 0 {
		return false
	}
	switch e.Type {
	case a.enter:
		b.xdndEnter(e.Data.Data32)
		return true
	case a.position:
		b.xdndPosition(e.Data.Data32)
		return true
	case a.leave:
		b.xdndLeave(e.Data.Data32)
		return true
	case a.drop:
		b.xdndDrop(e.Data.Data32)
		return true
	default:
		return false
	}
}

func (b *Backend) xdndEnter(data []uint32) {
	p := &b.plat
	a := p.xdnd.atoms
	p.resetXdnd()

	src := xproto.Window(data[0])
	ver := min(data[1]>>24, xdndProtocolVersion)
	p.xdnd.source = src
	p.xdnd.version = ver

	if a.uriList == 0 || src == 0 {
		return
	}
	moreThanThree := data[1]&1 != 0
	if moreThanThree && p.conn != nil && a.typeList != 0 {
		r, err := xproto.GetProperty(p.conn, false, src, a.typeList,
			xproto.AtomAtom, 0, 1024).Reply()
		if err == nil && r != nil {
			p.xdnd.hasURIList = atomListContains(r.Value, a.uriList)
		}
		return
	}
	for _, raw := range data[2:5] {
		if xproto.Atom(raw) == a.uriList {
			p.xdnd.hasURIList = true
			return
		}
	}
}

func atomListContains(value []byte, target xproto.Atom) bool {
	for i := 0; i+4 <= len(value); i += 4 {
		if xproto.Atom(binary.LittleEndian.Uint32(value[i:])) == target {
			return true
		}
	}
	return false
}

func (b *Backend) xdndPosition(data []uint32) {
	p := &b.plat
	a := p.xdnd.atoms
	src := xproto.Window(data[0])
	if src != 0 && p.xdnd.source != 0 && src != p.xdnd.source {
		return
	}
	if src != 0 {
		p.xdnd.source = src
	}
	p.xdnd.dropRootX, p.xdnd.dropRootY = unpackXdndRootCoords(data[2])

	if p.conn == nil || p.xdnd.source == 0 || a.status == 0 {
		return
	}
	var flags uint32
	var action uint32
	if p.xdnd.hasURIList {
		// Bit 0 = accept drop; bit 1 = 0 so the source keeps sending
		// XdndPosition updates while moving inside our window.
		flags = 1
		action = uint32(a.actionCopy)
	}
	// Do not call p.conn.Sync() here: XdndPosition arrives on every pointer
	// motion pixel and xgb writes SendEvent directly without needing a sync
	// round-trip.
	p.sendXdndMessage(p.xdnd.source, a.status, []uint32{
		uint32(p.window), flags, 0, 0, action,
	})
}

func (b *Backend) xdndLeave(data []uint32) {
	p := &b.plat
	src := xproto.Window(data[0])
	if src != 0 && p.xdnd.source != 0 && src != p.xdnd.source {
		return
	}
	p.resetXdnd()
}

func (b *Backend) xdndDrop(data []uint32) {
	p := &b.plat
	a := p.xdnd.atoms
	src := xproto.Window(data[0])
	if src != 0 && p.xdnd.source != 0 && src != p.xdnd.source {
		b.sendXdndFinished(src, p.xdnd.version, false)
		return
	}
	if src != 0 {
		p.xdnd.source = src
	}
	if !p.xdnd.hasURIList || p.conn == nil || p.xdnd.source == 0 ||
		a.selection == 0 || a.uriList == 0 || a.prop == 0 {
		b.sendXdndFinished(p.xdnd.source, p.xdnd.version, false)
		p.resetXdnd()
		return
	}
	ts := xproto.Timestamp(xproto.TimeCurrentTime)
	if p.xdnd.version >= 1 && data[2] != 0 {
		ts = xproto.Timestamp(data[2])
	}
	p.xdnd.dropPending = true
	xproto.ConvertSelection(p.conn, p.window, a.selection, a.uriList, a.prop, ts)
}

// handleXdndSelectionNotify completes an Xdnd drop once the drag source
// writes text/uri-list into our window property.
func (b *Backend) handleXdndSelectionNotify(e xproto.SelectionNotifyEvent) {
	p := &b.plat
	a := p.xdnd.atoms
	if a.selection == 0 || e.Selection != a.selection {
		return
	}
	if e.Requestor != 0 && p.window != 0 && e.Requestor != p.window {
		return
	}
	if !p.xdnd.dropPending {
		if p.conn != nil && a.prop != 0 && e.Property == a.prop {
			xproto.DeleteProperty(p.conn, p.window, a.prop)
		}
		return
	}
	src := p.xdnd.source
	ver := p.xdnd.version
	rx, ry := p.xdnd.dropRootX, p.xdnd.dropRootY
	p.resetXdnd()

	if e.Property == 0 || a.prop == 0 || e.Property != a.prop || p.conn == nil {
		b.sendXdndFinished(src, ver, false)
		return
	}

	raw := readClipProperty(p.conn, p.window, a.prop)
	paths := parseURIList(raw)
	if len(paths) == 0 {
		b.sendXdndFinished(src, ver, false)
		return
	}

	wx, wy := b.xdndDropLocalXY(rx, ry)
	lx, ly := b.logicalXY(wx, wy)
	b.sendXdndFinished(src, ver, true)
	for _, path := range paths {
		b.emit(gui.Event{
			Type:     gui.EventFileDropped,
			FilePath: path,
			MouseX:   lx,
			MouseY:   ly,
		})
	}
}

func (b *Backend) xdndDropLocalXY(rootX, rootY int16) (int32, int32) {
	p := &b.plat
	if p.conn != nil && p.root != 0 && p.window != 0 {
		if r, err := xproto.TranslateCoordinates(
			p.conn, p.root, p.window, rootX, rootY,
		).Reply(); err == nil && r != nil {
			return int32(r.DstX), int32(r.DstY)
		}
	}
	// Widen before subtracting so large multi-monitor deltas cannot overflow int16.
	return int32(rootX) - int32(p.lastRootX), int32(rootY) - int32(p.lastRootY)
}

func (b *Backend) sendXdndFinished(src xproto.Window, ver uint32, accepted bool) {
	p := &b.plat
	a := p.xdnd.atoms
	if p.conn == nil || src == 0 || a.finished == 0 {
		return
	}
	var flags uint32
	var action uint32
	if accepted && ver >= xdndProtocolVersion {
		flags = 1
		action = uint32(a.actionCopy)
	}
	p.sendXdndMessage(src, a.finished, []uint32{
		uint32(p.window), flags, action, 0, 0,
	})
}

func (p *platformState) sendXdndMessage(dst xproto.Window, msgType xproto.Atom, words []uint32) {
	ev := xproto.ClientMessageEvent{
		Format: 32,
		Window: dst,
		Type:   msgType,
		Data:   xproto.ClientMessageDataUnionData32New(words),
	}
	xproto.SendEvent(p.conn, false, dst, 0, string(ev.Bytes()))
}

func (b *Backend) handleClientMessageX11(w *gui.Window, e xproto.ClientMessageEvent) {
	if e.Format == 32 && len(e.Data.Data32) > 0 &&
		xproto.Atom(e.Data.Data32[0]) == b.plat.wmDelete {
		gui.DispatchCloseRequest(w)
		return
	}
	b.handleXdndClientMessage(e)
}
