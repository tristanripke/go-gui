package gui

// AccessGrid carries grid/table dimensions and cell coordinates for
// assistive technology (Windows UIA GridPattern/GridItemPattern/TablePattern,
// Linux AT-SPI Table/TableCell, macOS AXTable/AXCell, and Web ARIA grid
// attributes).
//
// On an AccessRoleGrid container, RowCount and ColCount state the grid
// dimensions. On a cell or header (AccessRoleGridCell,
// AccessRoleColumnHeader, AccessRoleRowHeader), Row and Col are 0-based
// coordinates and RowSpan/ColSpan default to 1 when non-positive.
// The zero AccessGrid reports no grid metadata.
//
// exportaudit:keep — type of ContainerCfg.A11YGrid
type AccessGrid struct {
	RowCount int
	ColCount int
	Row      int
	Col      int
	RowSpan  int
	ColSpan  int
	set      bool
}

// NewAccessGrid creates grid dimensions metadata for an AccessRoleGrid container.
//
// exportaudit:keep — constructor for ContainerCfg.A11YGrid
func NewAccessGrid(rowCount, colCount int) AccessGrid {
	return AccessGrid{
		RowCount: max(rowCount, 0),
		ColCount: max(colCount, 0),
		set:      true,
	}
}

// NewAccessGridCell creates 0-based cell coordinates for a grid cell or header
// with a 1x1 span.
//
// exportaudit:keep — constructor for ContainerCfg.A11YGrid
func NewAccessGridCell(row, col int) AccessGrid {
	return NewAccessGridCellSpan(row, col, 1, 1)
}

// NewAccessGridCellSpan creates 0-based cell coordinates and spans for a grid
// cell or header. Spans below 1 are clamped to 1.
//
// exportaudit:keep — constructor for ContainerCfg.A11YGrid
func NewAccessGridCellSpan(row, col, rowSpan, colSpan int) AccessGrid {
	return AccessGrid{
		Row:     max(row, 0),
		Col:     max(col, 0),
		RowSpan: max(rowSpan, 1),
		ColSpan: max(colSpan, 1),
		set:     true,
	}
}

// IsSet reports whether g carries grid or cell metadata.
func (g AccessGrid) IsSet() bool {
	return g.set
}

// isGridCellRole reports whether r is a data cell or header cell inside a grid.
func isGridCellRole(r AccessRole) bool {
	return r == AccessRoleGridCell ||
		r == AccessRoleColumnHeader ||
		r == AccessRoleRowHeader
}
