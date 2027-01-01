//go:build darwin && arm64 && !ios

package metal

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/go-gui-org/go-gui/gui"
)

func TestA11ySyncBridge_ZeroCount(t *testing.T) {
	// Zero or negative count must push the empty clear without
	// panicking, even with no window behind the token.
	a11ySyncBridge(0, nil, 0, 0, 0)
	a11ySyncBridge(0, nil, -1, 0, 0)
}

func TestA11ySyncBridge_CountBeyondNodesClears(t *testing.T) {
	// A count past the slice end clamps instead of panicking: nil
	// nodes clear, a short slice syncs only what it holds. A token
	// with no tree resolves to no context, so both paths return.
	a11ySyncBridge(0, nil, 3, 0, 0)
	a11ySyncBridge(0, []gui.A11yNode{{Role: gui.AccessRoleButton}}, 3, 0, 600)
}

func TestSetA11yCallback(t *testing.T) {
	called := false
	const token = 1
	setA11yCallback(token, func(action, index int) {
		called = true
	})
	goA11yAction(1, 2, token)
	if !called {
		t.Fatal("callback not invoked via goA11yAction")
	}
	// Nil callback must not panic.
	setA11yCallback(token, nil)
	goA11yAction(0, 0, token)
}

// Actions must reach the owning window's callback: with two windows
// live, window 1's VoiceOver press must not fire window 2's handler.
func TestA11yCallbacksRoutePerWindow(t *testing.T) {
	var got1, got2 [][2]int
	setA11yCallback(11, func(action, index int) {
		got1 = append(got1, [2]int{action, index})
	})
	setA11yCallback(22, func(action, index int) {
		got2 = append(got2, [2]int{action, index})
	})
	t.Cleanup(func() {
		clearA11yCallback(11)
		clearA11yCallback(22)
	})

	goA11yAction(0, 3, 11)
	if len(got1) != 1 || got1[0] != [2]int{0, 3} {
		t.Errorf("window 1 actions: got %v, want [[0 3]]", got1)
	}
	if len(got2) != 0 {
		t.Errorf("window 2 heard window 1's action: %v", got2)
	}

	// Destroying one window's callback must not disturb the other's.
	clearA11yCallback(11)
	goA11yAction(0, 3, 11)
	goA11yAction(4, 5, 22)
	if len(got1) != 1 {
		t.Errorf("cleared callback still fires: %v", got1)
	}
	if len(got2) != 1 || got2[0] != [2]int{4, 5} {
		t.Errorf("window 2 actions: got %v, want [[4 5]]", got2)
	}
}

func TestTruncateA11yTextRuneBoundary(t *testing.T) {
	if got := truncateA11yText("short", maxA11yAnnounceLen); got != "short" {
		t.Errorf("short string changed: %q", got)
	}
	long := strings.Repeat("é", maxA11yAnnounceLen)
	got := truncateA11yText(long, maxA11yAnnounceLen)
	if len(got) > maxA11yAnnounceLen {
		t.Errorf("capped length %d, want <= %d", len(got), maxA11yAnnounceLen)
	}
	if !utf8.ValidString(got) {
		t.Error("truncated text is not valid UTF-8")
	}
	// An odd cap lands mid-rune and must back off one byte: "é" is
	// 2 bytes, so a cap of 7 keeps 3 runes, not 3 runes and a half.
	if odd := truncateA11yText(long, 7); odd != strings.Repeat("é", 3) {
		t.Errorf("odd cap split a rune: %q", odd)
	}
}

