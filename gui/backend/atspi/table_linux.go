//go:build linux

package atspi

import (
	"slices"

	"github.com/godbus/dbus/v5"

	"github.com/go-gui-org/go-gui/gui"
)

// tableObj implements org.a11y.atspi.Table on AccessRoleGrid nodes.
type tableObj struct{ obj }

// tableCellObj implements org.a11y.atspi.TableCell on table cells and headers.
type tableCellObj struct{ obj }

// cellPos is the AT-SPI TableCell.Position D-Bus struct (ii).
type cellPos struct {
	Row int32
	Col int32
}

func isTableItemRole(r gui.AccessRole) bool {
	return r == gui.AccessRoleGridCell ||
		r == gui.AccessRoleColumnHeader ||
		r == gui.AccessRoleRowHeader
}

// gridParentSlot returns the node index of the nearest AccessRoleGrid ancestor
// of nodeIdx, or -1 if none. Called under b.mu.
func (b *Bridge) gridParentSlot(nodeIdx int) int {
	for i := slot(b.nodes, nodeIdx); i < len(b.nodes); i = slot(b.nodes, i) {
		if b.nodes[i].Role == gui.AccessRoleGrid {
			return i
		}
	}
	return -1
}

// gridDimensions returns (rows, cols) for grid node index gridIdx. Called under b.mu.
func (b *Bridge) gridDimensions(gridIdx int) (int32, int32) {
	if gridIdx < 0 || gridIdx >= len(b.nodes) {
		return 0, 0
	}
	g := &b.nodes[gridIdx]
	rows, cols := g.RowCount, g.ColCount
	if rows > 0 && cols > 0 {
		return int32(rows), int32(cols)
	}
	start := max(g.ChildrenStart, gridIdx+1)
	end := min(start+max(g.ChildrenCount, 0), len(b.nodes))
	for i := start; i < end; i++ {
		n := &b.nodes[i]
		if !n.HasGrid || !isTableItemRole(n.Role) || b.gridParentSlot(i) != gridIdx {
			continue
		}
		rows = max(rows, n.RowIndex+max(n.RowSpan, 1))
		cols = max(cols, n.ColIndex+max(n.ColSpan, 1))
	}
	return int32(rows), int32(cols)
}

// gridCellNode finds the node index covering (row, col) in grid gridIdx, or -1.
// Called under b.mu.
func (b *Bridge) gridCellNode(gridIdx, row, col int) int {
	if gridIdx < 0 || gridIdx >= len(b.nodes) || row < 0 || col < 0 {
		return -1
	}
	g := &b.nodes[gridIdx]
	start := max(g.ChildrenStart, gridIdx+1)
	end := min(start+max(g.ChildrenCount, 0), len(b.nodes))
	for i := start; i < end; i++ {
		n := &b.nodes[i]
		if !n.HasGrid || !isTableItemRole(n.Role) || b.gridParentSlot(i) != gridIdx {
			continue
		}
		if row >= n.RowIndex && row < n.RowIndex+max(n.RowSpan, 1) &&
			col >= n.ColIndex && col < n.ColIndex+max(n.ColSpan, 1) {
			return i
		}
	}
	return -1
}

// gridChildAt returns the table item node index at direct child position index
// of gridIdx, or -1 if out of range or not a table item. Called under b.mu.
func (b *Bridge) gridChildAt(gridIdx int, index int32) int {
	if gridIdx < 0 || gridIdx >= len(b.nodes) || index < 0 {
		return -1
	}
	kids := b.tree.children(gridIdx)
	if int(index) >= len(kids) {
		return -1
	}
	childIdx := kids[index] / roleSlots
	if childIdx < 0 || childIdx >= len(b.nodes) {
		return -1
	}
	n := &b.nodes[childIdx]
	if !n.HasGrid || !isTableItemRole(n.Role) {
		return -1
	}
	return childIdx
}

func (b *Bridge) gridHeaderNode(gridIdx int, role gui.AccessRole, coord int) int {
	if gridIdx < 0 || gridIdx >= len(b.nodes) || coord < 0 {
		return -1
	}
	g := &b.nodes[gridIdx]
	start := max(g.ChildrenStart, gridIdx+1)
	end := min(start+max(g.ChildrenCount, 0), len(b.nodes))
	for i := start; i < end; i++ {
		n := &b.nodes[i]
		if n.Role != role || !n.HasGrid || b.gridParentSlot(i) != gridIdx {
			continue
		}
		if role == gui.AccessRoleColumnHeader {
			if coord >= n.ColIndex && coord < n.ColIndex+max(n.ColSpan, 1) {
				return i
			}
		} else if coord >= n.RowIndex && coord < n.RowIndex+max(n.RowSpan, 1) {
			return i
		}
	}
	return -1
}

