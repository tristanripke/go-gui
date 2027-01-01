//go:build windows && !js && (amd64 || arm64)

package gl

import (
	"runtime"
	"strings"
	"syscall"
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/go-gui-org/go-gui/gui"
)

//go:uintptrescapes
func comCall(obj uintptr, slot int, args ...uintptr) uintptr {
	vtbl := *(*uintptr)(ptrFromLParam(obj))
	fn := *(*uintptr)(ptrFromLParam(vtbl + uintptr(slot)*unsafe.Sizeof(uintptr(0))))
	all := append([]uintptr{obj}, args...)
	r, _, _ := syscall.SyscallN(fn, all...)
	return r
}

func TestUIATextPatternSupport(t *testing.T) {
	if !uiaSupports(gui.AccessRoleTextField, ifaceText) {
		t.Fatal("AccessRoleTextField must support ifaceText")
	}
	if !uiaSupports(gui.AccessRoleTextArea, ifaceText) {
		t.Fatal("AccessRoleTextArea must support ifaceText")
	}
	if uiaSupports(gui.AccessRoleButton, ifaceText) {
		t.Fatal("AccessRoleButton must not support ifaceText")
	}
}

func TestExpandAndStepTextUnits(t *testing.T) {
	runes := []rune("hello world\nsecond line")
	s, e := expandRangeByUnit(runes, 7, 7, textUnitWord)
	if got := string(runes[s:e]); got != "world" {
		t.Fatalf("word expand = %q, want %q", got, "world")
	}
	s, e = expandRangeByUnit(runes, 7, 7, textUnitLine)
	if got := string(runes[s:e]); got != "hello world\n" {
		t.Fatalf("line expand = %q, want %q", got, "hello world\n")
	}
	pos, moved := stepUnitOffset(runes, 0, textUnitLine, 1)
	if moved != 1 || pos != 12 {
		t.Fatalf("step line = (%d, %d), want (12, 1)", pos, moved)
	}
	ns, ne, moved := moveRangeByUnit(runes, 0, 5, textUnitWord, 1)
	if moved != 1 || string(runes[ns:ne]) != "world" {
		t.Fatalf("nonempty word move = (%d,%d,%d) %q, want world", ns, ne, moved, string(runes[ns:ne]))
	}
	abc := []rune("abc")
	ns, ne, moved = moveRangeByUnit(abc, 2, 3, textUnitCharacter, 1)
	if moved != 0 || ns != 2 || ne != 3 {
		t.Fatalf("moving last char forward = (%d,%d,%d), want (2,3,0)", ns, ne, moved)
	}
	sub := rangeBoundingRect("hello world", 0, 5, uiaRect{left: 10, top: 20, width: 400, height: 200}, 1)
	if sub.width >= 400 || sub.height >= 200 {
		t.Fatalf("sub-range bounding rect should not fill whole control: %+v", sub)
	}
	visEnd := visibleRuneEnd(strings.Repeat("line\n", 40), uiaRect{left: 0, top: 0, width: 200, height: 54}, 1)
	if visEnd >= len(strings.Repeat("line\n", 40)) {
		t.Fatalf("visibleRuneEnd = %d should clip 40 lines inside 54px height", visEnd)
	}
}

