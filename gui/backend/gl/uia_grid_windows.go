//go:build windows && !js && (amd64 || arm64)

package gl

import (
	"syscall"
	"unsafe"

	"github.com/go-gui-org/go-gui/gui"
)

// initUIAGridVtbls registers the COM vtables for IGridProvider,
// IGridItemProvider, ITableProvider and ITableItemProvider so Windows screen
// readers (Narrator, NVDA, JAWS) can navigate spreadsheets and data grids by
// row/column coordinates and announce column/row headers.
func initUIAGridVtbls(
	vtbl func(...uintptr) []uintptr,
	alive func(uintptr) (*uiaElement, uintptr),
	withNode func(uintptr, func(*gui.A11yNode) uintptr) uintptr,
) {
	cb := syscall.NewCallback

	// IGridProvider: GetItem, get_RowCount, get_ColumnCount.
	uiaVtbls[ifaceGrid] = vtbl(
		cb(func(this, row, col, pp uintptr) uintptr { // GetItem
			if pp == 0 {
				return ePointer
			}
			*(*uintptr)(ptrFromLParam(pp)) = 0
			e, hr := alive(this)
			if e == nil {
				return hr
			}
			r, c := int(int32(row)), int(int32(col))
			item, valid, ok := e.p.gridItemAt(e, r, c)
			if !ok {
				return uiaElementNotAvailable
			}
			if !valid {
				return eInvalidArg
			}
			if item != nil {
				// gridItemAt already called item.addRef() while holding p.mu.
				*(*uintptr)(ptrFromLParam(pp)) = item.ptr(ifaceSimple)
			}
			return sOK
		}),
		cb(func(this, pp uintptr) uintptr { // get_RowCount
			e, hr := alive(this)
			if e == nil {
				return hr
			}
			rows, _, ok := e.p.gridDimensions(e)
			if !ok {
				return uiaElementNotAvailable
			}
			return setInt32(pp, rows)
		}),
		cb(func(this, pp uintptr) uintptr { // get_ColumnCount
			e, hr := alive(this)
			if e == nil {
				return hr
			}
			_, cols, ok := e.p.gridDimensions(e)
			if !ok {
				return uiaElementNotAvailable
			}
			return setInt32(pp, cols)
		}),
	)

	// IGridItemProvider: get_Row, get_Column, get_RowSpan, get_ColumnSpan,
	// get_ContainingGrid.
	uiaVtbls[ifaceGridItem] = vtbl(
		cb(func(this, pp uintptr) uintptr { // get_Row
			return withNode(this, func(n *gui.A11yNode) uintptr {
				return setInt32(pp, int32(n.RowIndex))
			})
		}),
		cb(func(this, pp uintptr) uintptr { // get_Column
			return withNode(this, func(n *gui.A11yNode) uintptr {
				return setInt32(pp, int32(n.ColIndex))
			})
		}),
		cb(func(this, pp uintptr) uintptr { // get_RowSpan
			return withNode(this, func(n *gui.A11yNode) uintptr {
				return setInt32(pp, int32(max(n.RowSpan, 1)))
			})
		}),
		cb(func(this, pp uintptr) uintptr { // get_ColumnSpan
			return withNode(this, func(n *gui.A11yNode) uintptr {
				return setInt32(pp, int32(max(n.ColSpan, 1)))
			})
		}),
		cb(func(this, pp uintptr) uintptr { // get_ContainingGrid
			if pp == 0 {
				return ePointer
			}
			*(*uintptr)(ptrFromLParam(pp)) = 0
			e, hr := alive(this)
			if e == nil {
				return hr
			}
			var grid *uiaElement
			e.p.mu.Lock()
			if e.p.closed || e.dead.Load() || e.idx < 0 || e.idx >= len(e.p.nodes) {
				e.p.mu.Unlock()
				return uiaElementNotAvailable
			}
			if gi := e.p.gridContainerOf(e.idx); gi >= 0 {
				grid = e.p.elems[gi]
				grid.addRef()
			}
			e.p.mu.Unlock()
			if grid != nil {
				*(*uintptr)(ptrFromLParam(pp)) = grid.ptr(ifaceSimple)
			}
			return sOK
		}),
	)

	// ITableProvider: GetRowHeaders, GetColumnHeaders, get_RowOrColumnMajor.
	uiaVtbls[ifaceTable] = vtbl(
		cb(func(this, pp uintptr) uintptr { // GetRowHeaders
			return uiaGridHeaderArray(this, pp, alive, func(e *uiaElement) ([]*uiaElement, bool) {
				return e.p.gridHeaders(e, gui.AccessRoleRowHeader)
			})
		}),
		cb(func(this, pp uintptr) uintptr { // GetColumnHeaders
			return uiaGridHeaderArray(this, pp, alive, func(e *uiaElement) ([]*uiaElement, bool) {
				return e.p.gridHeaders(e, gui.AccessRoleColumnHeader)
			})
		}),
		cb(func(this, pp uintptr) uintptr { // get_RowOrColumnMajor
			return withNode(this, func(_ *gui.A11yNode) uintptr {
				return setInt32(pp, 0) // RowOrColumnMajor_RowMajor
			})
		}),
	)

	// ITableItemProvider: GetRowHeaderItems, GetColumnHeaderItems.
	uiaVtbls[ifaceTableItem] = vtbl(
		cb(func(this, pp uintptr) uintptr { // GetRowHeaderItems
			return uiaGridHeaderArray(this, pp, alive, func(e *uiaElement) ([]*uiaElement, bool) {
				return e.p.gridCellHeaders(e, gui.AccessRoleRowHeader)
			})
		}),
		cb(func(this, pp uintptr) uintptr { // GetColumnHeaderItems
			return uiaGridHeaderArray(this, pp, alive, func(e *uiaElement) ([]*uiaElement, bool) {
				return e.p.gridCellHeaders(e, gui.AccessRoleColumnHeader)
			})
		}),
	)
}

