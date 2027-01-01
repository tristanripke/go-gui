//go:build windows && !js

package gl

import (
	"syscall"
	"unsafe"

	"github.com/go-gui-org/go-gui/gui"
	"golang.org/x/sys/windows"
)

const (
	wmDropFiles    = 0x0233
	maxDropPathLen = 32768
)

var (
	shell32Drop      = windows.NewLazySystemDLL("shell32.dll")
	pDragAcceptFiles = shell32Drop.NewProc("DragAcceptFiles")
	pDragQueryFileW  = shell32Drop.NewProc("DragQueryFileW")
	pDragQueryPoint  = shell32Drop.NewProc("DragQueryPoint")
	pDragFinish      = shell32Drop.NewProc("DragFinish")
)

func enableFileDrop(hwnd uintptr) {
	if hwnd != 0 {
		pDragAcceptFiles.Call(hwnd, 1)
	}
}

func finishDropFiles(hdrop uintptr) {
	if hdrop != 0 {
		pDragFinish.Call(hdrop)
	}
}

func (b *Backend) handleDropFiles(hdrop uintptr) {
	if hdrop == 0 {
		return
	}

	var pt pointW
	pDragQueryPoint.Call(hdrop, uintptr(unsafe.Pointer(&pt)))
	x, y := b.logicalXY(pt.x, pt.y)

	rCount, _, _ := pDragQueryFileW.Call(hdrop, 0xFFFFFFFF, 0, 0)
	count := uint32(rCount)
	var paths []string
	if count > 0 {
		paths = make([]string, 0, min(count, 64))
		for i := range count {
			rLen, _, _ := pDragQueryFileW.Call(hdrop, uintptr(i), 0, 0)
			nChars := uint32(rLen)
			if nChars == 0 || nChars > maxDropPathLen {
				continue
			}
			buf := make([]uint16, nChars+1)
			rWrote, _, _ := pDragQueryFileW.Call(hdrop, uintptr(i),
				uintptr(unsafe.Pointer(&buf[0])), uintptr(nChars+1))
			if wrote := uint32(rWrote); wrote > 0 {
				wrote = min(wrote, nChars)
				if p := syscall.UTF16ToString(buf[:wrote]); p != "" {
					paths = append(paths, p)
				}
			}
		}
	}
	// Release the shell's HDROP memory before invoking synchronous user
	// OnFileDrop callbacks, which may open modal dialogs or pump messages.
	finishDropFiles(hdrop)

	for _, path := range paths {
		b.emitFileDrop(path, x, y)
	}
}

func (b *Backend) emitFileDrop(path string, x, y float32) {
	if path == "" {
		return
	}
	b.emit(gui.Event{
		Type:     gui.EventFileDropped,
		FilePath: path,
		MouseX:   x,
		MouseY:   y,
	})
}
