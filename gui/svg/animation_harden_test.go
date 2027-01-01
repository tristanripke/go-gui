package svg

import (
	"math"
	"testing"

	"github.com/go-gui-org/go-gui/gui"
)

func TestParseTimeValue_RejectsNonFinite(t *testing.T) {
	for _, in := range []string{"NaN", "nan", "inf", "Inf", "+Inf",
		"-Inf", "1e9999s", "1e9999ms", "1e9999"} {
		if v := parseTimeValue(in); v != 0 {
			t.Errorf("parseTimeValue(%q) = %v, want 0", in, v)
		}
	}
}

// NaN needs explicit guard; -Inf and +Inf fall through naturally.
func TestClampCycle_BoundsAndNaN(t *testing.T) {
	cases := []struct {
		in   float32
		want float32
	}{
		{float32(math.NaN()), 0},
		{float32(math.Inf(-1)), 0},
		{float32(math.Inf(1)), maxCycleSec},
	}
	for _, tc := range cases {
		if got := clampCycle(tc.in); got != tc.want {
			t.Errorf("clampCycle(%v) = %v, want %v",
				tc.in, got, tc.want)
		}
	}
}

func TestParseKeySplinesIfSpline_RejectsOutOfRange(t *testing.T) {
	cases := []string{
		`<animate calcMode="spline" keySplines="-0.1 0 1 1">`,
		`<animate calcMode="spline" keySplines="0 0 1.5 1">`,
		`<animate calcMode="spline" keySplines="0 0 NaN 1">`,
		`<animate calcMode="spline" keySplines="0 0 inf 1">`,
	}
	for _, elem := range cases {
		if got := parseKeySplinesIfSpline(elem, 2); got != nil {
			t.Errorf("parseKeySplinesIfSpline(%q) = %v, want nil",
				elem, got)
		}
	}
}

func TestParseKeySplinesIfSpline_AcceptsInRange(t *testing.T) {
	elem := `<animate calcMode="spline" keySplines="0 0 1 1">`
	got := parseKeySplinesIfSpline(elem, 2)
	if len(got) != 4 {
		t.Fatalf("len = %d, want 4", len(got))
	}
}

func TestPutAnimatedScratch_RejectsOversizeBuffer(t *testing.T) {
	p := New()
	sc := &svgTessScratch{
		animated: make([]vectorPath, 0, maxAnimatedScratchCap+1),
	}
	p.putTessScratch(sc)
	// Drain the pool a few times — sync.Pool may return nil
	// legitimately, but must never surface the oversize buffer.
	for range 4 {
		v := p.tessScratchPool.Get()
		if v == nil {
			continue
		}
		got, ok := v.(*svgTessScratch)
		if ok && cap(got.animated) > maxAnimatedScratchCap {
			t.Fatalf("oversize buffer (cap=%d) parked in pool",
				cap(got.animated))
		}
	}
}

func TestPutAnimatedScratch_RetainsModestBuffer(t *testing.T) {
	p := New()
	sc := &svgTessScratch{
		animated: make([]vectorPath, 0, 8),
	}
	p.putTessScratch(sc)
	got := p.getTessScratch()
	if got == nil {
		t.Fatal("getTessScratch returned nil")
	}
	if cap(got.animated) > maxAnimatedScratchCap {
		t.Fatalf("getTessScratch cap=%d exceeds max", cap(got.animated))
	}
}

func TestParseAnimateDashArrayElement_UpperBoundFrames(t *testing.T) {
	var sb []byte
	for i := range maxKeyframes {
		if i > 0 {
			sb = append(sb, ';')
		}
		sb = append(sb, '1', ' ', '2')
	}
	elem := `<animate attributeName="stroke-dasharray" dur="1s" ` +
		`values="` + string(sb) + `">`
	a, ok := parseAnimateDashArrayElement(elem, computedStyle{GroupID: "g"})
	if !ok {
		t.Fatalf("expected ok=true at upper bound")
	}
	if a.Kind != gui.SvgAnimDashArray {
		t.Fatalf("kind=%d", a.Kind)
	}
}

func TestPutTessScratch_ClearsFullPolysCapAndDropsHugeArena(t *testing.T) {
	p := New()
	hugeArena := make([]float32, maxTessPolyArenaCap+1)
	polys := make([][]float32, 4, 8)
	for i := range polys {
		polys[i] = hugeArena[i : i+2 : i+2]
	}
	// Simulate a shorter subsequent path leaving stale slice headers in polys[len:cap].
	polys = polys[:1]
	sc := &svgTessScratch{
		polyArena: hugeArena,
		polys:     polys,
	}
	p.putTessScratch(sc)
	if sc.polyArena != nil {
		t.Fatalf("oversized polyArena was retained (cap=%d)", cap(sc.polyArena))
	}
	full := sc.polys[:cap(sc.polys)]
	for i, s := range full {
		if s != nil {
			t.Fatalf("sc.polys[%d] retained non-nil slice header after putTessScratch", i)
		}
	}
}
