//go:build linux

package atspi

import (
	"slices"
	"testing"

	"github.com/go-gui-org/go-gui/gui"
)

func TestAtspiTableAndCellInterfaces(t *testing.T) {
	b := &Bridge{busName: ":1.42"}
	// Include a non-grid child (toolbar button) before the cells so child
	// indices diverge from row*cols+col, verifying GetIndexAt returns the real
	// Accessible child index rather than row*cols+col.
	nodes := []gui.A11yNode{
		{
			Role: gui.AccessRoleGrid, Label: "Sheet", ParentIdx: -1,
			ChildrenStart: 1, ChildrenCount: 5,
			HasGrid: true, RowCount: 2, ColCount: 2,
		},
		{
			Role: gui.AccessRoleButton, Label: "Add", ParentIdx: 0,
		},
		{
			Role: gui.AccessRoleColumnHeader, Label: "Col A", ParentIdx: 0,
			HasGrid: true, RowIndex: 0, ColIndex: 0, RowSpan: 1, ColSpan: 1,
		},
		{
			Role: gui.AccessRoleColumnHeader, Label: "Col B", ParentIdx: 0,
			State:   gui.AccessStateSelected,
			HasGrid: true, RowIndex: 0, ColIndex: 1, RowSpan: 1, ColSpan: 1,
		},
		{
			Role: gui.AccessRoleRowHeader, Label: "Row 1", ParentIdx: 0,
			HasGrid: true, RowIndex: 1, ColIndex: 0, RowSpan: 1, ColSpan: 1,
		},
		{
			Role: gui.AccessRoleGridCell, Label: "99", ParentIdx: 0,
			State:   gui.AccessStateSelected,
			HasGrid: true, RowIndex: 1, ColIndex: 1, RowSpan: 1, ColSpan: 1,
		},
	}
	b.nodes = nodes
	b.tree.build(nodes)
	b.objs = map[int]object{}
	for i, n := range nodes {
		b.objs[b.tree.ids[i]] = object{name: n.Label, role: n.Role}
	}

	gridID := b.tree.ids[0]
	cellID := b.tree.ids[5]

	if ifaces := (obj{b: b, id: gridID}).interfaces(); !slices.Contains(ifaces, ifaceTable) {
		t.Fatalf("grid interfaces = %v, missing %s", ifaces, ifaceTable)
	}
	if ifaces := (obj{b: b, id: cellID}).interfaces(); !slices.Contains(ifaces, ifaceTableCell) {
		t.Fatalf("cell interfaces = %v, missing %s", ifaces, ifaceTableCell)
	}

	tbl := tableObj{obj{b: b, id: gridID}}
	acc := accessible{obj{b: b, id: gridID}}

	// Table properties: NRows, NColumns, NSelectedRows, NSelectedColumns.
	if v, ok := b.tableProperty(gridID, "NRows"); !ok || v != int32(2) {
		t.Fatalf("NRows = (%v, %v), want 2", v, ok)
	}
	if v, ok := b.tableProperty(gridID, "NColumns"); !ok || v != int32(2) {
		t.Fatalf("NColumns = (%v, %v), want 2", v, ok)
	}
	if v, ok := b.tableProperty(gridID, "NSelectedRows"); !ok || v != int32(1) {
		t.Fatalf("NSelectedRows = (%v, %v), want 1", v, ok)
	}
	if v, ok := b.tableProperty(gridID, "NSelectedColumns"); !ok || v != int32(1) {
		t.Fatalf("NSelectedColumns = (%v, %v), want 1", v, ok)
	}

	// GetIndexAt must return direct child index 4 (after toolbar button at 0),
	// matching Accessible.GetChildAtIndex(4), GetRowAtIndex(4), GetColumnAtIndex(4).
	idxAt, _ := tbl.GetIndexAt(1, 1)
	if idxAt != 4 {
		t.Fatalf("GetIndexAt(1,1) = %d, want 4", idxAt)
	}
	if childRef, _ := acc.GetChildAtIndex(idxAt); childRef.Path != objectPath(cellID) {
		t.Fatalf("GetChildAtIndex(%d) = %v, want %v", idxAt, childRef.Path, objectPath(cellID))
	}
	if r, _ := tbl.GetRowAtIndex(idxAt); r != 1 {
		t.Fatalf("GetRowAtIndex(%d) = %d, want 1", idxAt, r)
	}
	if c, _ := tbl.GetColumnAtIndex(idxAt); c != 1 {
		t.Fatalf("GetColumnAtIndex(%d) = %d, want 1", idxAt, c)
	}
	// Non-table child (index 0 = button) and out-of-bounds return -1.
	if r, _ := tbl.GetRowAtIndex(0); r != -1 {
		t.Fatalf("GetRowAtIndex(button=0) = %d, want -1", r)
	}
	if c, _ := tbl.GetColumnAtIndex(0); c != -1 {
		t.Fatalf("GetColumnAtIndex(button=0) = %d, want -1", c)
	}
	if bad, _ := tbl.GetIndexAt(5, 5); bad != -1 {
		t.Fatalf("GetIndexAt(5,5) = %d, want -1", bad)
	}

	// GetRowColumnExtentsAtIndex.
	valid, er, ec, ers, ecs, esel, _ := tbl.GetRowColumnExtentsAtIndex(idxAt)
	if !valid || er != 1 || ec != 1 || ers != 1 || ecs != 1 || !esel {
		t.Fatalf("GetRowColumnExtentsAtIndex = (%v,%d,%d,%d,%d,%v)", valid, er, ec, ers, ecs, esel)
	}
	if ok, _, _, _, _, _, _ := tbl.GetRowColumnExtentsAtIndex(0); ok {
		t.Fatal("GetRowColumnExtentsAtIndex(button=0) should be false")
	}

	// Accessors, extents, headers, descriptions, and selection queries.
	if ref, _ := tbl.GetAccessibleAt(1, 1); ref.Path != objectPath(cellID) {
		t.Fatalf("GetAccessibleAt(1,1) = %v, want %v", ref.Path, objectPath(cellID))
	}
	if ext, _ := tbl.GetRowExtentAt(1, 1); ext != 1 {
		t.Fatalf("GetRowExtentAt(1,1) = %d, want 1", ext)
	}
	if ext, _ := tbl.GetColumnExtentAt(1, 1); ext != 1 {
		t.Fatalf("GetColumnExtentAt(1,1) = %d, want 1", ext)
	}
	if ref, _ := tbl.GetColumnHeader(1); ref.Path != objectPath(b.tree.ids[3]) {
		t.Fatalf("GetColumnHeader(1) = %v, want %v", ref.Path, objectPath(b.tree.ids[3]))
	}
	if ref, _ := tbl.GetRowHeader(1); ref.Path != objectPath(b.tree.ids[4]) {
		t.Fatalf("GetRowHeader(1) = %v, want %v", ref.Path, objectPath(b.tree.ids[4]))
	}
	if desc, _ := tbl.GetColumnDescription(1); desc != "Col B" {
		t.Fatalf("GetColumnDescription(1) = %q, want %q", desc, "Col B")
	}
	if desc, _ := tbl.GetRowDescription(1); desc != "Row 1" {
		t.Fatalf("GetRowDescription(1) = %q, want %q", desc, "Row 1")
	}
	if selRows, _ := tbl.GetSelectedRows(); !slices.Equal(selRows, []int32{1}) {
		t.Fatalf("GetSelectedRows = %v, want [1]", selRows)
	}
	if selCols, _ := tbl.GetSelectedColumns(); !slices.Equal(selCols, []int32{1}) {
		t.Fatalf("GetSelectedColumns = %v, want [1]", selCols)
	}
	if sel, _ := tbl.IsRowSelected(1); !sel {
		t.Fatal("IsRowSelected(1) = false, want true")
	}
	if sel, _ := tbl.IsColumnSelected(1); !sel {
		t.Fatal("IsColumnSelected(1) = false, want true")
	}
	if sel, _ := tbl.IsSelected(1, 1); !sel {
		t.Fatal("IsSelected(1,1) = false, want true")
	}
	if sel, _ := tbl.IsSelected(0, 0); sel {
		t.Fatal("IsSelected(0,0) = true, want false")
	}

	cell := tableCellObj{obj{b: b, id: cellID}}
	ok, r, c, rs, cs, _ := cell.GetRowColumnSpan()
	if !ok || r != 1 || c != 1 || rs != 1 || cs != 1 {
		t.Fatalf("GetRowColumnSpan = (%v,%d,%d,%d,%d)", ok, r, c, rs, cs)
	}
	colHdrs, _ := cell.GetColumnHeaderCells()
	if len(colHdrs) != 1 || colHdrs[0].Path != objectPath(b.tree.ids[3]) {
		t.Fatalf("GetColumnHeaderCells = %v, want [3]", colHdrs)
	}
	rowHdrs, _ := cell.GetRowHeaderCells()
	if len(rowHdrs) != 1 || rowHdrs[0].Path != objectPath(b.tree.ids[4]) {
		t.Fatalf("GetRowHeaderCells = %v, want [4]", rowHdrs)
	}
}

