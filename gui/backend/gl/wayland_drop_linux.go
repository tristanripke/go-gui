//go:build linux && !js && !android && (amd64 || arm64)

package gl

import (
	"log"

	"golang.org/x/sys/unix"

	"github.com/go-gui-org/go-gui/gui"
	"github.com/go-gui-org/go-gui/gui/backend/internal/wl"
)

// Native Wayland file drop-in via wl_data_device (text/uri-list).
//
// When another client drags files over one of our surfaces, the
// compositor sends data_offer (and its offer MIME types) followed by
// enter, motion, and either leave or drop. We accept text/uri-list
// with DND_ACTION_COPY, read the URI list through a pipe on drop,
// parse the local file paths, call wl_data_offer.finish (v3+) only
// when the transfer succeeded, at least one valid path was decoded,
// and the negotiated action is valid (neither NONE nor ASK), destroy
// the offer and flush before invoking user callbacks, and dispatch one
// gui.EventFileDropped per decoded local file path at the drop coordinates.

const wlURIListMime = "text/uri-list"

// wlDropOfferProxy is the subset of wl.DataOffer used by drag-and-drop.
// Keeping it an interface lets unit tests exercise the full enter/motion/
// leave/drop state machine without a live Wayland compositor.
type wlDropOfferProxy interface {
	wlOfferProxy
	Valid() bool
	Version() uint32
	Accept(serial uint32, mimeType string)
	SetActions(dndActions, preferredAction uint32)
	Finish()
}

func canFinishWlDrop(version, dndAction uint32, readOK bool) bool {
	if version < 3 || !readOK {
		return false
	}
	return dndAction != wl.DataDeviceManagerDndActionNone &&
		dndAction != wl.DataDeviceManagerDndActionAsk
}

func (s *wlSeat) flushDnd() error {
	if s.d != nil && s.d.conn != nil {
		return s.d.conn.Flush()
	}
	return nil
}

func (s *wlSeat) dndEnter(serial uint32, surface wl.Surface, x, y wl.Fixed, o wl.DataOffer) {
	s.dndEnterOffer(serial, surface.Ptr(), x, y, o)
}

func (s *wlSeat) dndEnterOffer(serial uint32, surfacePtr uintptr, x, y wl.Fixed, o wlDropOfferProxy) {
	c := &s.clip
	s.dropOffer(c.dnd)
	var ptr uintptr
	if o != nil {
		ptr = o.Ptr()
	}
	c.dnd = ptr
	c.dndSerial = serial
	if s.d != nil {
		c.dndTarget = s.d.wins[surfacePtr]
	} else {
		c.dndTarget = nil
	}
	c.dndX = float32(x.Float())
	c.dndY = float32(y.Float())

	if o == nil || !o.Valid() {
		return
	}
	off := c.offers[c.dnd]
	if off != nil && off.hasURIList && c.dndTarget != nil {
		o.Accept(serial, wlURIListMime)
		if o.Version() >= 3 {
			o.SetActions(wl.DataDeviceManagerDndActionCopy, wl.DataDeviceManagerDndActionCopy)
		}
		return
	}
	o.Accept(serial, "")
}

func (s *wlSeat) dndMotion(x, y wl.Fixed) {
	c := &s.clip
	c.dndX = float32(x.Float())
	c.dndY = float32(y.Float())
	if c.dnd == 0 || c.dndTarget == nil {
		return
	}
	off := c.offers[c.dnd]
	if off == nil || !off.hasURIList {
		return
	}
	if o, ok := off.px.(wlDropOfferProxy); ok && o.Valid() {
		o.Accept(c.dndSerial, wlURIListMime)
	}
}

func (s *wlSeat) dndLeave() {
	c := &s.clip
	s.dropOffer(c.dnd)
	c.dnd = 0
	c.dndSerial = 0
	c.dndTarget = nil
}

func (s *wlSeat) dndDrop() {
	c := &s.clip
	ptr := c.dnd
	target := c.dndTarget
	dx, dy := c.dndX, c.dndY
	c.dnd = 0
	c.dndSerial = 0
	c.dndTarget = nil

	if ptr == 0 {
		return
	}

	off := c.offers[ptr]
	if off == nil || !off.hasURIList || target == nil || target.plat.w == nil {
		s.dropOffer(ptr)
		return
	}

	var p [2]int
	if err := unix.Pipe2(p[:], unix.O_CLOEXEC); err != nil {
		s.dropOffer(ptr)
		return
	}
	off.px.Receive(wlURIListMime, p[1])
	_ = unix.Close(p[1])
	if err := s.flushDnd(); err != nil {
		_ = unix.Close(p[0])
		s.dropOffer(ptr)
		return
	}
	raw, err := wlReadText(p[0], clipReadTimeout, maxClipboardChars)
	readOK := err == nil
	if err != nil {
		log.Printf("gl: wayland: read drop: %v", err)
	}
	var paths []string
	if readOK {
		paths = parseURIList(raw)
	}
	if o, ok := off.px.(wlDropOfferProxy); ok && o.Valid() && len(paths) > 0 && canFinishWlDrop(o.Version(), off.dndAction, readOK) {
		o.Finish()
	}
	// Destroy the wl_data_offer and flush before dispatching user callbacks so
	// the compositor observes finish+destroy promptly and the offer object is
	// never held live across arbitrary synchronous callback code.
	s.dropOffer(ptr)
	_ = s.flushDnd()

	for _, path := range paths {
		target.emit(gui.Event{
			Type:     gui.EventFileDropped,
			FilePath: path,
			MouseX:   dx,
			MouseY:   dy,
		})
	}
}
