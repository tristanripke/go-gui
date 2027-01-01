//go:build darwin && arm64 && !ios

package metal

import (
	"testing"

	"github.com/ebitengine/purego/objc"

	"github.com/go-gui-org/go-gui/gui/internal/darwinffi"
)

func TestDragEventTrackingAndCleanup(t *testing.T) {
	pool := darwinffi.PoolPush()
	defer darwinffi.PoolPop(pool)
	mouseDown, _, _ := testEvents(t)
	dragged := objs.nsEvent.Send(darwinffi.Sel("mouseEventWithType:location:modifierFlags:"+
		"timestamp:windowNumber:context:eventNumber:clickCount:pressure:"),
		uint(nsEventLeftMouseDragged), nsPoint{24, 36}, uint(0),
		float64(0), 0, objc.ID(0), 0, 1, float32(1))
	if dragged == 0 {
		t.Fatal("failed to construct synthetic dragged NSEvent")
	}
	t.Cleanup(func() { clearLastDragEventForWindow(0) })

	clearLastDragEventForWindow(0)
	if got := dragEventForWindow(7); got != 0 {
		t.Fatalf("dragEventForWindow before any event = %#x, want 0", got)
	}

	storeEvent(mouseDown, 7)
	if got := dragEventForWindow(7); got != mouseDown {
		t.Fatalf("dragEventForWindow after mouseDown = %#x, want %#x", got, mouseDown)
	}
	if got := dragEventForWindow(99); got != 0 {
		t.Fatalf("dragEventForWindow for other window = %#x, want 0", got)
	}

	storeEvent(dragged, 7)
	if got := dragEventForWindow(7); got != dragged {
		t.Fatalf("dragEventForWindow after mouseDragged = %#x, want %#x", got, dragged)
	}

	clearLastDragEventForWindow(99)
	if got := dragEventForWindow(7); got != dragged {
		t.Fatalf("clearing unrelated window dropped drag event: got %#x", got)
	}

	mouseUp := objs.nsEvent.Send(darwinffi.Sel("mouseEventWithType:location:modifierFlags:"+
		"timestamp:windowNumber:context:eventNumber:clickCount:pressure:"),
		uint(nsEventLeftMouseUp), nsPoint{24, 36}, uint(0),
		float64(0), 0, objc.ID(0), 0, 1, float32(0))
	if mouseUp == 0 {
		t.Fatal("failed to construct synthetic mouseUp NSEvent")
	}
	storeEvent(mouseUp, 7)
	if got := dragEventForWindow(7); got != 0 {
		t.Fatalf("dragEventForWindow after mouseUp = %#x, want 0", got)
	}
}

func TestStartFileDragReturnsErrorWithoutEvent(t *testing.T) {
	loadObjc()
	clearLastDragEventForWindow(0)
	np := &nativePlatform{window: &macWindow{id: 42, view: 1}}
	if err := np.startFileDragMain([]string{"/tmp/example.txt"}); err == nil {
		t.Fatal("expected error when no cached mouse event is available")
	}
}
