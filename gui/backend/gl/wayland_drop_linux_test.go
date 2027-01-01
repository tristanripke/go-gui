//go:build linux && !js && !android && (amd64 || arm64)

package gl

import (
	"testing"

	"golang.org/x/sys/unix"

	"github.com/go-gui-org/go-gui/gui"
	"github.com/go-gui-org/go-gui/gui/backend/internal/wl"
)

type fakeDropOffer struct {
	ptr            uintptr
	version        uint32
	payload        []byte
	accepts        []string
	acceptSerials  []uint32
	setActionsArgs [][2]uint32
	receivedMimes  []string
	finished       bool
	destroyed      bool
	events         *[]string
}

func (f *fakeDropOffer) Ptr() uintptr    { return f.ptr }
func (f *fakeDropOffer) Valid() bool     { return f.ptr != 0 }
func (f *fakeDropOffer) Version() uint32 { return f.version }

func (f *fakeDropOffer) Accept(serial uint32, mimeType string) {
	f.acceptSerials = append(f.acceptSerials, serial)
	f.accepts = append(f.accepts, mimeType)
}

func (f *fakeDropOffer) SetActions(dndActions, preferredAction uint32) {
	f.setActionsArgs = append(f.setActionsArgs, [2]uint32{dndActions, preferredAction})
}

func (f *fakeDropOffer) Receive(mimeType string, fd int) {
	f.receivedMimes = append(f.receivedMimes, mimeType)
	if len(f.payload) > 0 {
		_, _ = unix.Write(fd, f.payload)
	}
}

func (f *fakeDropOffer) Finish() {
	f.finished = true
	if f.events != nil {
		*f.events = append(*f.events, "finish")
	}
}

func (f *fakeDropOffer) Destroy() {
	f.destroyed = true
	if f.events != nil {
		*f.events = append(*f.events, "destroy")
	}
}

func TestWlOfferRecognizesURIList(t *testing.T) {
	var o wlOffer
	o.addMime("text/plain")
	if o.hasURIList {
		t.Fatal("text/plain should not mark hasURIList")
	}
	o.addMime("text/uri-list")
	if !o.hasURIList {
		t.Fatal("text/uri-list should mark hasURIList")
	}
	if o.mime != "text/plain" {
		t.Fatalf("text mime unexpectedly overwritten: %q", o.mime)
	}
}

func TestWlOfferTracksActionAndCanFinish(t *testing.T) {
	var o wlOffer
	o.setAction(wl.DataDeviceManagerDndActionCopy)
	if o.dndAction != wl.DataDeviceManagerDndActionCopy {
		t.Fatalf("dndAction = %d, want copy", o.dndAction)
	}

	cases := []struct {
		name   string
		ver    uint32
		action uint32
		readOK bool
		want   bool
	}{
		{name: "v2_copy_ok", ver: 2, action: wl.DataDeviceManagerDndActionCopy, readOK: true, want: false},
		{name: "v3_none_ok", ver: 3, action: wl.DataDeviceManagerDndActionNone, readOK: true, want: false},
		{name: "v3_ask_ok", ver: 3, action: wl.DataDeviceManagerDndActionAsk, readOK: true, want: false},
		{name: "v3_copy_failed_read", ver: 3, action: wl.DataDeviceManagerDndActionCopy, readOK: false, want: false},
		{name: "v3_copy_ok", ver: 3, action: wl.DataDeviceManagerDndActionCopy, readOK: true, want: true},
		{name: "v3_move_ok", ver: 3, action: wl.DataDeviceManagerDndActionMove, readOK: true, want: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := canFinishWlDrop(tc.ver, tc.action, tc.readOK); got != tc.want {
				t.Fatalf("canFinishWlDrop(%d, %d, %v) = %v, want %v", tc.ver, tc.action, tc.readOK, got, tc.want)
			}
		})
	}
}

