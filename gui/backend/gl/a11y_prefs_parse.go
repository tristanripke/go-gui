//go:build !js && !android

package gl

import (
	"math"
	"strconv"
	"strings"
)

// parseGsettingsTextScale parses `gsettings get org.gnome.desktop.interface
// text-scaling-factor` output (e.g. "1.25\n") into a scale factor.
// Shared across platforms so unit tests run everywhere.
func parseGsettingsTextScale(s string) (float32, bool) {
	fields := strings.Fields(s)
	if len(fields) == 0 {
		return 1.0, false
	}
	// Accept either bare `get` output ("1.25") or `monitor` lines whose
	// value is the last token.
	v, err := strconv.ParseFloat(fields[len(fields)-1], 32)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) || v <= 0 {
		return 1.0, false
	}
	return float32(v), true
}

// parseGsettingsHighContrast parses `gsettings get
// org.gnome.desktop.a11y.interface high-contrast` output ("true"/"false").
func parseGsettingsHighContrast(s string) (bool, bool) {
	switch {
	case strings.Contains(s, "true"):
		return true, true
	case strings.Contains(s, "false"):
		return false, true
	default:
		return false, false
	}
}

// parseGsettingsHighContrastTheme reports whether a GTK theme name
// indicates a high-contrast theme (fallback when a11y schema is absent).
func parseGsettingsHighContrastTheme(s string) (bool, bool) {
	trimmed := strings.TrimSpace(s)
	if trimmed == "" {
		return false, false
	}
	return strings.Contains(strings.ToLower(trimmed), "highcontrast"), true
}