func TestUIATextCOMOperations(t *testing.T) {
	longText := strings.Repeat("Zettelblock Überprüfung 😀 ", 450)
	var setValueCalls []string
	var setSelCalls [][2]int
	var focusCalls []int

	p := newUIAProvider(0, func(action, index int) {
		if action == gui.A11yActionFocus {
			focusCalls = append(focusCalls, index)
		}
	})
	p.setText = func(_ int, next string) { setValueCalls = append(setValueCalls, next) }
	p.setSel = func(_, start, end int) { setSelCalls = append(setSelCalls, [2]int{start, end}) }
	defer p.destroy()

	p.sync([]gui.A11yNode{
		{
			Role:         gui.AccessRoleTextArea,
			Label:        "Editor",
			Value:        longText,
			TextSelStart: 12,
			TextSelEnd:   23,
			X:            10,
			Y:            20,
			W:            400,
			H:            200,
			ParentIdx:    -1,
		},
		{
			Role:      gui.AccessRoleTextField,
			Label:     "ReadOnly",
			Value:     "locked",
			State:     gui.AccessStateReadOnly,
			X:         10,
			Y:         230,
			W:         200,
			H:         30,
			ParentIdx: -1,
		},
		{
			Role:         gui.AccessRoleHeading,
			Label:        "Static",
			NonFocusable: true,
			X:            10,
			Y:            270,
			W:            100,
			H:            20,
			ParentIdx:    -1,
		},
	}, 0, 1)

	textObj := p.elems[0].ptr(ifaceText)

	// DocumentRange -> GetText(-1) returns full >10k Unicode text without truncation.
	var docRange uintptr
	if hr := comCall(textObj, 7, uintptr(unsafe.Pointer(&docRange))); hr != sOK || docRange == 0 {
		t.Fatalf("get_DocumentRange hr=%#x range=%#x", hr, docRange)
	}
	defer comCall(docRange, 2)

	var bstr uintptr
	if hr := comCall(docRange, 12, ^uintptr(0), uintptr(unsafe.Pointer(&bstr))); hr != sOK || bstr == 0 {
		t.Fatalf("GetText(-1) hr=%#x bstr=%#x", hr, bstr)
	}
	gotText := uiaReadUTF16Ptr(bstr)
	pSysFreeString.Call(bstr)
	if gotText != longText {
		t.Fatalf("GetText(-1) len=%d, want %d", len(gotText), len(longText))
	}

	// FindText forward case-insensitive.
	needleUTF16, _ := windows.UTF16PtrFromString("überprüfung")
	var foundRange uintptr
	if hr := comCall(docRange, 8, uintptr(unsafe.Pointer(needleUTF16)), 0, 1, uintptr(unsafe.Pointer(&foundRange))); hr != sOK || foundRange == 0 {
		t.Fatalf("FindText hr=%#x range=%#x", hr, foundRange)
	}
	defer comCall(foundRange, 2)

	// Select updates selection and dispatches setSel without duplicate A11yActionFocus.
	if hr := comCall(foundRange, 16); hr != sOK {
		t.Fatalf("Select hr=%#x", hr)
	}
	if len(setSelCalls) != 1 || setSelCalls[0][0] != 12 || setSelCalls[0][1] != 23 {
		t.Fatalf("setSelCalls = %v, want [[12 23]]", setSelCalls)
	}
	if len(focusCalls) != 0 {
		t.Fatalf("Select unexpectedly dispatched duplicate A11yActionFocus: %v", focusCalls)
	}

	// Foreign COM pointer must be rejected safely by Compare / CompareEndpoints / MoveEndpointByRange.
	var fake [4]uintptr
	var eq int32 = 1
	if hr := comCall(docRange, 4, uintptr(unsafe.Pointer(&fake[0])), uintptr(unsafe.Pointer(&eq))); hr != sOK || eq != 0 {
		t.Fatalf("Compare(foreign) hr=%#x eq=%d, want S_OK and 0", hr, eq)
	}
	var cmp int32
	if hr := comCall(docRange, 5, textEndpointStart, uintptr(unsafe.Pointer(&fake[0])), textEndpointStart, uintptr(unsafe.Pointer(&cmp))); hr != eInvalidArg {
		t.Fatalf("CompareEndpoints(foreign) hr=%#x, want E_INVALIDARG", hr)
	}
	if hr := comCall(docRange, 15, textEndpointStart, uintptr(unsafe.Pointer(&fake[0])), textEndpointStart); hr != eInvalidArg {
		t.Fatalf("MoveEndpointByRange(foreign) hr=%#x, want E_INVALIDARG", hr)
	}

	// RangeFromPoint native x64 ABI check (slot 6: RCX=this, RDX=&UiaPoint, R8=&outRange).
	if runtime.GOARCH == "amd64" {
		pt := uiaPoint{x: 210, y: 120}
		var ptRange uintptr
		if hr := comCall(textObj, 6, uintptr(unsafe.Pointer(&pt)), uintptr(unsafe.Pointer(&ptRange))); hr != sOK || ptRange == 0 {
			t.Fatalf("RangeFromPoint hr=%#x range=%#x", hr, ptRange)
		}
		rg, ok := lookupUIATextRange(ptRange)
		if !ok || rg.start == 0 {
			t.Fatalf("RangeFromPoint offset = %v (ok=%v), want nonzero offset near center", rg, ok)
		}
		comCall(ptRange, 2)
	}

	// IValueProvider::SetValue writable dispatches setText without optimistically
	// mutating p.nodes[0].Value (p.sync owns node values); read-only refuses.
	valObj := p.elems[0].ptr(ifaceValue)
	newVal, _ := windows.UTF16PtrFromString("updated")
	if hr := comCall(valObj, 3, uintptr(unsafe.Pointer(newVal))); hr != sOK {
		t.Fatalf("SetValue(writable) hr=%#x", hr)
	}
	if len(setValueCalls) != 1 || setValueCalls[0] != "updated" {
		t.Fatalf("setValueCalls = %v", setValueCalls)
	}
	p.mu.Lock()
	gotNodeVal := p.nodes[0].Value
	p.mu.Unlock()
	if gotNodeVal != longText {
		t.Fatalf("SetValue optimistically mutated p.nodes[0].Value before sync (len=%d, want %d)", len(gotNodeVal), len(longText))
	}
	roObj := p.elems[1].ptr(ifaceValue)
	if hr := comCall(roObj, 3, uintptr(unsafe.Pointer(newVal))); hr != uiaInvalidOperation {
		t.Fatalf("SetValue(readonly) hr=%#x, want uiaInvalidOperation", hr)
	}

	// SetFocus refuses non-focusable element, and accepts fragment root.
	nonFocusFrag := p.elems[2].ptr(ifaceFragment)
	if hr := comCall(nonFocusFrag, 7); hr != uiaInvalidOperation {
		t.Fatalf("SetFocus(non-focusable) hr=%#x, want uiaInvalidOperation", hr)
	}
	if hr := comCall(p.root.ptr(ifaceFragment), 7); hr != sOK {
		t.Fatalf("SetFocus(root) hr=%#x, want sOK", hr)
	}

	// FindAttribute and GetAttributeValue reject nil out-pointers and report
	// UiaGetReservedNotSupportedValue (VT_UNKNOWN) for unsupported attributes.
	if hr := comCall(docRange, 7, 40000, 0, 0, 0); hr != ePointer {
		t.Fatalf("FindAttribute(nil) hr=%#x, want ePointer", hr)
	}
	if hr := comCall(docRange, 9, 40000, 0); hr != ePointer {
		t.Fatalf("GetAttributeValue(nil) hr=%#x, want ePointer", hr)
	}
	var attrVal variant
	if hr := comCall(docRange, 9, 40000, uintptr(unsafe.Pointer(&attrVal))); hr != sOK {
		t.Fatalf("GetAttributeValue hr=%#x, want sOK", hr)
	}
	if pUiaGetReservedNotSupportedValue.Find() == nil {
		if attrVal.vt != vtUnknown || attrVal.val == 0 {
			t.Fatalf("GetAttributeValue variant = {vt:%d val:%#x}, want vtUnknown non-zero", attrVal.vt, attrVal.val)
		}
		comCall(uintptr(attrVal.val), 2)
	}
}

