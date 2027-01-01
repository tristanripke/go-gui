//go:build linux && !js && !android && (amd64 || arm64)

package gl

import (
	"errors"
	"time"

	"github.com/go-gui-org/go-gui/gui/backend/internal/wl"
)

// Native Wayland file drag-out via wl_data_device.start_drag.
//
// Publishes a wl_data_source offering text/uri-list (DND_ACTION_COPY)
// bound to the last button-press serial on the seat. When a target
// requests the drop payload, wlServeText streams the RFC 2483 URI list
// asynchronously over the compositor-provided pipe.

// wlDragSource tracks one outgoing wl_data_source so its proxy is
// destroyed exactly once across Cancelled, DndDropPerformed fallback,
// DndFinished, flush errors, and seat teardown, and signals completion
// by closing done (never blocking the compositor dispatch loop).
type wlDragSource struct {
	src     interface{ Destroy() }
	done    chan struct{}
	dropped bool
	closed  bool
}

func (ds *wlDragSource) finish() {
	if ds.closed {
		return
	}
	ds.closed = true
	if ds.src != nil {
		ds.src.Destroy()
		ds.src = nil
	}
	if ds.done != nil {
		close(ds.done)
	}
}

func (s *wlSeat) registerDragSource(src interface{ Destroy() }) *wlDragSource {
	if s.clip.dragSources == nil {
		s.clip.dragSources = map[*wlDragSource]struct{}{}
	}
	ds := &wlDragSource{
		src:  src,
		done: make(chan struct{}),
	}
	s.clip.dragSources[ds] = struct{}{}
	return ds
}

func (s *wlSeat) finishDragSource(ds *wlDragSource) {
	delete(s.clip.dragSources, ds)
	ds.finish()
}

// markDragDropPerformed handles wl_data_source.dnd_drop_performed.
// On v3 targets, the target may still request Send before sending
// dnd_finished; on legacy targets or compositors that never emit
// dnd_finished or cancelled after drop, a bounded fallback timer posts
// cleanup back to the Wayland loop so the wl_data_source never leaks.
func (s *wlSeat) markDragDropPerformed(ds *wlDragSource, grace time.Duration, post func(func())) {
	if ds.closed || ds.dropped {
		return
	}
	ds.dropped = true
	if post == nil || grace <= 0 {
		s.finishDragSource(ds)
		return
	}
	go func() {
		timer := time.NewTimer(grace)
		defer timer.Stop()
		select {
		case <-ds.done:
			return
		case <-timer.C:
			select {
			case <-ds.done:
				return
			default:
			}
			post(func() { s.finishDragSource(ds) })
		}
	}()
}

func (ww *wlWindow) startFileDrag(paths []string) error {
	if ww.d == nil {
		return errors.New("gl: wayland: no active seat")
	}
	if wlOnMainThread(ww.b) {
		if ww.d.seat == nil {
			return errors.New("gl: wayland: no active seat")
		}
		return ww.d.seat.startFileDrag(ww.b, paths)
	}
	ch := make(chan error, 1)
	ww.d.post(func() {
		var err error
		switch {
		case ww.b == nil || ww.b.plat.wl == nil:
			err = errors.New("gl: wayland: StartFileDrag requires an active window")
		case ww.d.seat == nil:
			err = errors.New("gl: wayland: no active seat")
		default:
			err = ww.d.seat.startFileDrag(ww.b, paths)
		}
		select {
		case ch <- err:
		default:
		}
	})
	select {
	case err := <-ch:
		return err
	case <-time.After(2 * clipReadTimeout):
		return errors.New("gl: wayland: StartFileDrag timed out")
	}
}

// scheduleLegacySendCleanup runs bounded cleanup for wl_data_source v1/v2
// where dnd_drop_performed and dnd_finished do not exist: once a Send
// completes, schedule destruction on the Wayland loop after grace unless
// Cancelled has already destroyed the source.
func (s *wlSeat) scheduleLegacySendCleanup(ds *wlDragSource, grace time.Duration, post func(func())) {
	if post == nil {
		return
	}
	post(func() {
		s.markDragDropPerformed(ds, grace, post)
	})
}

func (s *wlSeat) hasActiveDragPress(b *Backend) bool {
	return s.pressSerial != 0 && s.buttons != 0 && s.ptrFocus == b
}

func (s *wlSeat) startFileDrag(b *Backend, paths []string) error {
	if !s.clip.dataDev.Valid() || !s.d.dataMgr.Valid() {
		return errors.New("gl: wayland: wl_data_device unavailable")
	}
	if !s.hasActiveDragPress(b) {
		return errors.New("gl: wayland: StartFileDrag requires an active pointer press")
	}
	if b == nil || b.plat.wl == nil || !b.plat.wl.surface.Valid() {
		return errors.New("gl: wayland: StartFileDrag requires an active surface")
	}
	payload := formatURIList(paths)
	src := s.d.dataMgr.CreateDataSource()
	ds := s.registerDragSource(src)
	src.Offer("text/uri-list")
	legacy := src.Version() < 3
	if !legacy {
		src.SetActions(wl.DataDeviceManagerDndActionCopy)
	}
	d := s.d
	src.SetHandlers(wl.DataSourceHandlers{
		Send: func(_ string, fd int) {
			go func() {
				wlServeText(fd, payload)
				if legacy {
					s.scheduleLegacySendCleanup(ds, wlServeTimeout, d.post)
				}
			}()
		},
		Cancelled: func() {
			s.finishDragSource(ds)
		},
		DndDropPerformed: func() {
			s.markDragDropPerformed(ds, wlServeTimeout, d.post)
		},
		DndFinished: func() {
			s.finishDragSource(ds)
		},
	})
	serial := s.pressSerial
	s.clip.dataDev.StartDrag(src, b.plat.wl.surface, wl.Surface{}, serial)
	if err := s.d.conn.Flush(); err != nil {
		s.finishDragSource(ds)
		return err
	}
	s.buttons = 0
	s.pressSerial = 0
	if b.plat.w != nil {
		b.plat.w.MouseCancel()
	}
	return nil
}
