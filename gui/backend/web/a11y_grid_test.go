package web

import (
	"maps"
	"testing"

	"github.com/go-gui-org/go-gui/gui"
)

func TestSyncGridAttrsReuseAndCleanup(t *testing.T) {
	dom := map[string]string{}
	writes := 0
	set := func(attr, val string) {
		dom[attr] = val
		writes++
	}
	remove := func(attr string) {
		delete(dom, attr)
		writes++
	}

	var prev a11yGridAttrs
	apply := func(node gui.A11yNode) {
		next := desiredGridAttrs(&node)
		syncGridAttrs(prev, next, set, remove)
		prev = next
	}

	// Non-grid node writes nothing.
	apply(gui.A11yNode{Role: gui.AccessRoleButton, Label: "OK"})
	if writes != 0 || len(dom) != 0 {
		t.Fatalf("non-grid initial writes=%d dom=%v, want 0/{}", writes, dom)
	}

	// Pooled element becomes a Grid container.
	apply(gui.A11yNode{Role: gui.AccessRoleGrid, HasGrid: true, RowCount: 4, ColCount: 3})
	wantGrid := map[string]string{"aria-rowcount": "4", "aria-colcount": "3"}
	if !maps.Equal(dom, wantGrid) {
		t.Fatalf("grid dom = %v, want %v", dom, wantGrid)
	}

	// Unchanged sync writes nothing.
	writes = 0
	apply(gui.A11yNode{Role: gui.AccessRoleGrid, HasGrid: true, RowCount: 4, ColCount: 3})
	if writes != 0 {
		t.Fatalf("unchanged grid sync made %d DOM calls, want 0", writes)
	}

	// Reused as a spanning GridCell: removes container attrs, sets cell attrs.
	apply(gui.A11yNode{
		Role: gui.AccessRoleGridCell, HasGrid: true,
		RowIndex: 1, ColIndex: 2, RowSpan: 2, ColSpan: 3,
	})
	wantCell := map[string]string{
		"aria-rowindex": "2",
		"aria-colindex": "3",
		"aria-rowspan":  "2",
		"aria-colspan":  "3",
	}
	if !maps.Equal(dom, wantCell) {
		t.Fatalf("cell dom = %v, want %v", dom, wantCell)
	}

	// Span shrinks back to 1x1: removes rowspan/colspan.
	apply(gui.A11yNode{
		Role: gui.AccessRoleGridCell, HasGrid: true,
		RowIndex: 1, ColIndex: 2, RowSpan: 1, ColSpan: 1,
	})
	wantCell1 := map[string]string{"aria-rowindex": "2", "aria-colindex": "3"}
	if !maps.Equal(dom, wantCell1) {
		t.Fatalf("1x1 cell dom = %v, want %v", dom, wantCell1)
	}

	// Reused for a plain Button (!HasGrid): all 6 grid attributes must be cleared.
	apply(gui.A11yNode{Role: gui.AccessRoleButton, Label: "Save"})
	if len(dom) != 0 {
		t.Fatalf("reused non-grid dom leaked attributes: %v", dom)
	}
}
