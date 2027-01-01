//go:build darwin && arm64 && !ios

package metal

import (
	"errors"
	"sync"
	"time"

	"github.com/ebitengine/purego/objc"

	"github.com/go-gui-org/go-gui/gui/internal/darwinffi"
)

// macOS OS file drag-out via NSView.beginDraggingSessionWithItems:event:source:
// through purego (zero cgo).

var fileDragSourceClass = sync.OnceValue(func() objc.Class {
	loadObjc()
	var protos []*objc.Protocol
	if p := objc.GetProtocol("NSDraggingSource"); p != nil {
		protos = append(protos, p)
	}
	cls, err := objc.RegisterClass("GoGuiFileDragSource",
		objc.GetClass("NSObject"), protos, nil, []objc.MethodDef{{
			Cmd: darwinffi.Sel("draggingSession:sourceOperationMaskForDraggingContext:"),
			Fn: func(_ objc.ID, _ objc.SEL, _ objc.ID, _ int) uint {
				return nsDragOperationCopy
			},
		}})
	if err != nil {
		panic("metal: " + err.Error())
	}
	return cls
})

var sharedFileDragSource = sync.OnceValue(func() objc.ID {
	return objc.ID(fileDragSourceClass()).Send(darwinffi.Sel("new"))
})

func isMainThread() bool {
	return objc.Send[bool](darwinffi.Class("NSThread"), darwinffi.Sel("isMainThread"))
}

func convertPointFromWindow(view objc.ID, loc nsPoint) nsPoint {
	mfc.X[2] = 0 // fromView: nil (window coordinates)
	mfc.D[0], mfc.D[1] = loc.X, loc.Y
	mfc.Send(uintptr(view), uintptr(darwinffi.Sel("convertPoint:fromView:")))
	return nsPoint{mfc.RD[0], mfc.RD[1]}
}

// StartFileDrag begins a native AppKit file drag session from the
// window's content view carrying local filesystem paths as NSURL items.
func (n *nativePlatform) StartFileDrag(paths []string) error {
	if n.window == nil {
		return errors.New("metal: StartFileDrag requires an active window")
	}
	loadObjc()
	if isMainThread() {
		return n.startFileDragMain(paths)
	}
	ch := make(chan error, 1)
	mainQueueAsync(func() {
		ch <- n.startFileDragMain(paths)
	})
	select {
	case err := <-ch:
		return err
	case <-time.After(2 * time.Second):
		return errors.New("metal: StartFileDrag timed out waiting for main thread")
	}
}

func (n *nativePlatform) startFileDragMain(paths []string) error {
	if n.window == nil || n.window.closed || n.window.view == 0 {
		return errors.New("metal: StartFileDrag requires an active window")
	}
	pool := darwinffi.PoolPush()
	defer darwinffi.PoolPop(pool)

	ev := dragEventForWindow(n.window.id)
	if ev == 0 {
		return errors.New("metal: StartFileDrag requires an active mouse event")
	}
	// Retain for the duration of beginDraggingSessionWithItems:event:source:
	// and clear the cached slot since AppKit consumes the matching mouse-up.
	ev.Send(sels.retain)
	defer ev.Send(sels.release)
	clearLastDragEventForWindow(n.window.id)

	loc := convertPointFromWindow(n.window.view, msgPoint(ev, sels.locationInWindow))
	items := darwinffi.Class("NSMutableArray").Send(darwinffi.Sel("arrayWithCapacity:"), uint(len(paths)))
	urlCls := darwinffi.Class("NSURL")
	itemCls := darwinffi.Class("NSDraggingItem")
	ws := darwinffi.Class("NSWorkspace").Send(darwinffi.Sel("sharedWorkspace"))

	selFileURL := darwinffi.Sel("fileURLWithPath:")
	selInitWriter := darwinffi.Sel("initWithPasteboardWriter:")
	selIconForFile := darwinffi.Sel("iconForFile:")
	selSetFrame := darwinffi.Sel("setDraggingFrame:contents:")
	selAddObj := darwinffi.Sel("addObject:")

	for _, p := range paths {
		nsPath := darwinffi.NSString(p)
		if nsPath == 0 {
			continue
		}
		fileURL := urlCls.Send(selFileURL, nsPath)
		if fileURL == 0 {
			continue
		}
		item := itemCls.Send(sels.alloc).Send(selInitWriter, fileURL)
		if item == 0 {
			continue
		}
		icon := ws.Send(selIconForFile, nsPath)
		frame := nsRect{X: loc.X - 16, Y: loc.Y - 16, W: 32, H: 32}
		objc.Send[uintptr](item, selSetFrame, frame, icon)
		items.Send(selAddObj, item)
		item.Send(sels.release)
	}
	if objc.Send[uint](items, darwinffi.Sel("count")) == 0 {
		return errors.New("metal: StartFileDrag produced no valid file items")
	}

	if n.w != nil {
		n.w.MouseCancel()
	}
	n.window.view.Send(
		darwinffi.Sel("beginDraggingSessionWithItems:event:source:"),
		items, ev, sharedFileDragSource(),
	)
	return nil
}
