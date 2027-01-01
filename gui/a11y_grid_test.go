package gui

import "testing"

func TestAccessGridCollectsRolesAndCoordinates(t *testing.T) {
	w := NewTestWindow(t, WindowCfg{Width: 400, Height: 300})
	w.TestRender(func(_ *Window) View {
		return Column(ContainerCfg{
			ID:       "sheet",
			A11YRole: AccessRoleGrid,
			A11YCfg:  A11YCfg{A11YLabel: "Budget"},
			A11YGrid: NewAccessGrid(2, 2),
			Content: []View{
				Row(ContainerCfg{
					Content: []View{
						Column(ContainerCfg{
							A11YRole: AccessRoleColumnHeader,
							A11YCfg:  A11YCfg{A11YLabel: "Item"},
							A11YGrid: NewAccessGridCell(0, 0),
						}),
						Column(ContainerCfg{
							A11YRole: AccessRoleColumnHeader,
							A11YCfg:  A11YCfg{A11YLabel: "Amount"},
							A11YGrid: NewAccessGridCell(0, 1),
						}),
					},
				}),
				Row(ContainerCfg{
					Content: []View{
						Column(ContainerCfg{
							A11YRole: AccessRoleRowHeader,
							A11YCfg:  A11YCfg{A11YLabel: "Row 1"},
							A11YGrid: NewAccessGridCell(1, 0),
						}),
						Column(ContainerCfg{
							A11YRole: AccessRoleGridCell,
							A11YCfg:  A11YCfg{A11YLabel: "$42"},
							A11YGrid: NewAccessGridCellSpan(1, 1, 1, 2),
						}),
					},
				}),
			},
		})
	})

	var nodes []A11yNode
	var live []liveNode
	a11yCollect(&w.layout, -1, &nodes, "", &live)

	if len(nodes) != 5 {
		t.Fatalf("got %d a11y nodes, want 5: %+v", len(nodes), nodes)
	}
	grid := nodes[0]
	if grid.Role != AccessRoleGrid || !grid.HasGrid || grid.RowCount != 2 || grid.ColCount != 2 {
		t.Errorf("grid node = %+v, want Grid 2x2", grid)
	}
	if nodes[1].Role != AccessRoleColumnHeader || nodes[1].RowIndex != 0 || nodes[1].ColIndex != 0 {
		t.Errorf("col header 0 = %+v", nodes[1])
	}
	if nodes[2].Role != AccessRoleColumnHeader || nodes[2].RowIndex != 0 || nodes[2].ColIndex != 1 {
		t.Errorf("col header 1 = %+v", nodes[2])
	}
	if nodes[3].Role != AccessRoleRowHeader || nodes[3].RowIndex != 1 || nodes[3].ColIndex != 0 {
		t.Errorf("row header = %+v", nodes[3])
	}
	cell := nodes[4]
	if cell.Role != AccessRoleGridCell || !cell.HasGrid ||
		cell.RowIndex != 1 || cell.ColIndex != 1 ||
		cell.RowSpan != 1 || cell.ColSpan != 2 {
		t.Errorf("cell = %+v, want (1,1) span (1,2)", cell)
	}
}

func TestTableEmitsA11yGridMetadata(t *testing.T) {
	cases := []struct {
		name         string
		freezeHeader bool
		rowHeader    bool
		wantRows     int
		wantCols     int
		wantColHdrs  int
		wantRowHdrs  int
		wantCells    int
		dataColStart int
	}{
		{
			name:         "plain",
			wantRows:     3,
			wantCols:     2,
			wantColHdrs:  2,
			wantRowHdrs:  0,
			wantCells:    4,
			dataColStart: 0,
		},
		{
			name:         "frozen header with row headers",
			freezeHeader: true,
			rowHeader:    true,
			wantRows:     3,
			wantCols:     3,
			wantColHdrs:  3, // corner cell + 2 column headers
			wantRowHdrs:  2, // 2 data row headers
			wantCells:    4,
			dataColStart: 1,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := NewTestWindow(t, WindowCfg{Width: 500, Height: 300})
			w.TestRender(func(_ *Window) View {
				return Table(TableCfg{
					ID:           "tbl",
					A11YCfg:      A11YCfg{A11YLabel: "Scores"},
					FreezeHeader: tc.freezeHeader,
					RowHeader:    tc.rowHeader,
					Height:       240,
					Data: []TableRowCfg{
						TR([]TableCellCfg{TH("Name"), TH("Score")}),
						TR([]TableCellCfg{TD("Ada"), TD("100")}),
						TR([]TableCellCfg{TD("Lin"), TD("95")}),
					},
				})
			})

			var nodes []A11yNode
			var live []liveNode
			a11yCollect(&w.layout, -1, &nodes, "", &live)

			var grid *A11yNode
			var colHdrs, rowHdrs, cells []A11yNode
			for i := range nodes {
				n := nodes[i]
				switch n.Role {
				case AccessRoleGrid:
					grid = &nodes[i]
				case AccessRoleColumnHeader:
					colHdrs = append(colHdrs, n)
				case AccessRoleRowHeader:
					rowHdrs = append(rowHdrs, n)
				case AccessRoleGridCell:
					cells = append(cells, n)
				}
			}

			if grid == nil || !grid.HasGrid || grid.RowCount != tc.wantRows || grid.ColCount != tc.wantCols {
				t.Fatalf("grid = %+v, want %dx%d", grid, tc.wantRows, tc.wantCols)
			}
			if len(colHdrs) != tc.wantColHdrs {
				t.Fatalf("column headers = %d, want %d", len(colHdrs), tc.wantColHdrs)
			}
			for i, h := range colHdrs {
				if !h.HasGrid || h.RowIndex != 0 || h.ColIndex != i {
					t.Errorf("col header %d = %+v, want (0,%d)", i, h, i)
				}
			}
			if len(rowHdrs) != tc.wantRowHdrs {
				t.Fatalf("row headers = %d, want %d", len(rowHdrs), tc.wantRowHdrs)
			}
			for i, h := range rowHdrs {
				if !h.HasGrid || h.RowIndex != i+1 || h.ColIndex != 0 {
					t.Errorf("row header %d = %+v, want (%d,0)", i, h, i+1)
				}
			}
			if len(cells) != tc.wantCells {
				t.Fatalf("data cells = %d, want %d", len(cells), tc.wantCells)
			}
			wantCoords := [][2]int{
				{1, tc.dataColStart}, {1, tc.dataColStart + 1},
				{2, tc.dataColStart}, {2, tc.dataColStart + 1},
			}
			for i, c := range cells {
				if !c.HasGrid || c.RowIndex != wantCoords[i][0] || c.ColIndex != wantCoords[i][1] {
					t.Errorf("cell %d = %+v, want (%d,%d)", i, c, wantCoords[i][0], wantCoords[i][1])
				}
			}
		})
	}
}