func uiaGridHeaderArray(
	this, pp uintptr,
	alive func(uintptr) (*uiaElement, uintptr),
	collect func(*uiaElement) ([]*uiaElement, bool),
) uintptr {
	if pp == 0 {
		return ePointer
	}
	*(*uintptr)(ptrFromLParam(pp)) = 0
	e, hr := alive(this)
	if e == nil {
		return hr
	}
	elems, ok := collect(e)
	if !ok {
		return uiaElementNotAvailable
	}
	releaseAll := func() {
		for i, elem := range elems {
			if elem != nil {
				elem.release()
				elems[i] = nil
			}
		}
	}
	sa, _, _ := pSafeArrayCreateVector.Call(vtUnknown, 0, uintptr(len(elems)))
	if sa == 0 {
		releaseAll()
		return 0x8007000E // E_OUTOFMEMORY
	}
	for i, elem := range elems {
		index := int32(i)
		// SafeArrayPutElement AddRefs the IUnknown; release the ref acquired
		// under p.mu right after.
		putHR, _, _ := pSafeArrayPutElement.Call(sa, uintptr(unsafe.Pointer(&index)), elem.ptr(ifaceSimple))
		elem.release()
		elems[i] = nil
		if putHR != sOK {
			releaseAll()
			pSafeArrayDestroy.Call(sa)
			return putHR
		}
	}
	*(*uintptr)(ptrFromLParam(pp)) = sa
	return sOK
}

// gridContainerOf returns the index of the nearest AccessRoleGrid ancestor of
// idx, or -1 if none. Called with p.mu held.
func (p *uiaProvider) gridContainerOf(idx int) int {
	for i := p.links.parent(p.nodes, idx); i < len(p.nodes); i = p.links.parent(p.nodes, i) {
		if p.nodes[i].Role == gui.AccessRoleGrid {
			return i
		}
	}
	return -1
}

// gridDimensions returns (rows, cols, ok) for grid element e, using explicit
// RowCount/ColCount when set or inferring from descendant cells.
func (p *uiaProvider) gridDimensions(e *uiaElement) (int32, int32, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed || e.dead.Load() || e.idx < 0 || e.idx >= len(p.nodes) {
		return 0, 0, false
	}
	r, c := p.gridDimensionsLocked(e.idx)
	return r, c, true
}

func (p *uiaProvider) gridDimensionsLocked(gridIdx int) (int32, int32) {
	if gridIdx < 0 || gridIdx >= len(p.nodes) {
		return 0, 0
	}
	g := &p.nodes[gridIdx]
	rows, cols := g.RowCount, g.ColCount
	if rows > 0 && cols > 0 {
		return int32(rows), int32(cols)
	}
	start := max(g.ChildrenStart, gridIdx+1)
	end := min(start+max(g.ChildrenCount, 0), len(p.nodes))
	for i := start; i < end; i++ {
		n := &p.nodes[i]
		if !isGridItemRole(n.Role) || p.gridContainerOf(i) != gridIdx {
			continue
		}
		if n.HasGrid {
			rows = max(rows, n.RowIndex+max(n.RowSpan, 1))
			cols = max(cols, n.ColIndex+max(n.ColSpan, 1))
		}
	}
	return int32(rows), int32(cols)
}

