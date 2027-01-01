package datagrid

import (
	"testing"

	gg "github.com/go-gui-org/go-gui/gui"
)

func TestDataGridEmitsA11yGridMetadata(t *testing.T) {
	_, nodes := renderNames(t, func(w *gg.Window) []gg.View {
		return []gg.View{
			New(w, DataGridCfg{
				ID:     "dg",
				Height: 240,
				Columns: []GridColumnCfg{
					{ID: "name", Title: "Name", Width: gg.Some[float32](120)},
					{ID: "score", Title: "Score", Width: gg.Some[float32](100)},
				},
				Rows: []GridRow{
					{ID: "r1", Cells: map[string]string{"name": "Ada", "score": "100"}},
					{ID: "r2", Cells: map[string]string{"name": "Lin", "score": "95"}},
				},
			}),
		}
	})

	var grid *gg.A11yNode
	var colHdrs, cells []gg.A11yNode
	for i := range nodes {
		n := nodes[i]
		switch n.Role {
		case gg.AccessRoleGrid:
			grid = &nodes[i]
		case gg.AccessRoleColumnHeader:
			colHdrs = append(colHdrs, n)
		case gg.AccessRoleGridCell:
			cells = append(cells, n)
		}
	}

	if grid == nil || !grid.HasGrid || grid.RowCount != 3 || grid.ColCount != 2 {
		t.Fatalf("grid = %+v, want 3x2", grid)
	}
	if len(colHdrs) != 2 {
		t.Fatalf("column headers = %d, want 2", len(colHdrs))
	}
	for i, h := range colHdrs {
		if !h.HasGrid || h.RowIndex != 0 || h.ColIndex != i {
			t.Errorf("col header %d = %+v, want (0,%d)", i, h, i)
		}
	}
	if len(cells) != 4 {
		t.Fatalf("data cells = %d, want 4", len(cells))
	}
	want := [][2]int{{1, 0}, {1, 1}, {2, 0}, {2, 1}}
	for i, c := range cells {
		if !c.HasGrid || c.RowIndex != want[i][0] || c.ColIndex != want[i][1] {
			t.Errorf("cell %d = %+v, want (%d,%d)", i, c, want[i][0], want[i][1])
		}
	}
}

func TestDataGridA11yHiddenHeaderAndGroupedDetailRows(t *testing.T) {
	hide := false
	_, nodes := renderNames(t, func(w *gg.Window) []gg.View {
		return []gg.View{
			New(w, DataGridCfg{
				ID:         "dg-nohdr",
				Height:     300,
				ShowHeader: &hide,
				Columns: []GridColumnCfg{
					{ID: "dept", Title: "Dept", Width: gg.Some[float32](100)},
					{ID: "name", Title: "Name", Width: gg.Some[float32](120)},
				},
				FrozenTopRowIDs: []string{"r0"},
				GroupBy:         []string{"dept"},
				DetailRowView: func(row GridRow, _ *gg.Window) gg.View {
					return gg.Text(gg.TextCfg{Text: "detail:" + row.ID})
				},
				DetailExpandedRowIDs: map[string]bool{"r1": true},
				Rows: []GridRow{
					{ID: "r0", Cells: map[string]string{"dept": "Pin", "name": "Top"}},
					{ID: "r1", Cells: map[string]string{"dept": "Eng", "name": "Ada"}},
					{ID: "r2", Cells: map[string]string{"dept": "Ops", "name": "Lin"}},
				},
			}),
		}
	})

	var grid *gg.A11yNode
	var colHdrs, cells []gg.A11yNode
	for i := range nodes {
		n := nodes[i]
		switch n.Role {
		case gg.AccessRoleGrid:
			grid = &nodes[i]
		case gg.AccessRoleColumnHeader:
			colHdrs = append(colHdrs, n)
		case gg.AccessRoleGridCell:
			cells = append(cells, n)
		}
	}

	if len(colHdrs) != 0 {
		t.Fatalf("hidden header emitted %d column headers, want 0", len(colHdrs))
	}
	if grid == nil || !grid.HasGrid || grid.RowCount != 3 || grid.ColCount != 2 {
		t.Fatalf("grid = %+v, want 3x2 (0 header + 1 frozen + 2 grouped data rows)", grid)
	}
	if len(cells) != 6 {
		t.Fatalf("cells = %d, want 6", len(cells))
	}
	// Rows must be contiguous [0, 1, 2] with zero gaps, zero collisions, and < RowCount.
	want := [][2]int{{0, 0}, {0, 1}, {1, 0}, {1, 1}, {2, 0}, {2, 1}}
	for i, c := range cells {
		if !c.HasGrid || c.RowIndex != want[i][0] || c.ColIndex != want[i][1] {
			t.Errorf("cell %d = (%d,%d), want (%d,%d)", i, c.RowIndex, c.ColIndex, want[i][0], want[i][1])
		}
		if c.RowIndex >= grid.RowCount {
			t.Errorf("cell %d RowIndex=%d >= RowCount=%d", i, c.RowIndex, grid.RowCount)
		}
	}
}
