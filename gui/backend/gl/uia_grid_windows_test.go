//go:build windows && !js && (amd64 || arm64)

package gl

import (
	"syscall"
	"testing"
	"unsafe"

	"github.com/go-gui-org/go-gui/gui"
)

//go:uintptrescapes
func uiaCallVtbl(obj uintptr, slot int, args ...uintptr) uintptr {
	vtbl := *(*uintptr)(ptrFromLParam(obj))
	fn := *(*uintptr)(ptrFromLParam(vtbl + uintptr(slot)*unsafe.Sizeof(uintptr(0))))
	all := make([]uintptr, 0, len(args)+1)
	all = append(all, obj)
	all = append(all, args...)
	r, _, _ := syscall.SyscallN(fn, all...)
	return r
}

func TestUIAGridAndTablePatterns(t *testing.T) {
	p := newUIAProvider(0, nil)
	defer p.destroy()

	nodes := []gui.A11yNode{
		{
			Role: gui.AccessRoleGrid, Label: "Sheet", ParentIdx: -1,
			ChildrenStart: 1, ChildrenCount: 4,
			HasGrid: true, RowCount: 2, ColCount: 2,
		},
		{
			Role: gui.AccessRoleColumnHeader, Label: "Name", ParentIdx: 0,
			HasGrid: true, RowIndex: 0, ColIndex: 0, RowSpan: 1, ColSpan: 1,
		},
		{
			Role: gui.AccessRoleColumnHeader, Label: "Value", ParentIdx: 0,
			HasGrid: true, RowIndex: 0, ColIndex: 1, RowSpan: 1, ColSpan: 1,
		},
		{
			Role: gui.AccessRoleRowHeader, Label: "R1", ParentIdx: 0,
			HasGrid: true, RowIndex: 1, ColIndex: 0, RowSpan: 1, ColSpan: 1,
		},
		{
			Role: gui.AccessRoleGridCell, Label: "42", ParentIdx: 0,
			HasGrid: true, RowIndex: 1, ColIndex: 1, RowSpan: 1, ColSpan: 1,
		},
	}
	p.sync(nodes, -1, 1)

	gridElem := p.elems[0]
	cellElem := p.elems[4]

	// IGridProvider via GetPatternProvider(10006).
	var gridPat uintptr
	if hr := uiaCallVtbl(gridElem.ptr(ifaceSimple), 4, 10006, uintptr(unsafe.Pointer(&gridPat))); hr != sOK || gridPat == 0 {
		t.Fatalf("GetPatternProvider(Grid) hr=%#x ptr=%#x", hr, gridPat)
	}
	defer uiaCallVtbl(gridPat, 2) // Release

	var rows, cols int32
	if hr := uiaCallVtbl(gridPat, 4, uintptr(unsafe.Pointer(&rows))); hr != sOK || rows != 2 {
		t.Fatalf("get_RowCount hr=%#x rows=%d, want 2", hr, rows)
	}
	if hr := uiaCallVtbl(gridPat, 5, uintptr(unsafe.Pointer(&cols))); hr != sOK || cols != 2 {
		t.Fatalf("get_ColumnCount hr=%#x cols=%d, want 2", hr, cols)
	}

	cellRefsBefore := cellElem.refs.Load()
	var gotItem uintptr
	if hr := uiaCallVtbl(gridPat, 3, 1, 1, uintptr(unsafe.Pointer(&gotItem))); hr != sOK || gotItem != cellElem.ptr(ifaceSimple) {
		t.Fatalf("GetItem(1,1) hr=%#x got=%#x want=%#x", hr, gotItem, cellElem.ptr(ifaceSimple))
	}
	if got := cellElem.refs.Load(); got != cellRefsBefore+1 {
		t.Fatalf("GetItem refcount = %d, want %d", got, cellRefsBefore+1)
	}
	uiaCallVtbl(gotItem, 2) // Release
	if got := cellElem.refs.Load(); got != cellRefsBefore {
		t.Fatalf("refcount after Release = %d, want %d", got, cellRefsBefore)
	}

	// Out-of-bounds GetItem returns E_INVALIDARG.
	var badItem uintptr
	if hr := uiaCallVtbl(gridPat, 3, 5, 0, uintptr(unsafe.Pointer(&badItem))); hr != eInvalidArg || badItem != 0 {
		t.Fatalf("GetItem(5,0) hr=%#x ptr=%#x, want E_INVALIDARG", hr, badItem)
	}

	// IGridItemProvider via GetPatternProvider(10007).
	var itemPat uintptr
	if hr := uiaCallVtbl(cellElem.ptr(ifaceSimple), 4, 10007, uintptr(unsafe.Pointer(&itemPat))); hr != sOK || itemPat == 0 {
		t.Fatalf("GetPatternProvider(GridItem) hr=%#x ptr=%#x", hr, itemPat)
	}
	defer uiaCallVtbl(itemPat, 2)

	var r, c, rs, cs int32
	var containing uintptr
	gridRefsBefore := gridElem.refs.Load()
	uiaCallVtbl(itemPat, 3, uintptr(unsafe.Pointer(&r)))
	uiaCallVtbl(itemPat, 4, uintptr(unsafe.Pointer(&c)))
	uiaCallVtbl(itemPat, 5, uintptr(unsafe.Pointer(&rs)))
	uiaCallVtbl(itemPat, 6, uintptr(unsafe.Pointer(&cs)))
	uiaCallVtbl(itemPat, 7, uintptr(unsafe.Pointer(&containing)))
	if r != 1 || c != 1 || rs != 1 || cs != 1 {
		t.Fatalf("GridItem = (%d,%d) span (%d,%d), want (1,1) span (1,1)", r, c, rs, cs)
	}
	if containing != gridElem.ptr(ifaceSimple) {
		t.Fatalf("ContainingGrid = %#x, want %#x", containing, gridElem.ptr(ifaceSimple))
	}
	if got := gridElem.refs.Load(); got != gridRefsBefore+1 {
		t.Fatalf("ContainingGrid refcount = %d, want %d", got, gridRefsBefore+1)
	}
	uiaCallVtbl(containing, 2)
	if got := gridElem.refs.Load(); got != gridRefsBefore {
		t.Fatalf("ContainingGrid refcount after Release = %d, want %d", got, gridRefsBefore)
	}

	// ITableProvider and ITableItemProvider headers via COM SAFEARRAYs balance refs.
	hdrRefsBefore := [3]int32{p.elems[1].refs.Load(), p.elems[2].refs.Load(), p.elems[3].refs.Load()}
	var tablePat uintptr
	if hr := uiaCallVtbl(gridElem.ptr(ifaceSimple), 4, 10012, uintptr(unsafe.Pointer(&tablePat))); hr != sOK || tablePat == 0 {
		t.Fatalf("GetPatternProvider(Table) hr=%#x ptr=%#x", hr, tablePat)
	}
	defer uiaCallVtbl(tablePat, 2)
	var sa uintptr
	if hr := uiaCallVtbl(tablePat, 4, uintptr(unsafe.Pointer(&sa))); hr != sOK || sa == 0 {
		t.Fatalf("GetColumnHeaders hr=%#x sa=%#x", hr, sa)
	}
	pSafeArrayDestroy.Call(sa)
	if hr := uiaCallVtbl(tablePat, 3, uintptr(unsafe.Pointer(&sa))); hr != sOK || sa == 0 {
		t.Fatalf("GetRowHeaders hr=%#x sa=%#x", hr, sa)
	}
	pSafeArrayDestroy.Call(sa)

	var tableItemPat uintptr
	if hr := uiaCallVtbl(cellElem.ptr(ifaceSimple), 4, 10013, uintptr(unsafe.Pointer(&tableItemPat))); hr != sOK || tableItemPat == 0 {
		t.Fatalf("GetPatternProvider(TableItem) hr=%#x ptr=%#x", hr, tableItemPat)
	}
	defer uiaCallVtbl(tableItemPat, 2)
	if hr := uiaCallVtbl(tableItemPat, 4, uintptr(unsafe.Pointer(&sa))); hr != sOK || sa == 0 {
		t.Fatalf("GetColumnHeaderItems hr=%#x sa=%#x", hr, sa)
	}
	pSafeArrayDestroy.Call(sa)
	if hr := uiaCallVtbl(tableItemPat, 3, uintptr(unsafe.Pointer(&sa))); hr != sOK || sa == 0 {
		t.Fatalf("GetRowHeaderItems hr=%#x sa=%#x", hr, sa)
	}
	pSafeArrayDestroy.Call(sa)

	for i, elem := range []*uiaElement{p.elems[1], p.elems[2], p.elems[3]} {
		if got := elem.refs.Load(); got != hdrRefsBefore[i] {
			t.Fatalf("header[%d] refcount = %d after SafeArrayDestroy, want %d", i, got, hdrRefsBefore[i])
		}
	}

	// Direct helper checks (releasing refs acquired under p.mu).
	colHdrs, ok := p.gridHeaders(gridElem, gui.AccessRoleColumnHeader)
	if !ok || len(colHdrs) != 2 || colHdrs[0] != p.elems[1] || colHdrs[1] != p.elems[2] {
		t.Fatalf("gridHeaders(col) = (%v, %v), want [1, 2]", colHdrs, ok)
	}
	for _, h := range colHdrs {
		h.release()
	}
	rowHdrs, ok := p.gridHeaders(gridElem, gui.AccessRoleRowHeader)
	if !ok || len(rowHdrs) != 1 || rowHdrs[0] != p.elems[3] {
		t.Fatalf("gridHeaders(row) = (%v, %v), want [3]", rowHdrs, ok)
	}
	for _, h := range rowHdrs {
		h.release()
	}
	cellColHdrs, ok := p.gridCellHeaders(cellElem, gui.AccessRoleColumnHeader)
	if !ok || len(cellColHdrs) != 1 || cellColHdrs[0] != p.elems[2] {
		t.Fatalf("gridCellHeaders(col) = (%v, %v), want [2]", cellColHdrs, ok)
	}
	for _, h := range cellColHdrs {
		h.release()
	}
	cellRowHdrs, ok := p.gridCellHeaders(cellElem, gui.AccessRoleRowHeader)
	if !ok || len(cellRowHdrs) != 1 || cellRowHdrs[0] != p.elems[3] {
		t.Fatalf("gridCellHeaders(row) = (%v, %v), want [3]", cellRowHdrs, ok)
	}
	for _, h := range cellRowHdrs {
		h.release()
	}
}