func TestUIATextBSTRSurrogateTruncation(t *testing.T) {
	cases := []struct {
		name   string
		input  string
		maxLen int
		want   string
	}{
		{"zero_cap", "😀a", 0, ""},
		{"cut_mid_surrogate", "😀a", 1, ""},
		{"keep_full_surrogate", "😀a", 2, "😀"},
		{"ascii_then_mid_surrogate", "a😀b", 2, "a"},
		{"ascii_then_full_surrogate", "a😀b", 3, "a😀"},
		{"two_emojis_keep_first", "😀😁", 2, "😀"},
		{"two_emojis_mid_second", "😀😁", 3, "😀"},
		{"two_emojis_keep_both", "😀😁", 4, "😀😁"},
		{"negative_unlimited", "café😀", -1, "café😀"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			bstr := uiaTextBSTR(tc.input, tc.maxLen)
			if bstr == 0 {
				t.Fatalf("uiaTextBSTR(%q, %d) returned nil BSTR", tc.input, tc.maxLen)
			}
			got := uiaReadUTF16Ptr(bstr)
			pSysFreeString.Call(bstr)
			if got != tc.want {
				t.Fatalf("uiaTextBSTR(%q, %d) = %q, want %q", tc.input, tc.maxLen, got, tc.want)
			}
		})
	}
}