func TestWlSeatForgetClearsDndTarget(t *testing.T) {
	b := &Backend{}
	s := &wlSeat{}
	s.clip.dndTarget = b
	s.forget(b)
	if s.clip.dndTarget != nil {
		t.Fatal("forget must clear dndTarget")
	}
}

func TestWlDndEnterMotionLeaveStateTransitions(t *testing.T) {
	const surfPtr uintptr = 0x100
	b := &Backend{}
	s := &wlSeat{
		d:    &wlDisplay{wins: map[uintptr]*Backend{surfPtr: b}},
		clip: wlClip{offers: map[uintptr]*wlOffer{}},
	}

	// Offer without text/uri-list is rejected with empty MIME on enter.
	nonURI := &fakeDropOffer{ptr: 1, version: 3}
	s.trackOffer(nonURI).addMime("text/plain")
	s.dndEnterOffer(10, surfPtr, wl.FixedFrom(12), wl.FixedFrom(34), nonURI)
	if len(nonURI.accepts) != 1 || nonURI.accepts[0] != "" {
		t.Fatalf("non-URI offer accepts = %v, want [\"\"]", nonURI.accepts)
	}
	if len(nonURI.setActionsArgs) != 0 {
		t.Fatalf("non-URI offer should not call SetActions: %v", nonURI.setActionsArgs)
	}

	// Entering with a text/uri-list offer drops the previous offer, accepts
	// text/uri-list, and negotiates COPY action on v3+.
	uriOff := &fakeDropOffer{ptr: 2, version: 3}
	s.trackOffer(uriOff).addMime(wlURIListMime)
	s.dndEnterOffer(20, surfPtr, wl.FixedFrom(40), wl.FixedFrom(50), uriOff)
	if !nonURI.destroyed {
		t.Fatal("previous DnD offer must be destroyed on new enter")
	}
	if len(uriOff.accepts) != 1 || uriOff.accepts[0] != wlURIListMime || uriOff.acceptSerials[0] != 20 {
		t.Fatalf("URI offer enter accepts = %v serials = %v", uriOff.accepts, uriOff.acceptSerials)
	}
	if len(uriOff.setActionsArgs) != 1 || uriOff.setActionsArgs[0] != [2]uint32{wl.DataDeviceManagerDndActionCopy, wl.DataDeviceManagerDndActionCopy} {
		t.Fatalf("SetActions args = %v", uriOff.setActionsArgs)
	}

	// Motion updates coordinates and re-accepts text/uri-list using enter serial.
	s.dndMotion(wl.FixedFrom(123.5), wl.FixedFrom(456.25))
	if s.clip.dndX != 123.5 || s.clip.dndY != 456.25 {
		t.Fatalf("motion coords = (%v, %v), want (123.5, 456.25)", s.clip.dndX, s.clip.dndY)
	}
	if len(uriOff.accepts) != 2 || uriOff.accepts[1] != wlURIListMime || uriOff.acceptSerials[1] != 20 {
		t.Fatalf("motion accepts = %v serials = %v", uriOff.accepts, uriOff.acceptSerials)
	}

	// Leave destroys the active offer and resets DnD state.
	s.dndLeave()
	if !uriOff.destroyed {
		t.Fatal("dndLeave must destroy active offer")
	}
	if s.clip.dnd != 0 || s.clip.dndSerial != 0 || s.clip.dndTarget != nil {
		t.Fatalf("dndLeave did not clear state: dnd=%d serial=%d target=%v", s.clip.dnd, s.clip.dndSerial, s.clip.dndTarget)
	}
}