// gridSelectedRows returns sorted unique row indices that have a selected cell
// or row header in gridIdx. Called under b.mu.
func (b *Bridge) gridSelectedRows(gridIdx int) []int32 {
	if gridIdx < 0 || gridIdx >= len(b.nodes) {
		return []int32{}
	}
	g := &b.nodes[gridIdx]
	start := max(g.ChildrenStart, gridIdx+1)
	end := min(start+max(g.ChildrenCount, 0), len(b.nodes))
	rows := []int32{}
	for i := start; i < end; i++ {
		n := &b.nodes[i]
		if !n.HasGrid || !n.State.Has(gui.AccessStateSelected) || b.gridParentSlot(i) != gridIdx {
			continue
		}
		if n.Role != gui.AccessRoleGridCell && n.Role != gui.AccessRoleRowHeader {
			continue
		}
		r := int32(n.RowIndex)
		if !slices.Contains(rows, r) {
			rows = append(rows, r)
		}
	}
	slices.Sort(rows)
	return rows
}

// gridSelectedColumns returns sorted unique column indices whose column header
// has AccessStateSelected in gridIdx. Called under b.mu.
func (b *Bridge) gridSelectedColumns(gridIdx int) []int32 {
	if gridIdx < 0 || gridIdx >= len(b.nodes) {
		return []int32{}
	}
	g := &b.nodes[gridIdx]
	start := max(g.ChildrenStart, gridIdx+1)
	end := min(start+max(g.ChildrenCount, 0), len(b.nodes))
	cols := []int32{}
	for i := start; i < end; i++ {
		n := &b.nodes[i]
		if n.Role != gui.AccessRoleColumnHeader || !n.HasGrid ||
			!n.State.Has(gui.AccessStateSelected) || b.gridParentSlot(i) != gridIdx {
			continue
		}
		c := int32(n.ColIndex)
		if !slices.Contains(cols, c) {
			cols = append(cols, c)
		}
	}
	slices.Sort(cols)
	return cols
}

// tableProperty returns a D-Bus property on org.a11y.atspi.Table. Called under b.mu.
func (b *Bridge) tableProperty(id int, name string) (any, bool) {
	if !b.live(id) {
		return nil, false
	}
	gridIdx := id / roleSlots
	rows, cols := b.gridDimensions(gridIdx)
	switch name {
	case "NRows":
		return rows, true
	case "NColumns":
		return cols, true
	case "NSelectedRows":
		return int32(len(b.gridSelectedRows(gridIdx))), true
	case "NSelectedColumns":
		return int32(len(b.gridSelectedColumns(gridIdx))), true
	case "Caption", "Summary":
		return b.ref(idNone), true
	}
	return nil, false
}

// tableCellProperty returns a D-Bus property on org.a11y.atspi.TableCell. Called under b.mu.
func (b *Bridge) tableCellProperty(id int, name string) (any, bool) {
	if !b.live(id) {
		return nil, false
	}
	idx := id / roleSlots
	n := &b.nodes[idx]
	switch name {
	case "Position":
		return cellPos{Row: int32(n.RowIndex), Col: int32(n.ColIndex)}, true
	case "RowSpan":
		return int32(max(n.RowSpan, 1)), true
	case "ColumnSpan":
		return int32(max(n.ColSpan, 1)), true
	case "Table":
		if gi := b.gridParentSlot(idx); gi >= 0 {
			return b.ref(b.tree.ids[gi]), true
		}
		return b.ref(idNone), true
	}
	return nil, false
}

// --- org.a11y.atspi.Table methods ---

func (t tableObj) GetAccessibleAt(row, col int32) (objRef, *dbus.Error) {
	t.b.mu.Lock()
	defer t.b.mu.Unlock()
	if !t.b.live(t.id) {
		return t.b.ref(idNone), nil
	}
	if idx := t.b.gridCellNode(t.id/roleSlots, int(row), int(col)); idx >= 0 {
		return t.b.ref(t.b.tree.ids[idx]), nil
	}
	return t.b.ref(idNone), nil
}

// GetIndexAt returns the direct child index (matching Accessible.GetChildAtIndex)
// of the cell at (row, col), or -1 when no direct child cell exists at that
// position (for example, when body rows live inside an intermediate ScrollArea;
// callers can still obtain the cell via GetAccessibleAt).
func (t tableObj) GetIndexAt(row, col int32) (int32, *dbus.Error) {
	t.b.mu.Lock()
	defer t.b.mu.Unlock()
	if !t.b.live(t.id) {
		return -1, nil
	}
	gridIdx := t.id / roleSlots
	idx := t.b.gridCellNode(gridIdx, int(row), int(col))
	if idx < 0 || slot(t.b.nodes, idx) != gridIdx {
		return -1, nil
	}
	return int32(t.b.tree.pos[idx]), nil
}

