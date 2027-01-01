package soft

import (
	"testing"

	"github.com/go-gui-org/go-gui/gui"
)

func TestSoftTextBreakWordWrapsOverlongToken(t *testing.T) {
	w := gui.NewTestWindow(t, gui.WindowCfg{Width: 200, Height: 200})
	r, err := NewRenderer(w, 1)
	if err != nil {
		t.Fatalf("soft.NewRenderer: %v", err)
	}
	defer r.Release()

	token := "supercalifragilisticexpialidocioussupercalifragilisticexpialidocious"
	const wrapWidth = float32(80)

	plainStyle := gui.TextStyle{Size: 14}
	breakStyle := gui.TextStyle{Size: 14, BreakWord: true}

	plainLayout, err := r.tm.LayoutText(token, plainStyle, wrapWidth)
	if err != nil {
		t.Fatalf("LayoutText(plain): %v", err)
	}
	breakLayout, err := r.tm.LayoutText(token, breakStyle, wrapWidth)
	if err != nil {
		t.Fatalf("LayoutText(BreakWord): %v", err)
	}

	if len(plainLayout.Lines) != 1 {
		t.Fatalf("plain WrapWord lines = %d, want 1 for unbroken token", len(plainLayout.Lines))
	}
	if len(breakLayout.Lines) <= 1 {
		t.Fatalf("BreakWord lines = %d, want > 1 when token exceeds wrapWidth %.0f",
			len(breakLayout.Lines), wrapWidth)
	}
	if breakLayout.Height <= plainLayout.Height {
		t.Fatalf("BreakWord height %.1f must exceed single-line height %.1f",
			breakLayout.Height, plainLayout.Height)
	}
}
