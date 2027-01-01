//go:build windows && !js && (amd64 || arm64)

package gl

import (
	"math"
	"strings"
	"sync"
	"sync/atomic"
	"unicode"
	"unicode/utf16"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/go-gui-org/go-gui/gui"
)

const (
	supportedTextSelectionSingle = 1

	textUnitCharacter = 0
	textUnitFormat    = 1
	textUnitWord      = 2
	textUnitLine      = 3
	textUnitParagraph = 4
	textUnitPage      = 5
	textUnitDocument  = 6

	textEndpointStart = 0
	textEndpointEnd   = 1

	utf16HighSurrogateMin = 0xD800
	utf16HighSurrogateMax = 0xDBFF
)

type uiaPoint struct {
	x float64
	y float64
}

var (
	iidTextRangeProvider = mustGUID("{5347ad7b-c355-46f8-aff5-909033582f63}")
	uiaTextRangeVtbl     []uintptr

	uiaTextRangesMu     sync.Mutex
	uiaTextRanges       = map[*uiaTextRange]struct{}{}
	uiaTextRangesByAddr = map[uintptr]*uiaTextRange{}
)

type uiaTextRange struct {
	vtbl  *uintptr
	elem  *uiaElement
	refs  atomic.Int32
	mu    sync.Mutex
	start int
	end   int
}

func newUIATextRange(e *uiaElement, start, end int) *uiaTextRange {
	e.addRef()
	r := &uiaTextRange{
		vtbl:  &uiaTextRangeVtbl[0],
		elem:  e,
		start: start,
		end:   end,
	}
	r.refs.Store(1)
	addr := r.ptr()
	uiaTextRangesMu.Lock()
	uiaTextRanges[r] = struct{}{}
	uiaTextRangesByAddr[addr] = r
	uiaTextRangesMu.Unlock()
	return r
}

func (r *uiaTextRange) ptr() uintptr { return uintptr(unsafe.Pointer(r)) }

func (r *uiaTextRange) addRef() int32 { return r.refs.Add(1) }

func (r *uiaTextRange) release() int32 {
	n := r.refs.Add(-1)
	if n == 0 {
		addr := r.ptr()
		uiaTextRangesMu.Lock()
		delete(uiaTextRanges, r)
		delete(uiaTextRangesByAddr, addr)
		uiaTextRangesMu.Unlock()
		r.elem.release()
	}
	return n
}

func lookupUIATextRange(addr uintptr) (*uiaTextRange, bool) {
	if addr == 0 {
		return nil, false
	}
	uiaTextRangesMu.Lock()
	r, ok := uiaTextRangesByAddr[addr]
	uiaTextRangesMu.Unlock()
	return r, ok
}

func uiaRangeOf(this uintptr) *uiaTextRange {
	r, ok := lookupUIATextRange(this)
	if ok {
		return r
	}
	return (*uiaTextRange)(ptrFromLParam(this))
}

// uiaTextBSTR allocates a BSTR for the complete text without the 8,192-unit
// label cap used for element names.
func uiaTextBSTR(s string, maxLen int) uintptr {
	u := utf16.Encode([]rune(s))
	if maxLen >= 0 && len(u) > maxLen {
		cut := maxLen
		// Only drop a trailing high surrogate so a complete surrogate pair
		// ending at maxLen is kept intact and never split into a lone high.
		if cut > 0 && u[cut-1] >= utf16HighSurrogateMin && u[cut-1] <= utf16HighSurrogateMax {
			cut--
		}
		u = u[:cut]
	}
	var first *uint16
	if len(u) > 0 {
		first = &u[0]
	}
	b, _, _ := pSysAllocStringLen.Call(uintptr(unsafe.Pointer(first)), uintptr(len(u)))
	return b
}

func uiaReadUTF16Ptr(p uintptr) string {
	if p == 0 {
		return ""
	}
	return windows.UTF16PtrToString((*uint16)(ptrFromLParam(p)))
}

