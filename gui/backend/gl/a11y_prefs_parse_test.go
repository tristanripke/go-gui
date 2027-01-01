//go:build !js && !android

package gl

import "testing"

func TestParseGsettingsTextScale(t *testing.T) {
	tests := []struct {
		in     string
		want   float32
		wantOK bool
	}{
		{"1.25\n", 1.25, true},
		{"1.0", 1.0, true},
		{"org.gnome.desktop.interface text-scaling-factor: 1.5\n", 1.5, true},
		{"0\n", 1.0, false},
		{"-1.0\n", 1.0, false},
		{"NaN\n", 1.0, false},
		{"", 1.0, false},
	}
	for _, tc := range tests {
		got, ok := parseGsettingsTextScale(tc.in)
		if ok != tc.wantOK || got != tc.want {
			t.Errorf("parseGsettingsTextScale(%q) = (%v, %v), want (%v, %v)",
				tc.in, got, ok, tc.want, tc.wantOK)
		}
	}
}

func TestParseGsettingsHighContrast(t *testing.T) {
	if on, ok := parseGsettingsHighContrast("true\n"); !ok || !on {
		t.Fatalf("expected (true, true), got (%v, %v)", on, ok)
	}
	if on, ok := parseGsettingsHighContrast("false\n"); !ok || on {
		t.Fatalf("expected (false, true), got (%v, %v)", on, ok)
	}
	if _, ok := parseGsettingsHighContrast("unknown"); ok {
		t.Fatal("expected ok=false for unknown output")
	}
	if on, ok := parseGsettingsHighContrastTheme("'HighContrastInverse'\n"); !ok || !on {
		t.Fatalf("expected HighContrast theme true, got (%v, %v)", on, ok)
	}
	if on, ok := parseGsettingsHighContrastTheme("'Adwaita'\n"); !ok || on {
		t.Fatalf("expected Adwaita theme false, got (%v, %v)", on, ok)
	}
}
