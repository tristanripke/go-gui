//go:build windows && !js && (amd64 || arm64)

package gl

import (
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/go-gui-org/go-gui/gui"
)

var pUiaGetReservedNotSupportedValue = uiaCore.NewProc("UiaGetReservedNotSupportedValue")

//nolint:gocyclo,cyclop,maintidx // COM vtable built once for ITextProvider and ITextRangeProvider
func initUIATextVtbls(
	vtbl func(methods ...uintptr) []uintptr,
	alive func(this uintptr) (*uiaElement, uintptr),
	withNode func(this uintptr, fn func(*gui.A11yNode) uintptr) uintptr,
) {
	cb := syscall.NewCallback

	uiaTextRangeVtbl = []uintptr{
		cb(func(this, riid, pp uintptr) uintptr { // QueryInterface
			if pp == 0 {
				return ePointer
			}
			*(*uintptr)(ptrFromLParam(pp)) = 0
			if riid == 0 {
				return eInvalidArg
			}
			r := uiaRangeOf(this)
			iid := *(*windows.GUID)(ptrFromLParam(riid))
			if iid == iidIUnknown || iid == iidTextRangeProvider {
				r.addRef()
				*(*uintptr)(ptrFromLParam(pp)) = r.ptr()
				return sOK
			}
			return eNoInterface
		}),
		cb(func(this uintptr) uintptr { return uintptr(uiaRangeOf(this).addRef()) }),
		cb(func(this uintptr) uintptr { return uintptr(uiaRangeOf(this).release()) }),
		cb(func(this, pp uintptr) uintptr { // Clone
			if pp == 0 {
				return ePointer
			}
			*(*uintptr)(ptrFromLParam(pp)) = 0
			r := uiaRangeOf(this)
			if r.elem.dead.Load() {
				return uiaElementNotAvailable
			}
			r.mu.Lock()
			s, e := r.start, r.end
			r.mu.Unlock()
			clone := newUIATextRange(r.elem, s, e)
			*(*uintptr)(ptrFromLParam(pp)) = clone.ptr()
			return sOK
		}),
		cb(func(this, other, pp uintptr) uintptr { // Compare
			if pp == 0 {
				return ePointer
			}
			b, ok := lookupUIATextRange(other)
			if !ok {
				return setBool(pp, false)
			}
			a := uiaRangeOf(this)
			if a == b {
				return setBool(pp, true)
			}
			a.mu.Lock()
			as, ae := a.start, a.end
			a.mu.Unlock()
			b.mu.Lock()
			bs, be := b.start, b.end
			b.mu.Unlock()
			return setBool(pp, a.elem == b.elem && as == bs && ae == be)
		}),
		cb(func(this, ep, target, targetEp, pp uintptr) uintptr { // CompareEndpoints
			if pp == 0 {
				return ePointer
			}
			b, ok := lookupUIATextRange(target)
			if !ok {
				return eInvalidArg
			}
			a := uiaRangeOf(this)
			if a.elem != b.elem {
				return eInvalidArg
			}
			a.mu.Lock()
			av := a.start
			if ep == textEndpointEnd {
				av = a.end
			}
			a.mu.Unlock()
			b.mu.Lock()
			bv := b.start
			if targetEp == textEndpointEnd {
				bv = b.end
			}
			b.mu.Unlock()
			return setInt32(pp, int32(av-bv))
		}),
		cb(func(this, unit uintptr) uintptr { // ExpandToEnclosingUnit
			r := uiaRangeOf(this)
			text, ok := r.runes()
			if !ok {
				return uiaElementNotAvailable
			}
			r.mu.Lock()
			r.start, r.end = expandRangeByUnit(text, r.start, r.end, int(int32(unit)))
			r.mu.Unlock()
			return sOK
		}),
		cb(func(_, _, _, _, pp uintptr) uintptr { // FindAttribute
			if pp == 0 {
				return ePointer
			}
			*(*uintptr)(ptrFromLParam(pp)) = 0
			return sOK
		}),
		cb(func(this, textBSTR, backward, ignoreCase, pp uintptr) uintptr { // FindText
			if pp == 0 {
				return ePointer
			}
			*(*uintptr)(ptrFromLParam(pp)) = 0
			r := uiaRangeOf(this)
			text, ok := r.runes()
			if !ok {
				return uiaElementNotAvailable
			}
			needle := uiaReadUTF16Ptr(textBSTR)
			r.mu.Lock()
			s, e := clampRange(r.start, r.end, len(text))
			r.mu.Unlock()
			ms, me, found := findTextInRange(text, s, e, needle, backward != 0, ignoreCase != 0)
			if !found {
				return sOK
			}
			match := newUIATextRange(r.elem, ms, me)
			*(*uintptr)(ptrFromLParam(pp)) = match.ptr()
			return sOK
		}),
		cb(func(_, _, pp uintptr) uintptr { // GetAttributeValue
			if pp == 0 {
				return ePointer
			}
			v := (*variant)(ptrFromLParam(pp))
			*v = variant{vt: vtEmpty}
			if pUiaGetReservedNotSupportedValue.Find() == nil {
				var unk uintptr
				hr, _, _ := pUiaGetReservedNotSupportedValue.Call(uintptr(unsafe.Pointer(&unk)))
				if int32(hr) >= 0 && unk != 0 {
					*v = variant{vt: vtUnknown, val: uint64(unk)}
				}
			}
			return sOK
		}),
		cb(func(this, pp uintptr) uintptr { // GetBoundingRectangles
			if pp == 0 {
				return ePointer
			}
			*(*uintptr)(ptrFromLParam(pp)) = 0
			r := uiaRangeOf(this)
			n, _, ok := r.elem.p.node(r.elem)
			if !ok {
				return uiaElementNotAvailable
			}
			r.mu.Lock()
			s, e := r.start, r.end
			r.mu.Unlock()
			r.elem.p.mu.Lock()
			scale := r.elem.p.scale
			r.elem.p.mu.Unlock()
			ox, oy := r.elem.p.clientOrigin()
			bounds := rangeBoundingRect(n.Value, s, e, r.elem.p.screenRect(&n, scale, ox, oy), scale)
			return rectToSafeArray(bounds, pp)
		}),
		cb(func(this, pp uintptr) uintptr { // GetEnclosingElement
			if pp == 0 {
				return ePointer
			}
			*(*uintptr)(ptrFromLParam(pp)) = 0
			r := uiaRangeOf(this)
			if r.elem.dead.Load() {
				return uiaElementNotAvailable
			}
			return out(pp, r.elem, ifaceSimple)
		}),
		cb(func(this, maxLen, pp uintptr) uintptr { // GetText
			if pp == 0 {
				return ePointer
			}
			*(*uintptr)(ptrFromLParam(pp)) = 0
			r := uiaRangeOf(this)
			text, ok := r.runes()
			if !ok {
				return uiaElementNotAvailable
			}
			r.mu.Lock()
			s, e := clampRange(r.start, r.end, len(text))
			r.mu.Unlock()
			b := uiaTextBSTR(string(text[s:e]), int(int32(maxLen)))
			if b == 0 {
				return 0x8007000E
			}
			*(*uintptr)(ptrFromLParam(pp)) = b
			return sOK
		}),
		cb(func(this, unit, count, pp uintptr) uintptr { // Move
			if pp == 0 {
				return ePointer
			}
			r := uiaRangeOf(this)
			text, ok := r.runes()
			if !ok {
				return uiaElementNotAvailable
			}
			r.mu.Lock()
			ns, ne, moved := moveRangeByUnit(text, r.start, r.end, int(int32(unit)), int(int32(count)))
			r.start, r.end = ns, ne
			r.mu.Unlock()
			return setInt32(pp, int32(moved))
		}),
		cb(func(this, ep, unit, count, pp uintptr) uintptr { // MoveEndpointByUnit
			if pp == 0 {
				return ePointer
			}
			r := uiaRangeOf(this)
			text, ok := r.runes()
			if !ok {
				return uiaElementNotAvailable
			}
			r.mu.Lock()
			var moved int
			if ep == textEndpointStart {
				r.start, moved = stepUnitOffset(text, r.start, int(int32(unit)), int(int32(count)))
				if r.start > r.end {
					r.end = r.start
				}
			} else {
				r.end, moved = stepUnitOffset(text, r.end, int(int32(unit)), int(int32(count)))
				if r.end < r.start {
					r.start = r.end
				}
			}
			r.mu.Unlock()
			return setInt32(pp, int32(moved))
		}),
		cb(func(this, ep, target, targetEp uintptr) uintptr { // MoveEndpointByRange
			b, ok := lookupUIATextRange(target)
			if !ok {
				return eInvalidArg
			}
			a := uiaRangeOf(this)
			if a.elem != b.elem {
				return eInvalidArg
			}
			var val int
			if a == b {
				a.mu.Lock()
				val = a.start
				if targetEp == textEndpointEnd {
					val = a.end
				}
				if ep == textEndpointStart {
					a.start = val
					if a.start > a.end {
						a.end = a.start
					}
				} else {
					a.end = val
					if a.end < a.start {
						a.start = a.end
					}
				}
				a.mu.Unlock()
				return sOK
			}
			b.mu.Lock()
			val = b.start
			if targetEp == textEndpointEnd {
				val = b.end
			}
			b.mu.Unlock()
			a.mu.Lock()
			if ep == textEndpointStart {
				a.start = val
				if a.start > a.end {
					a.end = a.start
				}
			} else {
				a.end = val
				if a.end < a.start {
					a.start = a.end
				}
			}
			a.mu.Unlock()
			return sOK
		}),
		cb(func(this uintptr) uintptr { // Select
			r := uiaRangeOf(this)
			r.mu.Lock()
			s, e := r.start, r.end
			r.mu.Unlock()
			return r.elem.p.setTextSelection(r.elem, s, e)
		}),
		cb(func(uintptr) uintptr { return uiaInvalidOperation }), // AddToSelection
		cb(func(uintptr) uintptr { return uiaInvalidOperation }), // RemoveFromSelection
		cb(func(this, _ uintptr) uintptr { // ScrollIntoView
			r := uiaRangeOf(this)
			if r.elem.dead.Load() {
				return uiaElementNotAvailable
			}
			if _, _, ok := r.elem.p.node(r.elem); !ok {
				return uiaElementNotAvailable
			}
			return sOK
		}),
		cb(func(_, pp uintptr) uintptr { // GetChildren
			if pp == 0 {
				return ePointer
			}
			*(*uintptr)(ptrFromLParam(pp)) = 0
			sa, _, _ := pSafeArrayCreateVector.Call(vtUnknown, 0, 0)
			if sa == 0 {
				return 0x8007000E
			}
			*(*uintptr)(ptrFromLParam(pp)) = sa
			return sOK
		}),
	}

	uiaVtbls[ifaceText] = vtbl(
		cb(func(this, pp uintptr) uintptr { // GetSelection
			if pp == 0 {
				return ePointer
			}
			*(*uintptr)(ptrFromLParam(pp)) = 0
			e, hr := alive(this)
			if e == nil {
				return hr
			}
			n, _, ok := e.p.node(e)
			if !ok {
				return uiaElementNotAvailable
			}
			s, end := normalizeRange(n.TextSelStart, n.TextSelEnd, len([]rune(n.Value)))
			rg := newUIATextRange(e, s, end)
			return rangeSliceToSafeArray([]*uiaTextRange{rg}, pp)
		}),
		cb(func(this, pp uintptr) uintptr { // GetVisibleRanges
			if pp == 0 {
				return ePointer
			}
			*(*uintptr)(ptrFromLParam(pp)) = 0
			e, hr := alive(this)
			if e == nil {
				return hr
			}
			n, _, ok := e.p.node(e)
			if !ok {
				return uiaElementNotAvailable
			}
			if n.W <= 0 || n.H <= 0 {
				return rangeSliceToSafeArray(nil, pp)
			}
			e.p.mu.Lock()
			scale := e.p.scale
			e.p.mu.Unlock()
			ox, oy := e.p.clientOrigin()
			end := visibleRuneEnd(n.Value, e.p.screenRect(&n, scale, ox, oy), scale)
			rg := newUIATextRange(e, 0, end)
			return rangeSliceToSafeArray([]*uiaTextRange{rg}, pp)
		}),
		cb(func(this, _, pp uintptr) uintptr { // RangeFromChild
			if pp == 0 {
				return ePointer
			}
			*(*uintptr)(ptrFromLParam(pp)) = 0
			e, hr := alive(this)
			if e == nil {
				return hr
			}
			rg := newUIATextRange(e, 0, 0)
			*(*uintptr)(ptrFromLParam(pp)) = rg.ptr()
			return sOK
		}),
		makeRangeFromPointMethod(alive), // RangeFromPoint
		cb(func(this, pp uintptr) uintptr { // get_DocumentRange
			if pp == 0 {
				return ePointer
			}
			*(*uintptr)(ptrFromLParam(pp)) = 0
			e, hr := alive(this)
			if e == nil {
				return hr
			}
			n, _, ok := e.p.node(e)
			if !ok {
				return uiaElementNotAvailable
			}
			rg := newUIATextRange(e, 0, len([]rune(n.Value)))
			*(*uintptr)(ptrFromLParam(pp)) = rg.ptr()
			return sOK
		}),
		cb(func(this, pp uintptr) uintptr { // get_SupportedTextSelection
			return withNode(this, func(_ *gui.A11yNode) uintptr {
				return setInt32(pp, supportedTextSelectionSingle)
			})
		}),
	)
}