func (p *uiaProvider) setTextValue(e *uiaElement, next string) uintptr {
	p.mu.Lock()
	if p.closed || e.dead.Load() || e.idx < 0 || e.idx >= len(p.nodes) {
		p.mu.Unlock()
		return uiaElementNotAvailable
	}
	n := &p.nodes[e.idx]
	if n.State.Has(gui.AccessStateDisabled) {
		p.mu.Unlock()
		return uiaElementNotEnabled
	}
	if n.State.Has(gui.AccessStateReadOnly) {
		p.mu.Unlock()
		return uiaInvalidOperation
	}
	if n.Role != gui.AccessRoleTextField && n.Role != gui.AccessRoleTextArea {
		p.mu.Unlock()
		return uiaInvalidOperation
	}
	idx := e.idx
	cb := p.setText
	p.mu.Unlock()

	// Do not mutate p.nodes[idx].Value or raise UIA value/text-changed events
	// optimistically: password fields must never expose plaintext, and the
	// input pipeline (MaxLength, Mask, PreTextChange, or nil OnTextChanged) may
	// reject or normalize next. p.sync() owns p.nodes updates and events.
	if cb != nil {
		cb(idx, next)
	}
	return sOK
}

func (p *uiaProvider) setTextSelection(e *uiaElement, start, end int) uintptr {
	notify := uiaListening()
	p.mu.Lock()
	if p.closed || e.dead.Load() || e.idx < 0 || e.idx >= len(p.nodes) {
		p.mu.Unlock()
		return uiaElementNotAvailable
	}
	n := &p.nodes[e.idx]
	if n.State.Has(gui.AccessStateDisabled) {
		p.mu.Unlock()
		return uiaElementNotEnabled
	}
	s, en := normalizeRange(start, end, len([]rune(n.Value)))
	changed := n.TextSelStart != s || n.TextSelEnd != en
	n.TextSelStart, n.TextSelEnd = s, en
	idx := e.idx
	cb := p.setSel
	raise := changed && notify
	if raise {
		e.addRef()
	}
	p.mu.Unlock()

	if cb != nil {
		// a11ySetSelectionCallback already moves focus to the control when
		// focusable; do not also dispatch A11yActionFocus.
		cb(idx, s, en)
	}
	if raise {
		p.raise(&uiaEvent{e: e, kind: uiaEvAutomation, id: uiaTextSelectionChangedEvent})
		e.release()
	}
	return sOK
}

func (r *uiaTextRange) runes() ([]rune, bool) {
	n, _, ok := r.elem.p.node(r.elem)
	if !ok {
		return nil, false
	}
	return []rune(n.Value), true
}

func clampRange(start, end, length int) (int, int) {
	if start < 0 {
		start = 0
	}
	if start > length {
		start = length
	}
	if end < start {
		end = start
	}
	if end > length {
		end = length
	}
	return start, end
}

// normalizeRange orders an anchor/active selection (which may be reversed when
// the user selected backwards) into an ascending UIA range clamped to [0, length].
func normalizeRange(start, end, length int) (int, int) {
	if start > end {
		start, end = end, start
	}
	return clampRange(start, end, length)
}

func expandRangeByUnit(text []rune, start, end, unit int) (int, int) {
	n := len(text)
	start, end = clampRange(start, end, n)
	switch unit {
	case textUnitDocument, textUnitPage:
		return 0, n
	case textUnitCharacter:
		if start < n {
			return start, start + 1
		}
		return start, start
	case textUnitLine, textUnitParagraph:
		s := start
		for s > 0 && text[s-1] != '\n' {
			s--
		}
		e := start
		for e < n && text[e] != '\n' {
			e++
		}
		if e < n && text[e] == '\n' {
			e++
		}
		return s, e
	case textUnitWord, textUnitFormat:
		if n == 0 {
			return 0, 0
		}
		pos := start
		if pos >= n {
			pos = n - 1
		}
		isWord := func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' }
		want := isWord(text[pos])
		s := pos
		for s > 0 && isWord(text[s-1]) == want {
			s--
		}
		e := pos + 1
		for e < n && isWord(text[e]) == want {
			e++
		}
		return s, e
	default:
		return start, end
	}
}

