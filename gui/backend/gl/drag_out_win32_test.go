//go:build windows && !js

package gl

import (
	"testing"
	"unicode/utf16"
	"unsafe"

	"github.com/go-gui-org/go-gui/gui"
)

func TestWin32DragOutStructSizes(t *testing.T) {
	if got := unsafe.Sizeof(winDropFiles{}); got != 20 {
		t.Fatalf("sizeof(winDropFiles) = %d, want 20", got)
	}
	if got := unsafe.Sizeof(winFormatEtc{}); got != 32 {
		t.Fatalf("sizeof(winFormatEtc) = %d, want 32", got)
	}
	if got := unsafe.Sizeof(winStgMedium{}); got != 24 {
		t.Fatalf("sizeof(winStgMedium) = %d, want 24", got)
	}
}

func TestWin32BuildDropFilesPayload(t *testing.T) {
	paths := []string{`C:\work\notes\doc 1.txt`, `D:\notes\café.md`}
	raw := buildDropFilesPayload(paths)

	hdr := *(*winDropFiles)(unsafe.Pointer(&raw[0]))
	if hdr.pFiles != 20 || hdr.fWide != 1 {
		t.Fatalf("DROPFILES header = %+v, want pFiles=20 fWide=1", hdr)
	}

	u16 := make([]uint16, (len(raw)-20)/2)
	for i := range u16 {
		u16[i] = uint16(raw[20+i*2]) | uint16(raw[20+i*2+1])<<8
	}
	var decoded []string
	start := 0
	for i, c := range u16 {
		if c == 0 {
			if i == start {
				break
			}
			decoded = append(decoded, string(utf16.Decode(u16[start:i])))
			start = i + 1
		}
	}
	if len(decoded) != 2 || decoded[0] != paths[0] || decoded[1] != paths[1] {
		t.Fatalf("decoded paths = %q, want %q", decoded, paths)
	}
}

func TestWin32COMDataObjectAndDropSource(t *testing.T) {
	src := newCOMDropSource()
	srcPtr := uintptr(unsafe.Pointer(src))
	defer dropSourceRelease(srcPtr)

	if got := dropSourceQueryContinue(srcPtr, 1, uintptr(mkLButton)); got != comDragDropSCancel {
		t.Fatalf("escape QueryContinue = 0x%x, want CANCEL", got)
	}
	if got := dropSourceQueryContinue(srcPtr, 0, 0); got != comDragDropSDrop {
		t.Fatalf("button-up QueryContinue = 0x%x, want DROP", got)
	}
	if got := dropSourceQueryContinue(srcPtr, 0, uintptr(mkLButton)); got != comSOk {
		t.Fatalf("button-down QueryContinue = 0x%x, want S_OK", got)
	}
	if got := dropSourceGiveFeedback(srcPtr, uintptr(dropEffectCpy)); got != comDragDropSDefaultCurs {
		t.Fatalf("GiveFeedback = 0x%x, want USEDEFAULTCURSORS", got)
	}

	obj := newCOMDataObject([]string{`C:\temp\a.txt`})
	objPtr := uintptr(unsafe.Pointer(obj))
	defer dataObjectRelease(objPtr)

	goodFmt := winFormatEtc{cfFormat: cfHDrop, dwAspect: dvaspectCont, lindex: -1, tymed: tymedHGlobal}
	badFmt := winFormatEtc{cfFormat: cfUnicodeText, dwAspect: dvaspectCont, lindex: -1, tymed: tymedHGlobal}
	badAspect := winFormatEtc{cfFormat: cfHDrop, dwAspect: 2, lindex: -1, tymed: tymedHGlobal}
	badLindex := winFormatEtc{cfFormat: cfHDrop, dwAspect: dvaspectCont, lindex: 0, tymed: tymedHGlobal}
	if got := dataObjectQueryGetData(objPtr, uintptr(unsafe.Pointer(&goodFmt))); got != comSOk {
		t.Fatalf("QueryGetData(CF_HDROP) = 0x%x, want S_OK", got)
	}
	if got := dataObjectQueryGetData(objPtr, uintptr(unsafe.Pointer(&badFmt))); got != comDvEFormatEtc {
		t.Fatalf("QueryGetData(CF_UNICODETEXT) = 0x%x, want DV_E_FORMATETC", got)
	}
	if got := dataObjectQueryGetData(objPtr, uintptr(unsafe.Pointer(&badAspect))); got != comDvEFormatEtc {
		t.Fatalf("QueryGetData(bad dwAspect) = 0x%x, want DV_E_FORMATETC", got)
	}
	if got := dataObjectQueryGetData(objPtr, uintptr(unsafe.Pointer(&badLindex))); got != comDvEFormatEtc {
		t.Fatalf("QueryGetData(bad lindex) = 0x%x, want DV_E_FORMATETC", got)
	}

	// GetData must zero *pMed on error.
	errMed := winStgMedium{tymed: 99, data: 0xdeadbeef, pUnkForRelease: 0x1234}
	if got := dataObjectGetData(objPtr, uintptr(unsafe.Pointer(&badAspect)), uintptr(unsafe.Pointer(&errMed))); got != comDvEFormatEtc {
		t.Fatalf("GetData(bad dwAspect) = 0x%x, want DV_E_FORMATETC", got)
	}
	if errMed != (winStgMedium{}) {
		t.Fatalf("GetData did not zero STGMEDIUM on error: %+v", errMed)
	}

	var med winStgMedium
	if got := dataObjectGetData(objPtr, uintptr(unsafe.Pointer(&goodFmt)), uintptr(unsafe.Pointer(&med))); got != comSOk {
		t.Fatalf("GetData = 0x%x, want S_OK", got)
	}
	if med.tymed != tymedHGlobal || med.data == 0 {
		t.Fatalf("STGMEDIUM = %+v, want HGLOBAL", med)
	}
	pGlobalFree.Call(med.data)

	var enumPtr uintptr
	if got := dataObjectEnumFormatEtc(objPtr, uintptr(datagetDir), uintptr(unsafe.Pointer(&enumPtr))); got != comSOk || enumPtr == 0 {
		t.Fatalf("EnumFormatEtc = (0x%x, 0x%x)", got, enumPtr)
	}
	defer enumFmtRelease(enumPtr)

	const upperGarbage = uintptr(0xdeadbeef) << 32
	if got := dropSourceQueryContinue(srcPtr, upperGarbage, uintptr(mkLButton)); got != comSOk {
		t.Fatalf("QueryContinue(upper-32-bit garbage fEscape=0) = 0x%x, want S_OK", got)
	}

	var outFmt winFormatEtc
	var fetched uint32
	if got := enumFmtNext(enumPtr, upperGarbage|1, uintptr(unsafe.Pointer(&outFmt)), uintptr(unsafe.Pointer(&fetched))); got != comSOk || fetched != 1 || outFmt.cfFormat != cfHDrop {
		t.Fatalf("EnumFormatEtc.Next(upperGarbage|1) = (0x%x, %d, %+v)", got, fetched, outFmt)
	}
	if got := enumFmtNext(enumPtr, upperGarbage|1, uintptr(unsafe.Pointer(&outFmt)), uintptr(unsafe.Pointer(&fetched))); got != comSFalse || fetched != 0 {
		t.Fatalf("second Next = (0x%x, %d), want (S_FALSE, 0)", got, fetched)
	}
	enumFmtReset(enumPtr)
	if got := enumFmtSkip(enumPtr, upperGarbage); got != comSOk {
		t.Fatalf("Skip(upperGarbage|0) = 0x%x, want S_OK", got)
	}
	if got := enumFmtSkip(enumPtr, upperGarbage|1); got != comSOk {
		t.Fatalf("Skip(upperGarbage|1) = 0x%x, want S_OK", got)
	}
}