func TestAtspiTableScrollAreaNestedCells(t *testing.T) {
	b := &Bridge{busName: ":1.42"}
	nodes := []gui.A11yNode{
		{
			Role: gui.AccessRoleGrid, Label: "FrozenTable", ParentIdx: -1,
			ChildrenStart: 1, ChildrenCount: 3,
			HasGrid: true, RowCount: 2, ColCount: 1,
		},
		{
			Role: gui.AccessRoleColumnHeader, Label: "Col0", ParentIdx: 0,
			HasGrid: true, RowIndex: 0, ColIndex: 0, RowSpan: 1, ColSpan: 1,
		},
		{
			Role: gui.AccessRoleScrollArea, Label: "Body", ParentIdx: 0,
			ChildrenStart: 3, ChildrenCount: 1,
		},
		{
			Role: gui.AccessRoleGridCell, Label: "R1C0", ParentIdx: 2,
			HasGrid: true, RowIndex: 1, ColIndex: 0, RowSpan: 1, ColSpan: 1,
		},
	}
	b.nodes = nodes
	b.tree.build(nodes)
	b.objs = map[int]object{}
	for i, n := range nodes {
		b.objs[b.tree.ids[i]] = object{name: n.Label, role: n.Role}
	}

	tbl := tableObj{obj{b: b, id: b.tree.ids[0]}}
	// Direct header cell has a valid child index (0).
	if idx, _ := tbl.GetIndexAt(0, 0); idx != 0 {
		t.Fatalf("GetIndexAt(0,0) = %d, want 0", idx)
	}
	// Body cell inside ScrollArea is reachable via GetAccessibleAt,
	// but GetIndexAt must return -1 rather than the ScrollArea's child index.
	ref, _ := tbl.GetAccessibleAt(1, 0)
	if ref.Path != objectPath(b.tree.ids[3]) {
		t.Fatalf("GetAccessibleAt(1,0) = %s, want %s", ref.Path, objectPath(b.tree.ids[3]))
	}
	if idx, _ := tbl.GetIndexAt(1, 0); idx != -1 {
		t.Fatalf("GetIndexAt(1,0) for ScrollArea-nested cell = %d, want -1", idx)
	}
	if r, _ := tbl.GetRowAtIndex(1); r != -1 {
		t.Fatalf("GetRowAtIndex(ScrollArea idx=1) = %d, want -1", r)
	}
}