func stepUnitOffset(text []rune, pos, unit, count int) (int, int) {
	n := len(text)
	if pos < 0 {
		pos = 0
	}
	if pos > n {
		pos = n
	}
	if count == 0 {
		return pos, 0
	}
	moved := 0
	dir := 1
	steps := count
	if count < 0 {
		dir = -1
		steps = -count
	}
	for range steps {
		next := pos
		switch unit {
		case textUnitDocument, textUnitPage:
			if dir > 0 {
				next = n
			} else {
				next = 0
			}
		case textUnitLine, textUnitParagraph:
			if dir > 0 {
				for next < n && text[next] != '\n' {
					next++
				}
				if next < n {
					next++
				}
			} else {
				if next > 0 && text[next-1] == '\n' {
					next--
				}
				for next > 0 && text[next-1] != '\n' {
					next--
				}
			}
		case textUnitWord, textUnitFormat:
			if dir > 0 {
				for next < n && !unicode.IsSpace(text[next]) {
					next++
				}
				for next < n && unicode.IsSpace(text[next]) {
					next++
				}
			} else {
				for next > 0 && unicode.IsSpace(text[next-1]) {
					next--
				}
				for next > 0 && !unicode.IsSpace(text[next-1]) {
					next--
				}
			}
		default:
			next = min(max(pos+dir, 0), n)
		}
		if next == pos {
			break
		}
		pos = next
		moved += dir
	}
	return pos, moved
}

func moveRangeByUnit(text []rune, start, end, unit, count int) (int, int, int) {
	start, end = clampRange(start, end, len(text))
	if count == 0 {
		return start, end, 0
	}
	nonEmpty := start != end
	pos, moved := stepUnitOffset(text, start, unit, count)
	if !nonEmpty {
		return pos, pos, moved
	}
	if moved == 0 {
		return start, end, 0
	}
	ns, ne := expandRangeByUnit(text, pos, pos, unit)
	if ns == ne && len(text) > 0 && pos == len(text) {
		ns, ne = expandRangeByUnit(text, len(text)-1, len(text)-1, unit)
	}
	if ns == start && ne == end {
		return start, end, 0
	}
	return ns, ne, moved
}

func findTextInRange(text []rune, start, end int, needle string, backward, ignoreCase bool) (int, int, bool) {
	start, end = clampRange(start, end, len(text))
	if needle == "" || start >= end {
		return 0, 0, false
	}
	hay := text[start:end]
	pat := []rune(needle)
	if len(pat) > len(hay) {
		return 0, 0, false
	}
	matchAt := func(off int) bool {
		for i, want := range pat {
			got := hay[off+i]
			if ignoreCase {
				if unicode.ToLower(got) != unicode.ToLower(want) {
					return false
				}
			} else if got != want {
				return false
			}
		}
		return true
	}
	if backward {
		for off := len(hay) - len(pat); off >= 0; off-- {
			if matchAt(off) {
				return start + off, start + off + len(pat), true
			}
		}
		return 0, 0, false
	}
	for off := 0; off <= len(hay)-len(pat); off++ {
		if matchAt(off) {
			return start + off, start + off + len(pat), true
		}
	}
	return 0, 0, false
}

func textMetrics(scale float32) (lineH, charW float64) {
	s := float64(scale)
	if s <= 0 {
		s = 1
	}
	return 18.0 * s, 8.0 * s
}

func pointOffsetInText(value string, rect uiaRect, x, y float64, scale float32) int {
	runes := []rune(value)
	if len(runes) == 0 {
		return 0
	}
	if rect.width <= 0 || rect.height <= 0 {
		return 0
	}
	lineH, charW := textMetrics(scale)
	lines := strings.Split(value, "\n")
	lineIdx := min(max(int(math.Floor((y-rect.top)/lineH)), 0), len(lines)-1)
	offset := 0
	for i := range lineIdx {
		offset += len([]rune(lines[i])) + 1
	}
	lineRunes := len([]rune(lines[lineIdx]))
	col := min(max(int(math.Round((x-rect.left)/charW)), 0), lineRunes)
	return min(offset+col, len(runes))
}

