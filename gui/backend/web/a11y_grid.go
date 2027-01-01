package web

import (
	"strconv"

	"github.com/go-gui-org/go-gui/gui"
)

// a11yGridAttrs records the grid ARIA attribute values currently written on a
// pooled DOM element. A zero value means the attribute is absent.
type a11yGridAttrs struct {
	rowCount int
	colCount int
	rowIndex int
	colIndex int
	rowSpan  int
	colSpan  int
}

func desiredGridAttrs(node *gui.A11yNode) a11yGridAttrs {
	if !node.HasGrid {
		return a11yGridAttrs{}
	}
	if node.Role == gui.AccessRoleGrid {
		return a11yGridAttrs{
			rowCount: max(node.RowCount, 0),
			colCount: max(node.ColCount, 0),
		}
	}
	if node.Role == gui.AccessRoleGridCell ||
		node.Role == gui.AccessRoleColumnHeader ||
		node.Role == gui.AccessRoleRowHeader {
		var rs, cs int
		if node.RowSpan > 1 {
			rs = node.RowSpan
		}
		if node.ColSpan > 1 {
			cs = node.ColSpan
		}
		return a11yGridAttrs{
			rowIndex: max(node.RowIndex, 0) + 1,
			colIndex: max(node.ColIndex, 0) + 1,
			rowSpan:  rs,
			colSpan:  cs,
		}
	}
	return a11yGridAttrs{}
}

func syncGridAttr(prev, next int, attr string, set func(string, string), remove func(string)) {
	if prev == next {
		return
	}
	if next > 0 {
		set(attr, strconv.Itoa(next))
	} else {
		remove(attr)
	}
}

// syncGridAttrs diffs prev against next, setting new or changed grid ARIA
// attributes and explicitly removing any attributes that are no longer needed
// (for example when a pooled DOM element is reused for a non-grid node).
func syncGridAttrs(prev, next a11yGridAttrs, set func(attr, val string), remove func(attr string)) {
	if prev == next {
		return
	}
	syncGridAttr(prev.rowCount, next.rowCount, "aria-rowcount", set, remove)
	syncGridAttr(prev.colCount, next.colCount, "aria-colcount", set, remove)
	syncGridAttr(prev.rowIndex, next.rowIndex, "aria-rowindex", set, remove)
	syncGridAttr(prev.colIndex, next.colIndex, "aria-colindex", set, remove)
	syncGridAttr(prev.rowSpan, next.rowSpan, "aria-rowspan", set, remove)
	syncGridAttr(prev.colSpan, next.colSpan, "aria-colspan", set, remove)
}