func TestUIATextScrollIntoViewBackwardsSelAndRefcounts(t *testing.T) {
	var setSelCalls [][2]int
	p := newUIAProvider(0, nil)
	p.setTextCallbacks(nil, func(_, start, end int) {
		setSelCalls = append(setSelCalls, [2]int{start, end})
	})
	defer p.destroy()

	// Backwards selection [5, 3] on "café😀!" represents "é😀".
	p.sync([]gui.A11yNode{
		{
			Role:         gui.AccessRoleTextField,
			Label:        "Input",
			Value:        "café😀!",
			TextSelStart: 5,
			TextSelEnd:   3,
			X:            0,
			Y:            0,
			W:            200,
			H:            30,
			ParentIdx:    -1,
		},
	}, 0, 1)

	elem := p.elems[0]
	textObj := elem.ptr(ifaceText)

	// GetSelection must normalize backwards selection [5, 3] into [3, 5] ("é😀").
	var sa uintptr
	if hr := comCall(textObj, 3, uintptr(unsafe.Pointer(&sa))); hr != sOK || sa == 0 {
		t.Fatalf("GetSelection hr=%#x sa=%#x", hr, sa)
	}
	pSafeArrayGetElement := oleaut32.NewProc("SafeArrayGetElement")
	var idx0 int32
	var selRange uintptr
	if hr, _, _ := pSafeArrayGetElement.Call(sa, uintptr(unsafe.Pointer(&idx0)), uintptr(unsafe.Pointer(&selRange))); hr != sOK || selRange == 0 {
		pSafeArrayDestroy.Call(sa)
		t.Fatalf("SafeArrayGetElement hr=%#x selRange=%#x", hr, selRange)
	}
	var selBSTR uintptr
	if hr := comCall(selRange, 12, ^uintptr(0), uintptr(unsafe.Pointer(&selBSTR))); hr != sOK || selBSTR == 0 {
		comCall(selRange, 2)
		pSafeArrayDestroy.Call(sa)
		t.Fatalf("GetSelection range GetText hr=%#x", hr)
	}
	gotSelText := uiaReadUTF16Ptr(selBSTR)
	pSysFreeString.Call(selBSTR)
	comCall(selRange, 2)
	pSafeArrayDestroy.Call(sa)
	if gotSelText != "é😀" {
		t.Fatalf("GetSelection text = %q, want %q", gotSelText, "é😀")
	}

	// ScrollIntoView on a different range [0, 3] must NOT clobber selection or invoke setSel.
	rg := newUIATextRange(elem, 0, 3)
	if hr := comCall(rg.ptr(), 19, 1); hr != sOK {
		t.Fatalf("ScrollIntoView hr=%#x, want S_OK", hr)
	}
	rg.release()
	if len(setSelCalls) != 0 {
		t.Fatalf("ScrollIntoView invoked setSel: %v", setSelCalls)
	}
	p.mu.Lock()
	gotS, gotE := p.nodes[0].TextSelStart, p.nodes[0].TextSelEnd
	p.mu.Unlock()
	if gotS != 5 || gotE != 3 {
		t.Fatalf("ScrollIntoView clobbered selection to (%d, %d), want (5, 3)", gotS, gotE)
	}

	// rangeSliceToSafeArray error path (pp == 0) must release all ranges and elem refs.
	refsBefore := elem.refs.Load()
	leaked := newUIATextRange(elem, 0, 1)
	if hr := rangeSliceToSafeArray([]*uiaTextRange{leaked}, 0); hr != ePointer {
		t.Fatalf("rangeSliceToSafeArray(pp=0) hr=%#x, want E_POINTER", hr)
	}
	if gotRefs := elem.refs.Load(); gotRefs != refsBefore {
		t.Fatalf("elem refs after error = %d, want %d (ref leak)", gotRefs, refsBefore)
	}

	// Dead element must be rejected under p.mu after sync replaces it.
	oldElem := elem
	oldElem.addRef()
	defer oldElem.release()
	p.sync([]gui.A11yNode{
		{
			Role:      gui.AccessRoleButton,
			Label:     "Replaced",
			ParentIdx: -1,
		},
	}, -1, 1)
	if hr := p.setTextValue(oldElem, "stale"); hr != uiaElementNotAvailable {
		t.Fatalf("setTextValue on dead element hr=%#x, want UIA_E_ELEMENTNOTAVAILABLE", hr)
	}
	if hr := p.setTextSelection(oldElem, 0, 1); hr != uiaElementNotAvailable {
		t.Fatalf("setTextSelection on dead element hr=%#x, want UIA_E_ELEMENTNOTAVAILABLE", hr)
	}
}
