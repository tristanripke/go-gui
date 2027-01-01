package gpu

import (
	"math"
	"testing"
)

func TestClampCornerRadii(t *testing.T) {
	t.Run("proportional_clamp", func(t *testing.T) {
		got := ClampCornerRadii(40, 20, [4]float32{30, 30, 0, 0})
		// Horizontal sum 60 > 40 => factor 2/3, vertical TL+BL=30 > 20 => factor 2/3
		const want = float32(20)
		if math.Abs(float64(got[0]-want)) > 1e-4 || math.Abs(float64(got[1]-want)) > 1e-4 {
			t.Fatalf("got %v, want [%v %v 0 0]", got, want, want)
		}
		if got[2] != 0 || got[3] != 0 {
			t.Fatalf("expected square bottom corners, got %v", got)
		}
	})

	t.Run("sanitizes_nan_and_negative", func(t *testing.T) {
		nan := float32(math.NaN())
		inf := float32(math.Inf(1))
		got := ClampCornerRadii(100, 100, [4]float32{nan, -5, inf, 12})
		if got != ([4]float32{0, 0, 0, 12}) {
			t.Fatalf("got %v, want [0 0 0 12]", got)
		}
	})

	t.Run("degenerate_box", func(t *testing.T) {
		if got := ClampCornerRadii(0, 50, [4]float32{8, 8, 8, 8}); got != ([4]float32{}) {
			t.Fatalf("got %v, want zero", got)
		}
	})
}

func TestInsetAndInflateCornerRadii(t *testing.T) {
	in := [4]float32{12, 0, 4, 2}
	if got := InsetCornerRadii(in, 3); got != ([4]float32{9, 0, 1, 0}) {
		t.Fatalf("inset got %v, want [9 0 1 0]", got)
	}
	if got := InflateCornerRadii(in, 2); got != ([4]float32{14, 0, 6, 4}) {
		t.Fatalf("inflate got %v, want [14 0 6 4]", got)
	}
}

func TestSDCornerRadiiBoxCSSL3Asymmetric(t *testing.T) {
	// 100x40 box (hw=50, hh=20) with TL=TR=32, BL=BR=0: CSS L3 keeps r=32
	// because 32+32 <= 100 and 32+0 <= 40, exceeding min(W/2, H/2) = 20.
	cr := [4]float32{32, 32, 0, 0}
	if clamped := ClampCornerRadii(100, 40, cr); clamped != cr {
		t.Fatalf("ClampCornerRadii(100,40,[32 32 0 0]) = %v, want %v", clamped, cr)
	}

	// Point (8, 10) in box coords -> centered (-42, -10).
	// True TL center is (-18, +12); distance = hypot(24, 22) = 32.5576 > 32 -> OUTSIDE.
	// A quadrant-folding SDF capped at 20px would wrongly place this INSIDE (-4.38).
	dOutside := SDCornerRadiiBox(-42, -10, 50, 20, cr)
	wantOutside := float32(math.Hypot(24, 22) - 32)
	if math.Abs(float64(dOutside-wantOutside)) > 1e-3 || dOutside <= 0 {
		t.Fatalf("SD(-42,-10) = %v, want %v (> 0, outside 32px arc)", dOutside, wantOutside)
	}

	// Mirror on TR corner: (+42, -10) -> same outside distance.
	if dTR := SDCornerRadiiBox(42, -10, 50, 20, cr); math.Abs(float64(dTR-wantOutside)) > 1e-3 {
		t.Fatalf("SD(+42,-10) = %v, want %v", dTR, wantOutside)
	}

	// Bottom-left square corner interior: (-48, +18) -> 2px from both left and bottom edges.
	if dBL := SDCornerRadiiBox(-48, 18, 50, 20, cr); math.Abs(float64(dBL-(-2))) > 1e-3 {
		t.Fatalf("SD(-48,+18) = %v, want -2", dBL)
	}

	// Deep inside TL zone but only 9px from bottom edge: (-19, +11) -> exact SDF is -9,
	// not -30.59 (ensuring thick borders never get bites/holes).
	if dDeep := SDCornerRadiiBox(-19, 11, 50, 20, cr); math.Abs(float64(dDeep-(-9))) > 1e-3 {
		t.Fatalf("SD(-19,+11) = %v, want -9", dDeep)
	}

	// Leaf shape 40x40 (hw=20, hh=20) with TL=40, TR=0, BR=40, BL=0:
	// diagonally opposite corner zones overlap; max() intersects them cleanly.
	leaf := [4]float32{40, 0, 40, 0}
	if dTL := SDCornerRadiiBox(-15, -15, 20, 20, leaf); dTL <= 0 {
		t.Fatalf("leaf TL outside (-15,-15) = %v, want > 0", dTL)
	}
	if dBR := SDCornerRadiiBox(15, 15, 20, 20, leaf); dBR <= 0 {
		t.Fatalf("leaf BR outside (+15,+15) = %v, want > 0", dBR)
	}
	if dTR := SDCornerRadiiBox(19, -19, 20, 20, leaf); dTR >= 0 {
		t.Fatalf("leaf sharp TR (+19,-19) = %v, want < 0", dTR)
	}
	if dCenter := SDCornerRadiiBox(0, 0, 20, 20, leaf); dCenter >= 0 {
		t.Fatalf("leaf center (0,0) = %v, want < 0", dCenter)
	}
}