func TestWin32OleInitNeedsUninit(t *testing.T) {
	const rpcEChangedMode = uintptr(0x80010106)
	cases := []struct {
		name string
		hr   uintptr
		want bool
	}{
		{"S_OK", comSOk, true},
		{"S_FALSE", comSFalse, true},
		{"RPC_E_CHANGED_MODE", rpcEChangedMode, false},
		{"E_OUTOFMEMORY", comEOutOfMemory, false},
		{"E_POINTER", comEPointer, false},
	}
	for _, tc := range cases {
		if got := oleInitNeedsUninit(tc.hr); got != tc.want {
			t.Errorf("%s: oleInitNeedsUninit(0x%x) = %v, want %v", tc.name, tc.hr, got, tc.want)
		}
	}

	// doDragDropResultOK compares low 32 bits even if upper bits carry register garbage.
	const upperGarbage = uintptr(0xdeadbeef) << 32
	for _, hr := range []uintptr{comSOk, comDragDropSDrop, comDragDropSCancel, upperGarbage | comDragDropSDrop, upperGarbage | comDragDropSCancel} {
		if !doDragDropResultOK(hr) {
			t.Errorf("doDragDropResultOK(0x%x) = false, want true", hr)
		}
	}
	if doDragDropResultOK(comEOutOfMemory) {
		t.Error("doDragDropResultOK(E_OUTOFMEMORY) = true, want false")
	}
}

func TestWin32DragOutReentrancyGuard(t *testing.T) {
	b, c := newCaptureTestBackend(t)
	origEvt := gui.Event{
		Type:        gui.EventMouseDown,
		MouseX:      42,
		MouseY:      99,
		MouseButton: gui.MouseLeft,
	}
	b.plat.evt = origEvt
	b.plat.inDragOut = true

	// Messages pumped by DoDragDrop's modal loop must not re-enter
	// EventFn or overwrite b.plat.evt.
	for _, msg := range []uintptr{
		wmMouseMove,
		wmLButtonUp,
		wmKeyDown,
		wmCaptureChanged,
		wmKillFocus,
		wmClose,
	} {
		if _, handled := b.routeMessage(msg, 0, 0); handled {
			t.Errorf("msg 0x%x was handled during inDragOut, want deferred to DefWindowProc", msg)
		}
	}
	if b.plat.evt != origEvt {
		t.Fatalf("b.plat.evt clobbered during inDragOut: got %+v, want %+v", b.plat.evt, origEvt)
	}
	if c.moves != 0 || c.ups != 0 || c.cancels != 0 {
		t.Fatalf("inDragOut dispatched events into MouseLock: %+v", *c)
	}
	if b.plat.w.CloseRequested() {
		t.Fatal("wmClose during inDragOut should not dispatch close request")
	}
}

func TestWin32PrepareFileDragReleasesCaptureAndMouseLock(t *testing.T) {
	b, c := newCaptureTestBackend(t)
	b.plat.capturing = true
	b.plat.buttonsDown = 1 << gui.MouseLeft

	prepareWin32FileDrag(b)

	if b.plat.capturing {
		t.Error("capturing still set after prepareWin32FileDrag")
	}
	if b.plat.buttonsDown != 0 {
		t.Errorf("buttonsDown = %d, want 0", b.plat.buttonsDown)
	}
	if c.cancels != 1 {
		t.Errorf("MouseLock Cancel count = %d, want 1", c.cancels)
	}
	// Subsequent move must no longer drive the cancelled MouseLock.
	moveForTest(b)
	if c.moves != 0 {
		t.Errorf("MouseLock still received %d moves after prepareWin32FileDrag", c.moves)
	}
}