func TestWlDndDropValidPathsFinishesAndDestroysBeforeEmit(t *testing.T) {
	const surfPtr uintptr = 0x200
	var order []string
	var gotEvents []gui.Event

	b := &Backend{}
	b.plat.w = gui.NewWindow(gui.WindowCfg{
		OnEvent: func(e *gui.Event, _ *gui.Window) {
			order = append(order, "emit:"+e.FilePath)
			gotEvents = append(gotEvents, *e)
		},
	})
	s := &wlSeat{
		d:    &wlDisplay{wins: map[uintptr]*Backend{surfPtr: b}},
		clip: wlClip{offers: map[uintptr]*wlOffer{}},
	}

	offPx := &fakeDropOffer{
		ptr:     3,
		version: 3,
		payload: []byte("file:///tmp/first.txt\r\nfile:///tmp/second%20file.png\r\n"),
		events:  &order,
	}
	off := s.trackOffer(offPx)
	off.addMime(wlURIListMime)
	off.setAction(wl.DataDeviceManagerDndActionCopy)

	s.dndEnterOffer(7, surfPtr, wl.FixedFrom(10), wl.FixedFrom(20), offPx)
	s.dndMotion(wl.FixedFrom(88), wl.FixedFrom(99))
	s.dndDrop()

	if !offPx.finished || !offPx.destroyed {
		t.Fatalf("finished=%v destroyed=%v, want both true", offPx.finished, offPx.destroyed)
	}
	if len(gotEvents) != 2 {
		t.Fatalf("got %d events, want 2: %+v", len(gotEvents), gotEvents)
	}
	if gotEvents[0].Type != gui.EventFileDropped || gotEvents[0].FilePath != "/tmp/first.txt" || gotEvents[0].MouseX != 88 || gotEvents[0].MouseY != 99 {
		t.Fatalf("event[0] = %+v", gotEvents[0])
	}
	if gotEvents[1].Type != gui.EventFileDropped || gotEvents[1].FilePath != "/tmp/second file.png" || gotEvents[1].MouseX != 88 || gotEvents[1].MouseY != 99 {
		t.Fatalf("event[1] = %+v", gotEvents[1])
	}
	wantOrder := []string{"finish", "destroy", "emit:/tmp/first.txt", "emit:/tmp/second file.png"}
	if len(order) != len(wantOrder) {
		t.Fatalf("order = %v, want %v", order, wantOrder)
	}
	for i := range wantOrder {
		if order[i] != wantOrder[i] {
			t.Fatalf("order[%d] = %q, want %q (full: %v)", i, order[i], wantOrder[i], order)
		}
	}
}

func TestWlDndDropEmptyOrInvalidURIListDoesNotFinish(t *testing.T) {
	cases := []struct {
		name    string
		payload []byte
	}{
		{name: "empty_eof", payload: nil},
		{name: "comments_and_non_file_uris", payload: []byte("# comment\r\nhttps://example.com/a.png\r\n")},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			const surfPtr uintptr = 0x300
			var emitted int
			b := &Backend{}
			b.plat.w = gui.NewWindow(gui.WindowCfg{
				OnEvent: func(*gui.Event, *gui.Window) { emitted++ },
			})
			s := &wlSeat{
				d:    &wlDisplay{wins: map[uintptr]*Backend{surfPtr: b}},
				clip: wlClip{offers: map[uintptr]*wlOffer{}},
			}

			// Use Move action to verify a 0-path drop never tells the source to delete files.
			offPx := &fakeDropOffer{
				ptr:     4,
				version: 3,
				payload: tc.payload,
			}
			off := s.trackOffer(offPx)
			off.addMime(wlURIListMime)
			off.setAction(wl.DataDeviceManagerDndActionMove)

			s.dndEnterOffer(9, surfPtr, wl.FixedFrom(1), wl.FixedFrom(2), offPx)
			s.dndDrop()

			if offPx.finished {
				t.Fatal("Finish() must not be called when URI list yields 0 valid paths")
			}
			if !offPx.destroyed {
				t.Fatal("offer must still be destroyed after 0-path drop")
			}
			if emitted != 0 {
				t.Fatalf("emitted %d events, want 0", emitted)
			}
		})
	}
}