func rangeBoundingRect(value string, start, end int, rect uiaRect, scale float32) uiaRect {
	if rect.width <= 0 || rect.height <= 0 {
		return uiaRect{}
	}
	runes := []rune(value)
	start, end = clampRange(start, end, len(runes))
	lineH, charW := textMetrics(scale)
	startLine, startCol := 0, 0
	for i := range start {
		if runes[i] == '\n' {
			startLine++
			startCol = 0
		} else {
			startCol++
		}
	}
	endLine, endCol := startLine, startCol
	for i := start; i < end; i++ {
		if runes[i] == '\n' {
			endLine++
			endCol = 0
		} else {
			endCol++
		}
	}
	top := rect.top + float64(startLine)*lineH
	if top > rect.top+rect.height {
		top = rect.top + rect.height
	}
	height := float64(endLine-startLine+1) * lineH
	if top+height > rect.top+rect.height {
		height = math.Max(1, rect.top+rect.height-top)
	}
	left := rect.left + float64(startCol)*charW
	if left > rect.left+rect.width {
		left = rect.left + rect.width
	}
	var width float64
	if endLine > startLine {
		width = rect.left + rect.width - left
	} else {
		width = math.Max(1, float64(endCol-startCol)*charW)
		if left+width > rect.left+rect.width {
			width = math.Max(1, rect.left+rect.width-left)
		}
	}
	return uiaRect{left: left, top: top, width: width, height: height}
}

func visibleRuneEnd(value string, rect uiaRect, scale float32) int {
	runes := []rune(value)
	if len(runes) == 0 || rect.width <= 0 || rect.height <= 0 {
		return 0
	}
	lineH, _ := textMetrics(scale)
	maxLines := max(1, int(math.Floor(rect.height/lineH)))
	linesSeen := 1
	for i, r := range runes {
		if r == '\n' {
			linesSeen++
			if linesSeen > maxLines {
				return i
			}
		}
	}
	return len(runes)
}

func uiaRangeFromPointXY(e *uiaElement, x, y float64, pp uintptr) uintptr {
	if pp == 0 {
		return ePointer
	}
	*(*uintptr)(ptrFromLParam(pp)) = 0
	n, _, ok := e.p.node(e)
	if !ok {
		return uiaElementNotAvailable
	}
	e.p.mu.Lock()
	scale := e.p.scale
	e.p.mu.Unlock()
	ox, oy := e.p.clientOrigin()
	rect := e.p.screenRect(&n, scale, ox, oy)
	off := pointOffsetInText(n.Value, rect, x, y, scale)
	rg := newUIATextRange(e, off, off)
	*(*uintptr)(ptrFromLParam(pp)) = rg.ptr()
	return sOK
}

func rangeSliceToSafeArray(ranges []*uiaTextRange, pp uintptr) uintptr {
	releaseAll := func() {
		for i, rg := range ranges {
			if rg != nil {
				rg.release()
				ranges[i] = nil
			}
		}
	}
	if pp == 0 {
		releaseAll()
		return ePointer
	}
	*(*uintptr)(ptrFromLParam(pp)) = 0
	sa, _, _ := pSafeArrayCreateVector.Call(vtUnknown, 0, uintptr(len(ranges)))
	if sa == 0 {
		releaseAll()
		return 0x8007000E
	}
	for i, rg := range ranges {
		idx := int32(i)
		hr, _, _ := pSafeArrayPutElement.Call(sa, uintptr(unsafe.Pointer(&idx)), rg.ptr())
		rg.release()
		ranges[i] = nil
		if hr != sOK {
			releaseAll()
			pSafeArrayDestroy.Call(sa)
			return hr
		}
	}
	*(*uintptr)(ptrFromLParam(pp)) = sa
	return sOK
}

func rectToSafeArray(r uiaRect, pp uintptr) uintptr {
	if pp == 0 {
		return ePointer
	}
	*(*uintptr)(ptrFromLParam(pp)) = 0
	if r.width <= 0 || r.height <= 0 {
		sa, _, _ := pSafeArrayCreateVector.Call(vtR8, 0, 0)
		if sa == 0 {
			return 0x8007000E
		}
		*(*uintptr)(ptrFromLParam(pp)) = sa
		return sOK
	}
	vals := [4]float64{r.left, r.top, r.width, r.height}
	sa, _, _ := pSafeArrayCreateVector.Call(vtR8, 0, 4)
	if sa == 0 {
		return 0x8007000E
	}
	for i := range vals {
		idx := int32(i)
		v := vals[i]
		if hr, _, _ := pSafeArrayPutElement.Call(sa, uintptr(unsafe.Pointer(&idx)), uintptr(unsafe.Pointer(&v))); hr != sOK {
			pSafeArrayDestroy.Call(sa)
			return hr
		}
	}
	*(*uintptr)(ptrFromLParam(pp)) = sa
	return sOK
}
