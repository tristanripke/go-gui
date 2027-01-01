//go:build linux && !js && !android && (amd64 || arm64)

package gl

import (
	"testing"
	"time"
)

func TestWlDragSourceLifecycle(t *testing.T) {
	s := &wlSeat{}

	// Cancelled destroys exactly once and closes done without blocking.
	var destroyed int
	ds := s.registerDragSource(fakeSource{&destroyed})
	s.finishDragSource(ds)
	s.finishDragSource(ds) // idempotent: never double-destroys or panics
	if destroyed != 1 {
		t.Fatalf("cancelled destroyed = %d, want 1", destroyed)
	}
	select {
	case <-ds.done:
	default:
		t.Fatal("ds.done was not closed after finishDragSource")
	}
	if len(s.clip.dragSources) != 0 {
		t.Fatalf("dragSources still has %d entries after finish", len(s.clip.dragSources))
	}

	// DndDropPerformed schedules fallback destruction when DndFinished
	// never arrives.
	var dropDestroyed int
	dsDrop := s.registerDragSource(fakeSource{&dropDestroyed})
	posted := make(chan func(), 1)
	s.markDragDropPerformed(dsDrop, 10*time.Millisecond, func(fn func()) {
		posted <- fn
	})
	select {
	case fn := <-posted:
		fn()
	case <-time.After(time.Second):
		t.Fatal("DndDropPerformed fallback cleanup did not fire")
	}
	if dropDestroyed != 1 {
		t.Fatalf("drop fallback destroyed = %d, want 1", dropDestroyed)
	}

	// destroyClip cleans up any remaining live drag sources.
	var clipDestroyed int
	dsLive := s.registerDragSource(fakeSource{&clipDestroyed})
	s.destroyClip()
	if clipDestroyed != 1 {
		t.Fatalf("destroyClip destroyed = %d, want 1", clipDestroyed)
	}
	select {
	case <-dsLive.done:
	default:
		t.Fatal("dsLive.done was not closed by destroyClip")
	}
}

func TestWlDragPressValidationAndLegacyCleanup(t *testing.T) {
	b1 := newOcclusionTestBackend(t, 1)
	b2 := newOcclusionTestBackend(t, 2)
	s := &wlSeat{ptrFocus: b1}

	if s.hasActiveDragPress(b1) {
		t.Fatal("hasActiveDragPress true before button press")
	}
	// Press left button on b1 (BTN_LEFT = 0x110).
	s.pointerButton(42, 0, 0x110, 1)
	if !s.hasActiveDragPress(b1) {
		t.Fatal("hasActiveDragPress false while left button held on b1")
	}
	if s.hasActiveDragPress(b2) {
		t.Fatal("hasActiveDragPress true for unfocused window b2")
	}
	// Releasing button clears pressSerial and rejects drag start.
	s.pointerButton(43, 0, 0x110, 0)
	if s.pressSerial != 0 || s.buttons != 0 || s.hasActiveDragPress(b1) {
		t.Fatalf("after release: pressSerial=%d buttons=%d active=%v", s.pressSerial, s.buttons, s.hasActiveDragPress(b1))
	}

	// Legacy v1/v2 wl_data_source cleanup via scheduleLegacySendCleanup.
	var legacyDestroyed int
	dsLegacy := s.registerDragSource(fakeSource{&legacyDestroyed})
	posted := make(chan func(), 2)
	post := func(fn func()) { posted <- fn }
	s.scheduleLegacySendCleanup(dsLegacy, 10*time.Millisecond, post)
	// First post registers the grace timer on the Wayland loop; second destroys dsLegacy.
	for range 2 {
		select {
		case fn := <-posted:
			fn()
		case <-time.After(time.Second):
			t.Fatal("legacy v1/v2 drag cleanup step did not fire")
		}
	}
	if legacyDestroyed != 1 {
		t.Fatalf("legacy v1/v2 destroyed = %d, want 1", legacyDestroyed)
	}
}