func TestUIAGridDeadElementRejectedUnderLock(t *testing.T) {
	p := newUIAProvider(0, nil)
	defer p.destroy()

	p.sync([]gui.A11yNode{
		{
			Role: gui.AccessRoleGrid, Label: "OldGrid", ParentIdx: -1,
			ChildrenStart: 1, ChildrenCount: 1,
			HasGrid: true, RowCount: 1, ColCount: 1,
		},
		{
			Role: gui.AccessRoleGridCell, Label: "OldCell", ParentIdx: 0,
			HasGrid: true, RowIndex: 0, ColIndex: 0, RowSpan: 1, ColSpan: 1,
		},
	}, -1, 1)

	oldGrid := p.elems[0]
	oldCell := p.elems[1]
	oldGrid.addRef()
	oldCell.addRef()
	defer oldGrid.release()
	defer oldCell.release()

	// Replace tree with unrelated nodes at the same indices 0 and 1.
	p.sync([]gui.A11yNode{
		{Role: gui.AccessRoleButton, Label: "Unrelated0", ParentIdx: -1},
		{Role: gui.AccessRoleButton, Label: "Unrelated1", ParentIdx: -1},
	}, -1, 1)

	if item, _, alive := p.gridItemAt(oldGrid, 0, 0); alive || item != nil {
		t.Fatalf("gridItemAt on dead grid = (%v, alive=%v), want (nil, false)", item, alive)
	}
	if _, _, alive := p.gridDimensions(oldGrid); alive {
		t.Fatal("gridDimensions on dead grid reported alive=true")
	}
	if hdrs, alive := p.gridHeaders(oldGrid, gui.AccessRoleColumnHeader); alive || len(hdrs) != 0 {
		t.Fatalf("gridHeaders on dead grid = (%v, alive=%v), want (nil, false)", hdrs, alive)
	}
	if hdrs, alive := p.gridCellHeaders(oldCell, gui.AccessRoleColumnHeader); alive || len(hdrs) != 0 {
		t.Fatalf("gridCellHeaders on dead cell = (%v, alive=%v), want (nil, false)", hdrs, alive)
	}
	var outPtr uintptr
	if hr := uiaCallVtbl(oldCell.ptr(ifaceGridItem), 7, uintptr(unsafe.Pointer(&outPtr))); hr != uiaElementNotAvailable || outPtr != 0 {
		t.Fatalf("get_ContainingGrid on dead cell hr=%#x ptr=%#x, want UIA_E_ELEMENTNOTAVAILABLE", hr, outPtr)
	}
}