func isGridItemRole(r gui.AccessRole) bool {
	return r == gui.AccessRoleGridCell ||
		r == gui.AccessRoleColumnHeader ||
		r == gui.AccessRoleRowHeader
}

// gridItemAt finds the cell or header covering (row, col) in grid e.
// When non-nil, the returned element already has an extra COM reference taken
// while holding p.mu; the caller owns that reference.
// Returns (elem, valid, alive).
func (p *uiaProvider) gridItemAt(e *uiaElement, row, col int) (*uiaElement, bool, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed || e.dead.Load() || e.idx < 0 || e.idx >= len(p.nodes) {
		return nil, false, false
	}
	rows, cols := p.gridDimensionsLocked(e.idx)
	if row < 0 || col < 0 || row >= int(rows) || col >= int(cols) {
		return nil, false, true
	}
	g := &p.nodes[e.idx]
	start := max(g.ChildrenStart, e.idx+1)
	end := min(start+max(g.ChildrenCount, 0), len(p.nodes))
	for i := start; i < end; i++ {
		n := &p.nodes[i]
		if !n.HasGrid || !isGridItemRole(n.Role) || p.gridContainerOf(i) != e.idx {
			continue
		}
		rSpan := max(n.RowSpan, 1)
		cSpan := max(n.ColSpan, 1)
		if row >= n.RowIndex && row < n.RowIndex+rSpan &&
			col >= n.ColIndex && col < n.ColIndex+cSpan {
			elem := p.elems[i]
			elem.addRef()
			return elem, true, true
		}
	}
	return nil, true, true
}

// gridHeaders returns all headers of role belonging to grid e, with addRef
// called on each element under p.mu. The caller must release each element.
func (p *uiaProvider) gridHeaders(e *uiaElement, role gui.AccessRole) ([]*uiaElement, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed || e.dead.Load() || e.idx < 0 || e.idx >= len(p.nodes) {
		return nil, false
	}
	g := &p.nodes[e.idx]
	start := max(g.ChildrenStart, e.idx+1)
	end := min(start+max(g.ChildrenCount, 0), len(p.nodes))
	var out []*uiaElement
	for i := start; i < end; i++ {
		if p.nodes[i].Role == role && p.gridContainerOf(i) == e.idx {
			elem := p.elems[i]
			elem.addRef()
			out = append(out, elem)
		}
	}
	return out, true
}

// gridCellHeaders returns the headers of role covering cell e, with addRef
// called on each element under p.mu. The caller must release each element.
func (p *uiaProvider) gridCellHeaders(e *uiaElement, role gui.AccessRole) ([]*uiaElement, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed || e.dead.Load() || e.idx < 0 || e.idx >= len(p.nodes) {
		return nil, false
	}
	cell := &p.nodes[e.idx]
	if !cell.HasGrid {
		return nil, true
	}
	gridIdx := p.gridContainerOf(e.idx)
	if gridIdx < 0 {
		return nil, true
	}
	g := &p.nodes[gridIdx]
	start := max(g.ChildrenStart, gridIdx+1)
	end := min(start+max(g.ChildrenCount, 0), len(p.nodes))
	cellRowEnd := cell.RowIndex + max(cell.RowSpan, 1)
	cellColEnd := cell.ColIndex + max(cell.ColSpan, 1)
	var out []*uiaElement
	for i := start; i < end; i++ {
		n := &p.nodes[i]
		if n.Role != role || !n.HasGrid || p.gridContainerOf(i) != gridIdx {
			continue
		}
		if role == gui.AccessRoleColumnHeader {
			hEnd := n.ColIndex + max(n.ColSpan, 1)
			if n.ColIndex < cellColEnd && hEnd > cell.ColIndex {
				elem := p.elems[i]
				elem.addRef()
				out = append(out, elem)
			}
		} else {
			hEnd := n.RowIndex + max(n.RowSpan, 1)
			if n.RowIndex < cellRowEnd && hEnd > cell.RowIndex {
				elem := p.elems[i]
				elem.addRef()
				out = append(out, elem)
			}
		}
	}
	return out, true
}