func TestA11yGridHelpers(t *testing.T) {
	// Tree layout:
	// 0: Grid A (children: 1, 2, 3, 4, 5)
	//   1: ColHeader (row 0, col 0)
	//   2: ColHeader (row 0, col 1, colSpan 2)
	//   3: RowHeader (row 1, col 0)
	//   4: GridCell  (row 1, col 2)
	//   5: Nested Grid B (children: 6)
	//     6: ColHeader (row 0, col 2) -- must not leak into Grid A
	// 7: Non-grid Button
	// 8: Sibling Grid C (children: 9)
	//   9: ColHeader (row 0, col 2) -- must not leak into Grid A
	ctx := &a11yCtx{
		active: 10,
		elems: []a11yElem{
			{role: gui.AccessRoleGrid, parent: -1, children: []int{1, 2, 3, 4, 5}, hasGrid: true},
			{role: gui.AccessRoleColumnHeader, parent: 0, hasGrid: true, rowIndex: 0, colIndex: 0, rowSpan: 1, colSpan: 1},
			{role: gui.AccessRoleColumnHeader, parent: 0, hasGrid: true, rowIndex: 0, colIndex: 1, rowSpan: 1, colSpan: 2},
			{role: gui.AccessRoleRowHeader, parent: 0, hasGrid: true, rowIndex: 1, colIndex: 0, rowSpan: 1, colSpan: 1},
			{role: gui.AccessRoleGridCell, parent: 0, hasGrid: true, rowIndex: 1, colIndex: 2, rowSpan: 1, colSpan: 1},
			{role: gui.AccessRoleGrid, parent: 0, children: []int{6}, hasGrid: true},
			{role: gui.AccessRoleColumnHeader, parent: 5, hasGrid: true, rowIndex: 0, colIndex: 2, rowSpan: 1, colSpan: 1},
			{role: gui.AccessRoleButton, parent: -1},
			{role: gui.AccessRoleGrid, parent: -1, children: []int{9}, hasGrid: true},
			{role: gui.AccessRoleColumnHeader, parent: 8, hasGrid: true, rowIndex: 0, colIndex: 2, rowSpan: 1, colSpan: 1},
		},
	}

	// Grid container itself must return {nsNotFound, 0}, not {0, 1}.
	notFound := a11yRange{Loc: uint64(nsNotFound), Len: 0}
	if got := a11yRowIndexRange(&ctx.elems[0]); got != notFound {
		t.Fatalf("grid container row range = %+v, want %+v", got, notFound)
	}
	if got := a11yColumnIndexRange(&ctx.elems[0]); got != notFound {
		t.Fatalf("grid container col range = %+v, want %+v", got, notFound)
	}
	// Non-grid button and nil element return {nsNotFound, 0}.
	if got := a11yRowIndexRange(&ctx.elems[7]); got != notFound {
		t.Fatalf("button row range = %+v, want %+v", got, notFound)
	}
	if got := a11yColumnIndexRange(nil); got != notFound {
		t.Fatalf("nil col range = %+v, want %+v", got, notFound)
	}
	// Cell and header roles return their exact index/span ranges.
	if got := a11yRowIndexRange(&ctx.elems[4]); got != (a11yRange{Loc: 1, Len: 1}) {
		t.Fatalf("cell row range = %+v, want {1, 1}", got)
	}
	if got := a11yColumnIndexRange(&ctx.elems[2]); got != (a11yRange{Loc: 1, Len: 2}) {
		t.Fatalf("spanned col header range = %+v, want {1, 2}", got)
	}

	// Non-grid controls do not support grid headers (a11yGridHeaders returns 0).
	if a11ySupportsGridHeaders(&ctx.elems[7]) {
		t.Fatal("button must not support grid headers")
	}
	if a11ySupportsGridHeaders(nil) {
		t.Fatal("nil must not support grid headers")
	}
	if !a11ySupportsGridHeaders(&ctx.elems[0]) || !a11ySupportsGridHeaders(&ctx.elems[4]) {
		t.Fatal("grid and grid cell must support grid headers")
	}

	// Grid A headers stay scoped to Grid A's subtree (no nested Grid B or sibling Grid C).
	gridCols := a11yGridHeaderIndices(ctx, 0, gui.AccessRoleColumnHeader)
	if len(gridCols) != 2 || gridCols[0] != 1 || gridCols[1] != 2 {
		t.Fatalf("Grid A column headers = %v, want [1 2]", gridCols)
	}
	gridRows := a11yGridHeaderIndices(ctx, 0, gui.AccessRoleRowHeader)
	if len(gridRows) != 1 || gridRows[0] != 3 {
		t.Fatalf("Grid A row headers = %v, want [3]", gridRows)
	}

	// Cell at (1, 2) matches spanned column header 2 (cols 1..3) and row header 3,
	// excluding nested/sibling headers at col 2.
	cellCols := a11yGridHeaderIndices(ctx, 4, gui.AccessRoleColumnHeader)
	if len(cellCols) != 1 || cellCols[0] != 2 {
		t.Fatalf("cell(1,2) column headers = %v, want [2]", cellCols)
	}
	cellRows := a11yGridHeaderIndices(ctx, 4, gui.AccessRoleRowHeader)
	if len(cellRows) != 1 || cellRows[0] != 3 {
		t.Fatalf("cell(1,2) row headers = %v, want [3]", cellRows)
	}
	if got := a11yGridHeaderIndices(ctx, 7, gui.AccessRoleColumnHeader); got != nil {
		t.Fatalf("button headers = %v, want nil", got)
	}
}
