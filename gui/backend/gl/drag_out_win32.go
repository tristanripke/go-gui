//go:build windows && !js

package gl

import (
	"errors"
	"fmt"
	"runtime"
	"sync"
	"sync/atomic"
	"syscall"
	"unicode/utf16"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Windows OS file drag-out via OLE DoDragDrop with pure-Go COM vtables
// (IDropSource + IDataObject + IEnumFORMATETC serving CF_HDROP).
// Zero cgo; works on windows/amd64 and windows/arm64 via syscall.NewCallback.

var (
	ole32            = windows.NewLazySystemDLL("ole32.dll")
	pOleInitialize   = ole32.NewProc("OleInitialize")
	pOleUninitialize = ole32.NewProc("OleUninitialize")
	pDoDragDrop      = ole32.NewProc("DoDragDrop")
	pGlobalFree      = kernel32.NewProc("GlobalFree")
)

const (
	cfHDrop       uint16 = 15
	dvaspectCont  uint32 = 1
	tymedHGlobal  uint32 = 1
	gmemZeroInit         = 0x0040
	dropEffectCpy uint32 = 1
	mkLButton     uint32 = 0x0001
	datagetDir    uint32 = 1

	comSOk                  uintptr = 0x00000000
	comSFalse               uintptr = 0x00000001
	comDragDropSDrop        uintptr = 0x00040100
	comDragDropSCancel      uintptr = 0x00040101
	comDragDropSDefaultCurs uintptr = 0x00040102
	comENotImpl             uintptr = 0x80004001
	comENoInterface         uintptr = 0x80004002
	comEPointer             uintptr = 0x80004003
	comEOutOfMemory         uintptr = 0x8007000E
	comDvEFormatEtc         uintptr = 0x80040064
)

var (
	iidIDropSource    = windows.GUID{Data1: 0x00000121, Data2: 0x0000, Data3: 0x0000, Data4: [8]byte{0xC0, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x46}}
	iidIDataObject    = windows.GUID{Data1: 0x0000010E, Data2: 0x0000, Data3: 0x0000, Data4: [8]byte{0xC0, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x46}}
	iidIEnumFORMATETC = windows.GUID{Data1: 0x00000103, Data2: 0x0000, Data3: 0x0000, Data4: [8]byte{0xC0, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x46}}
)

// winDropFiles mirrors Win32 DROPFILES (20 bytes).
type winDropFiles struct {
	pFiles uint32
	ptX    int32
	ptY    int32
	fNC    int32
	fWide  int32
}

// winFormatEtc mirrors Win32 FORMATETC (32 bytes on 64-bit).
type winFormatEtc struct {
	cfFormat uint16
	_        [6]byte
	ptd      uintptr
	dwAspect uint32
	lindex   int32
	tymed    uint32
	_        [4]byte
}

// winStgMedium mirrors Win32 STGMEDIUM (24 bytes on 64-bit).
type winStgMedium struct {
	tymed          uint32
	_              [4]byte
	data           uintptr
	pUnkForRelease uintptr
}

// buildDropFilesPayload builds the raw DROPFILES + UTF-16LE
// double-NUL-terminated path list bytes for CF_HDROP.
func buildDropFilesPayload(paths []string) []byte {
	var chars []uint16
	for _, p := range paths {
		if p == "" {
			continue
		}
		chars = append(chars, utf16.Encode([]rune(p))...)
		chars = append(chars, 0)
	}
	chars = append(chars, 0) // terminating NUL

	hdrSize := int(unsafe.Sizeof(winDropFiles{}))
	buf := make([]byte, hdrSize+len(chars)*2)
	hdr := winDropFiles{
		pFiles: uint32(hdrSize),
		fWide:  1,
	}
	copy(buf[:hdrSize], unsafe.Slice((*byte)(unsafe.Pointer(&hdr)), hdrSize))
	for i, c := range chars {
		off := hdrSize + i*2
		buf[off] = byte(c)
		buf[off+1] = byte(c >> 8)
	}
	return buf
}

// buildDropFilesHGlobal allocates a moveable HGLOBAL containing a
// CF_HDROP DROPFILES block for paths.
func buildDropFilesHGlobal(paths []string) (uintptr, error) {
	payload := buildDropFilesPayload(paths)
	hMem, _, _ := pGlobalAlloc.Call(gmemMoveable|gmemZeroInit, uintptr(len(payload)))
	if hMem == 0 {
		return 0, errors.New("gl: GlobalAlloc failed for CF_HDROP")
	}
	ptr, _, _ := pGlobalLock.Call(hMem)
	if ptr == 0 {
		pGlobalFree.Call(hMem)
		return 0, errors.New("gl: GlobalLock failed for CF_HDROP")
	}
	pRtlMoveMemory.Call(ptr, uintptr(unsafe.Pointer(&payload[0])), uintptr(len(payload)))
	pGlobalUnlock.Call(hMem)
	return hMem, nil
}

// --- Pure-Go COM objects (pinned by activeDragRegistry during DoDragDrop) ---

var (
	dragComOnce       sync.Once
	dropSourceVtbl    [5]uintptr
	dataObjectVtbl    [12]uintptr
	enumFormatEtcVtbl [7]uintptr

	dragObjMu   sync.Mutex
	dragObjRefs = map[uintptr]any{}
)

func pinDragCOM(ptr uintptr, obj any) {
	dragObjMu.Lock()
	dragObjRefs[ptr] = obj
	dragObjMu.Unlock()
}

func unpinDragCOM(ptr uintptr) {
	dragObjMu.Lock()
	delete(dragObjRefs, ptr)
	dragObjMu.Unlock()
}

type comDropSource struct {
	vtbl *uintptr
	refs atomic.Int32
}

type comDataObject struct {
	vtbl  *uintptr
	refs  atomic.Int32
	paths []string
}

type comEnumFormatEtc struct {
	vtbl *uintptr
	refs atomic.Int32
	idx  int32
}

func initDragCOMVtables() {
	dragComOnce.Do(func() {
		dropSourceVtbl = [5]uintptr{
			syscall.NewCallback(dropSourceQueryInterface),
			syscall.NewCallback(dropSourceAddRef),
			syscall.NewCallback(dropSourceRelease),
			syscall.NewCallback(dropSourceQueryContinue),
			syscall.NewCallback(dropSourceGiveFeedback),
		}
		dataObjectVtbl = [12]uintptr{
			syscall.NewCallback(dataObjectQueryInterface),
			syscall.NewCallback(dataObjectAddRef),
			syscall.NewCallback(dataObjectRelease),
			syscall.NewCallback(dataObjectGetData),
			syscall.NewCallback(dataObjectNotImpl3), // GetDataHere
			syscall.NewCallback(dataObjectQueryGetData),
			syscall.NewCallback(dataObjectNotImpl3), // GetCanonicalFormatEtc
			syscall.NewCallback(dataObjectNotImpl4), // SetData
			syscall.NewCallback(dataObjectEnumFormatEtc),
			syscall.NewCallback(dataObjectNotImpl5), // DAdvise
			syscall.NewCallback(dataObjectNotImpl2), // DUnadvise
			syscall.NewCallback(dataObjectNotImpl2), // EnumDAdvise
		}
		enumFormatEtcVtbl = [7]uintptr{
			syscall.NewCallback(enumFmtQueryInterface),
			syscall.NewCallback(enumFmtAddRef),
			syscall.NewCallback(enumFmtRelease),
			syscall.NewCallback(enumFmtNext),
			syscall.NewCallback(enumFmtSkip),
			syscall.NewCallback(enumFmtReset),
			syscall.NewCallback(enumFmtClone),
		}
	})
}

func newCOMDropSource() *comDropSource {
	initDragCOMVtables()
	s := &comDropSource{vtbl: &dropSourceVtbl[0]}
	s.refs.Store(1)
	pinDragCOM(uintptr(unsafe.Pointer(s)), s)
	return s
}

func newCOMDataObject(paths []string) *comDataObject {
	initDragCOMVtables()
	d := &comDataObject{vtbl: &dataObjectVtbl[0], paths: paths}
	d.refs.Store(1)
	pinDragCOM(uintptr(unsafe.Pointer(d)), d)
	return d
}

func newCOMEnumFormatEtc(idx int32) *comEnumFormatEtc {
	initDragCOMVtables()
	e := &comEnumFormatEtc{vtbl: &enumFormatEtcVtbl[0], idx: idx}
	e.refs.Store(1)
	pinDragCOM(uintptr(unsafe.Pointer(e)), e)
	return e
}

func comGUIDEqual(ptr uintptr, want *windows.GUID) bool {
	if ptr == 0 {
		return false
	}
	return *(*windows.GUID)(ptrFromLParam(ptr)) == *want
}

func dropSourceQueryInterface(this, riid, ppv uintptr) uintptr {
	if ppv == 0 {
		return comEPointer
	}
	if comGUIDEqual(riid, &iidIUnknown) || comGUIDEqual(riid, &iidIDropSource) {
		*(*uintptr)(ptrFromLParam(ppv)) = this
		dropSourceAddRef(this)
		return comSOk
	}
	*(*uintptr)(ptrFromLParam(ppv)) = 0
	return comENoInterface
}

func dropSourceAddRef(this uintptr) uintptr {
	s := (*comDropSource)(ptrFromLParam(this))
	return uintptr(s.refs.Add(1))
}

func dropSourceRelease(this uintptr) uintptr {
	s := (*comDropSource)(ptrFromLParam(this))
	n := s.refs.Add(-1)
	if n <= 0 {
		unpinDragCOM(this)
		return 0
	}
	return uintptr(n)
}

func dropSourceQueryContinue(_, fEscapePressed, grfKeyState uintptr) uintptr {
	if uint32(fEscapePressed) != 0 {
		return comDragDropSCancel
	}
	if uint32(grfKeyState)&mkLButton == 0 {
		return comDragDropSDrop
	}
	return comSOk
}

func dropSourceGiveFeedback(_, _ uintptr) uintptr {
	return comDragDropSDefaultCurs
}

func dataObjectQueryInterface(this, riid, ppv uintptr) uintptr {
	if ppv == 0 {
		return comEPointer
	}
	if comGUIDEqual(riid, &iidIUnknown) || comGUIDEqual(riid, &iidIDataObject) {
		*(*uintptr)(ptrFromLParam(ppv)) = this
		dataObjectAddRef(this)
		return comSOk
	}
	*(*uintptr)(ptrFromLParam(ppv)) = 0
	return comENoInterface
}

func dataObjectAddRef(this uintptr) uintptr {
	d := (*comDataObject)(ptrFromLParam(this))
	return uintptr(d.refs.Add(1))
}

func dataObjectRelease(this uintptr) uintptr {
	d := (*comDataObject)(ptrFromLParam(this))
	n := d.refs.Add(-1)
	if n <= 0 {
		unpinDragCOM(this)
		return 0
	}
	return uintptr(n)
}

func dataObjectAccepts(pFmt uintptr) bool {
	if pFmt == 0 {
		return false
	}
	fmtEtc := (*winFormatEtc)(ptrFromLParam(pFmt))
	return fmtEtc.cfFormat == cfHDrop &&
		fmtEtc.dwAspect == dvaspectCont &&
		fmtEtc.lindex == -1 &&
		fmtEtc.tymed&tymedHGlobal != 0
}

func dataObjectQueryGetData(_, pFmt uintptr) uintptr {
	if dataObjectAccepts(pFmt) {
		return comSOk
	}
	return comDvEFormatEtc
}

func dataObjectGetData(this, pFmt, pMed uintptr) uintptr {
	if pMed == 0 {
		return comEPointer
	}
	med := (*winStgMedium)(ptrFromLParam(pMed))
	*med = winStgMedium{}
	if !dataObjectAccepts(pFmt) {
		return comDvEFormatEtc
	}
	d := (*comDataObject)(ptrFromLParam(this))
	hMem, err := buildDropFilesHGlobal(d.paths)
	if err != nil {
		return comEOutOfMemory
	}
	med.tymed = tymedHGlobal
	med.data = hMem
	med.pUnkForRelease = 0
	return comSOk
}

func dataObjectEnumFormatEtc(_, dwDirection, ppEnum uintptr) uintptr {
	if ppEnum == 0 {
		return comEPointer
	}
	if uint32(dwDirection) != datagetDir {
		*(*uintptr)(ptrFromLParam(ppEnum)) = 0
		return comENotImpl
	}
	e := newCOMEnumFormatEtc(0)
	*(*uintptr)(ptrFromLParam(ppEnum)) = uintptr(unsafe.Pointer(e))
	return comSOk
}

func dataObjectNotImpl2(_, _ uintptr) uintptr          { return comENotImpl }
func dataObjectNotImpl3(_, _, _ uintptr) uintptr       { return comENotImpl }
func dataObjectNotImpl4(_, _, _, _ uintptr) uintptr    { return comENotImpl }
func dataObjectNotImpl5(_, _, _, _, _ uintptr) uintptr { return comENotImpl }

func enumFmtQueryInterface(this, riid, ppv uintptr) uintptr {
	if ppv == 0 {
		return comEPointer
	}
	if comGUIDEqual(riid, &iidIUnknown) || comGUIDEqual(riid, &iidIEnumFORMATETC) {
		*(*uintptr)(ptrFromLParam(ppv)) = this
		enumFmtAddRef(this)
		return comSOk
	}
	*(*uintptr)(ptrFromLParam(ppv)) = 0
	return comENoInterface
}

func enumFmtAddRef(this uintptr) uintptr {
	e := (*comEnumFormatEtc)(ptrFromLParam(this))
	return uintptr(e.refs.Add(1))
}

func enumFmtRelease(this uintptr) uintptr {
	e := (*comEnumFormatEtc)(ptrFromLParam(this))
	n := e.refs.Add(-1)
	if n <= 0 {
		unpinDragCOM(this)
		return 0
	}
	return uintptr(n)
}

func enumFmtNext(this, celt, rgelt, pceltFetched uintptr) uintptr {
	e := (*comEnumFormatEtc)(ptrFromLParam(this))
	if rgelt == 0 {
		return comEPointer
	}
	want := uint32(celt)
	var fetched uint32
	if want > 0 && e.idx == 0 {
		dst := (*winFormatEtc)(ptrFromLParam(rgelt))
		*dst = winFormatEtc{
			cfFormat: cfHDrop,
			dwAspect: dvaspectCont,
			lindex:   -1,
			tymed:    tymedHGlobal,
		}
		e.idx = 1
		fetched = 1
	}
	if pceltFetched != 0 {
		*(*uint32)(ptrFromLParam(pceltFetched)) = fetched
	}
	if fetched == want {
		return comSOk
	}
	return comSFalse
}

func enumFmtSkip(this, celt uintptr) uintptr {
	e := (*comEnumFormatEtc)(ptrFromLParam(this))
	n := uint32(celt)
	if n == 0 {
		return comSOk
	}
	if e.idx == 0 && n == 1 {
		e.idx = 1
		return comSOk
	}
	e.idx = 1
	return comSFalse
}

func enumFmtReset(this uintptr) uintptr {
	e := (*comEnumFormatEtc)(ptrFromLParam(this))
	e.idx = 0
	return comSOk
}

func enumFmtClone(this, ppEnum uintptr) uintptr {
	if ppEnum == 0 {
		return comEPointer
	}
	e := (*comEnumFormatEtc)(ptrFromLParam(this))
	cp := newCOMEnumFormatEtc(e.idx)
	*(*uintptr)(ptrFromLParam(ppEnum)) = uintptr(unsafe.Pointer(cp))
	return comSOk
}

// oleInitNeedsUninit reports whether an OleInitialize HRESULT succeeded
// (S_OK or S_FALSE) and therefore must be balanced by OleUninitialize.
// Failure codes such as RPC_E_CHANGED_MODE (0x80010106) must NOT call
// OleUninitialize.
func oleInitNeedsUninit(hr uintptr) bool {
	code := uint32(hr)
	return code == uint32(comSOk) || code == uint32(comSFalse)
}

// prepareWin32FileDrag releases Win32 mouse capture and cancels any
// active gui MouseLock before entering OLE DoDragDrop. DoDragDrop runs
// its own modal loop and consumes the button-up, so capture and
// MouseLock would otherwise remain stranded after the drag ends.
func prepareWin32FileDrag(b *Backend) {
	b.plat.capturing = false
	b.plat.buttonsDown = 0
	pReleaseCapture.Call()
	if b.plat.w != nil {
		b.plat.w.MouseCancel()
	}
}

func doDragDropResultOK(hr uintptr) bool {
	code := uint32(hr)
	return code == uint32(comDragDropSDrop) ||
		code == uint32(comDragDropSCancel) ||
		code == uint32(comSOk)
}

// StartFileDrag implements gui's optional nativeFileDrag hook on Windows.
func (n *nativePlatform) StartFileDrag(paths []string) error {
	if n.b == nil || n.b.plat.hwnd == 0 {
		return errors.New("gl: StartFileDrag requires an active window")
	}
	if n.b.plat.inDragOut {
		return errors.New("gl: StartFileDrag already in progress")
	}

	// COM STA (OleInitialize / DoDragDrop / OleUninitialize) is OS-thread affine.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	hrInit, _, _ := pOleInitialize.Call(0)
	if !oleInitNeedsUninit(hrInit) {
		return fmt.Errorf("gl: OleInitialize failed: 0x%08x", uint32(hrInit))
	}
	defer pOleUninitialize.Call()

	prepareWin32FileDrag(n.b)

	// Guard against nested wndProc re-entrancy while DoDragDrop pumps a
	// modal message loop, preserving b.plat.evt for the outer EventFn.
	savedEvt := n.b.plat.evt
	n.b.plat.inDragOut = true
	defer func() {
		n.b.plat.inDragOut = false
		n.b.plat.evt = savedEvt
	}()

	src := newCOMDropSource()
	obj := newCOMDataObject(paths)
	defer func() {
		dropSourceRelease(uintptr(unsafe.Pointer(src)))
		dataObjectRelease(uintptr(unsafe.Pointer(obj)))
	}()

	var effect uint32
	hr, _, _ := pDoDragDrop.Call(
		uintptr(unsafe.Pointer(obj)),
		uintptr(unsafe.Pointer(src)),
		uintptr(dropEffectCpy),
		uintptr(unsafe.Pointer(&effect)),
	)
	runtime.KeepAlive(src)
	runtime.KeepAlive(obj)
	if !doDragDropResultOK(hr) {
		return fmt.Errorf("gl: DoDragDrop failed: 0x%08x", uint32(hr))
	}
	return nil
}