func (t tableObj) GetRowAtIndex(index int32) (int32, *dbus.Error) {
	t.b.mu.Lock()
	defer t.b.mu.Unlock()
	if !t.b.live(t.id) {
		return -1, nil
	}
	if idx := t.b.gridChildAt(t.id/roleSlots, index); idx >= 0 {
		return int32(t.b.nodes[idx].RowIndex), nil
	}
	return -1, nil
}

func (t tableObj) GetColumnAtIndex(index int32) (int32, *dbus.Error) {
	t.b.mu.Lock()
	defer t.b.mu.Unlock()
	if !t.b.live(t.id) {
		return -1, nil
	}
	if idx := t.b.gridChildAt(t.id/roleSlots, index); idx >= 0 {
		return int32(t.b.nodes[idx].ColIndex), nil
	}
	return -1, nil
}

func (t tableObj) GetRowDescription(row int32) (string, *dbus.Error) {
	t.b.mu.Lock()
	defer t.b.mu.Unlock()
	if !t.b.live(t.id) {
		return "", nil
	}
	if idx := t.b.gridHeaderNode(t.id/roleSlots, gui.AccessRoleRowHeader, int(row)); idx >= 0 {
		return nodeName(t.b.nodes, idx), nil
	}
	return "", nil
}

func (t tableObj) GetColumnDescription(col int32) (string, *dbus.Error) {
	t.b.mu.Lock()
	defer t.b.mu.Unlock()
	if !t.b.live(t.id) {
		return "", nil
	}
	if idx := t.b.gridHeaderNode(t.id/roleSlots, gui.AccessRoleColumnHeader, int(col)); idx >= 0 {
		return nodeName(t.b.nodes, idx), nil
	}
	return "", nil
}

func (t tableObj) GetRowExtentAt(row, col int32) (int32, *dbus.Error) {
	t.b.mu.Lock()
	defer t.b.mu.Unlock()
	if !t.b.live(t.id) {
		return 0, nil
	}
	if idx := t.b.gridCellNode(t.id/roleSlots, int(row), int(col)); idx >= 0 {
		return int32(max(t.b.nodes[idx].RowSpan, 1)), nil
	}
	return 0, nil
}

func (t tableObj) GetColumnExtentAt(row, col int32) (int32, *dbus.Error) {
	t.b.mu.Lock()
	defer t.b.mu.Unlock()
	if !t.b.live(t.id) {
		return 0, nil
	}
	if idx := t.b.gridCellNode(t.id/roleSlots, int(row), int(col)); idx >= 0 {
		return int32(max(t.b.nodes[idx].ColSpan, 1)), nil
	}
	return 0, nil
}

func (t tableObj) GetRowHeader(row int32) (objRef, *dbus.Error) {
	t.b.mu.Lock()
	defer t.b.mu.Unlock()
	if !t.b.live(t.id) {
		return t.b.ref(idNone), nil
	}
	if idx := t.b.gridHeaderNode(t.id/roleSlots, gui.AccessRoleRowHeader, int(row)); idx >= 0 {
		return t.b.ref(t.b.tree.ids[idx]), nil
	}
	return t.b.ref(idNone), nil
}

func (t tableObj) GetColumnHeader(col int32) (objRef, *dbus.Error) {
	t.b.mu.Lock()
	defer t.b.mu.Unlock()
	if !t.b.live(t.id) {
		return t.b.ref(idNone), nil
	}
	if idx := t.b.gridHeaderNode(t.id/roleSlots, gui.AccessRoleColumnHeader, int(col)); idx >= 0 {
		return t.b.ref(t.b.tree.ids[idx]), nil
	}
	return t.b.ref(idNone), nil
}

func (t tableObj) GetSelectedRows() ([]int32, *dbus.Error) {
	t.b.mu.Lock()
	defer t.b.mu.Unlock()
	if !t.b.live(t.id) {
		return []int32{}, nil
	}
	return t.b.gridSelectedRows(t.id / roleSlots), nil
}

func (t tableObj) GetSelectedColumns() ([]int32, *dbus.Error) {
	t.b.mu.Lock()
	defer t.b.mu.Unlock()
	if !t.b.live(t.id) {
		return []int32{}, nil
	}
	return t.b.gridSelectedColumns(t.id / roleSlots), nil
}

func (t tableObj) IsRowSelected(row int32) (bool, *dbus.Error) {
	t.b.mu.Lock()
	defer t.b.mu.Unlock()
	if !t.b.live(t.id) {
		return false, nil
	}
	return slices.Contains(t.b.gridSelectedRows(t.id/roleSlots), row), nil
}

func (t tableObj) IsColumnSelected(col int32) (bool, *dbus.Error) {
	t.b.mu.Lock()
	defer t.b.mu.Unlock()
	if !t.b.live(t.id) {
		return false, nil
	}
	return slices.Contains(t.b.gridSelectedColumns(t.id/roleSlots), col), nil
}

func (t tableObj) IsSelected(row, col int32) (bool, *dbus.Error) {
	t.b.mu.Lock()
	defer t.b.mu.Unlock()
	if !t.b.live(t.id) {
		return false, nil
	}
	if idx := t.b.gridCellNode(t.id/roleSlots, int(row), int(col)); idx >= 0 {
		return t.b.nodes[idx].State.Has(gui.AccessStateSelected), nil
	}
	return false, nil
}

func (tableObj) AddRowSelection(int32) (bool, *dbus.Error)       { return false, nil }
func (tableObj) AddColumnSelection(int32) (bool, *dbus.Error)    { return false, nil }
func (tableObj) RemoveRowSelection(int32) (bool, *dbus.Error)    { return false, nil }
func (tableObj) RemoveColumnSelection(int32) (bool, *dbus.Error) { return false, nil }

func (t tableObj) GetRowColumnExtentsAtIndex(index int32) (bool, int32, int32, int32, int32, bool, *dbus.Error) {
	t.b.mu.Lock()
	defer t.b.mu.Unlock()
	if !t.b.live(t.id) {
		return false, -1, -1, 0, 0, false, nil
	}
	idx := t.b.gridChildAt(t.id/roleSlots, index)
	if idx < 0 {
		return false, -1, -1, 0, 0, false, nil
	}
	n := &t.b.nodes[idx]
	return true, int32(n.RowIndex), int32(n.ColIndex),
		int32(max(n.RowSpan, 1)), int32(max(n.ColSpan, 1)),
		n.State.Has(gui.AccessStateSelected), nil
}

// --- org.a11y.atspi.TableCell methods ---

func (c tableCellObj) GetRowColumnSpan() (bool, int32, int32, int32, int32, *dbus.Error) {
	c.b.mu.Lock()
	defer c.b.mu.Unlock()
	if !c.b.live(c.id) {
		return false, 0, 0, 0, 0, nil
	}
	n := &c.b.nodes[c.id/roleSlots]
	return true, int32(n.RowIndex), int32(n.ColIndex),
		int32(max(n.RowSpan, 1)), int32(max(n.ColSpan, 1)), nil
}

func (c tableCellObj) GetRowHeaderCells() ([]objRef, *dbus.Error) {
	return c.headerCells(gui.AccessRoleRowHeader), nil
}

func (c tableCellObj) GetColumnHeaderCells() ([]objRef, *dbus.Error) {
	return c.headerCells(gui.AccessRoleColumnHeader), nil
}

func (c tableCellObj) headerCells(role gui.AccessRole) []objRef {
	c.b.mu.Lock()
	defer c.b.mu.Unlock()
	if !c.b.live(c.id) {
		return []objRef{}
	}
	idx := c.id / roleSlots
	cell := &c.b.nodes[idx]
	gi := c.b.gridParentSlot(idx)
	if gi < 0 {
		return []objRef{}
	}
	g := &c.b.nodes[gi]
	start := max(g.ChildrenStart, gi+1)
	end := min(start+max(g.ChildrenCount, 0), len(c.b.nodes))
	cellRowEnd := cell.RowIndex + max(cell.RowSpan, 1)
	cellColEnd := cell.ColIndex + max(cell.ColSpan, 1)
	refs := []objRef{}
	for i := start; i < end; i++ {
		if i == idx {
			continue
		}
		n := &c.b.nodes[i]
		if n.Role != role || !n.HasGrid || c.b.gridParentSlot(i) != gi {
			continue
		}
		if role == gui.AccessRoleColumnHeader {
			if n.ColIndex < cellColEnd && n.ColIndex+max(n.ColSpan, 1) > cell.ColIndex {
				refs = append(refs, c.b.ref(c.b.tree.ids[i]))
			}
		} else if n.RowIndex < cellRowEnd && n.RowIndex+max(n.RowSpan, 1) > cell.RowIndex {
			refs = append(refs, c.b.ref(c.b.tree.ids[i]))
		}
	}
	return refs
}
