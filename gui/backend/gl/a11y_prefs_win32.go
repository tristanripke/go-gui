//go:build windows && !js

package gl

import (
	"math"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows/registry"
)

// OS text scaling and high-contrast settings on Windows.
//
// Text scaling checks two Windows sources without double-counting
// monitor DPI (which BackingScale reports separately):
//  1. HKCU\Software\Microsoft\Accessibility\TextScaleFactor (100..225),
//     controlled by Settings -> Accessibility -> Text size on Win10/11.
//  2. SPI_GETNONCLIENTMETRICS (lfMessageFont.lfHeight normalized to 96
//     DPI vs the 12 px 9pt Segoe UI baseline) for classic font scaling.
//
// High contrast reads SPI_GETHIGHCONTRAST (HCF_HIGHCONTRASTON).
// Both settings broadcast WM_SETTINGCHANGE when toggled; events_win32.go
// routes that broadcast to systemA11yPrefsChanged.

const (
	spiGetNonClientMetrics = 0x0029
	spiGetHighContrast     = 0x0042
	hcfHighContrastOn      = 0x00000001
	accessibilityRegKey    = `Software\Microsoft\Accessibility`
	baselineMsgFontPx96DPI = 12.0
)

var pSysParamsInfoForDpi = user32.NewProc("SystemParametersInfoForDpi")

type highContrastW struct {
	cbSize            uint32
	dwFlags           uint32
	lpszDefaultScheme *uint16
}

type logFontW struct {
	lfHeight         int32
	lfWidth          int32
	lfEscapement     int32
	lfOrientation    int32
	lfWeight         int32
	lfItalic         uint8
	lfUnderline      uint8
	lfStrikeOut      uint8
	lfCharSet        uint8
	lfOutPrecision   uint8
	lfClipPrecision  uint8
	lfQuality        uint8
	lfPitchAndFamily uint8
	lfFaceName       [32]uint16
}

type nonClientMetricsW struct {
	cbSize             uint32
	iBorderWidth       int32
	iScrollWidth       int32
	iScrollHeight      int32
	iCaptionWidth      int32
	iCaptionHeight     int32
	lfCaptionFont      logFontW
	iSmCaptionWidth    int32
	iSmCaptionHeight   int32
	lfSmCaptionFont    logFontW
	iMenuWidth         int32
	iMenuHeight        int32
	lfMenuFont         logFontW
	lfStatusFont       logFontW
	lfMessageFont      logFontW
	iPaddedBorderWidth int32
}

var (
	winA11yPrefsMu     sync.Mutex
	winTextScaleCBs    = make(map[*nativePlatform]func(float32))
	winHighContrastCBs = make(map[*nativePlatform]func(bool))
	winTextScaleLast   float32
	winTextScaleKnown  bool
	winContrastLast    bool
	winContrastKnown   bool
)

// Injectable query vars so unit tests can feed synthetic readings
// without touching Win32 or the registry.
var (
	winTextScaleQuery    = querySystemTextScale
	winHighContrastQuery = querySystemHighContrast
)

// SystemTextScale reports the OS user text-size multiplier.
func (n *nativePlatform) SystemTextScale() float32 {
	if s, ok := winTextScaleQuery(); ok {
		return s
	}
	return 1.0
}

// SystemHighContrast reports whether Windows High Contrast mode is active.
func (n *nativePlatform) SystemHighContrast() bool {
	on, ok := winHighContrastQuery()
	return ok && on
}

// SetSystemTextScaleCallback registers cb for OS text-scale changes.
func (n *nativePlatform) SetSystemTextScaleCallback(cb func(float32)) {
	winA11yPrefsMu.Lock()
	if cb == nil {
		delete(winTextScaleCBs, n)
		if len(winTextScaleCBs) == 0 {
			winTextScaleKnown = false
		}
		winA11yPrefsMu.Unlock()
		return
	}
	needSeed := !winTextScaleKnown
	winTextScaleCBs[n] = cb
	winA11yPrefsMu.Unlock()
	if needSeed {
		seedSystemTextScale(winTextScaleQuery())
	}
}

// SetSystemHighContrastCallback registers cb for OS high-contrast flips.
func (n *nativePlatform) SetSystemHighContrastCallback(cb func(bool)) {
	winA11yPrefsMu.Lock()
	if cb == nil {
		delete(winHighContrastCBs, n)
		if len(winHighContrastCBs) == 0 {
			winContrastKnown = false
		}
		winA11yPrefsMu.Unlock()
		return
	}
	needSeed := !winContrastKnown
	winHighContrastCBs[n] = cb
	winA11yPrefsMu.Unlock()
	if needSeed {
		seedSystemHighContrast(winHighContrastQuery())
	}
}

func queryAccessibilityTextScaleFactor() (float32, bool) {
	k, err := registry.OpenKey(registry.CURRENT_USER, accessibilityRegKey, registry.QUERY_VALUE)
	if err != nil {
		return 1.0, false
	}
	defer func() { _ = k.Close() }()
	v, _, err := k.GetIntegerValue("TextScaleFactor")
	if err != nil || v < 50 || v > 400 {
		return 1.0, false
	}
	return float32(v) / 100.0, true
}

func currentWin32SystemDPI() uint32 {
	if pGetDpiForSystem.Find() == nil {
		if sysDPI, _, _ := pGetDpiForSystem.Call(); sysDPI >= 48 {
			return uint32(sysDPI)
		}
	}
	return 96
}

func queryNonClientMetricsTextScale() (float32, bool) {
	return queryNonClientMetricsTextScaleAtDPI(currentWin32SystemDPI())
}

func queryNonClientMetricsTextScaleAtDPI(dpi uint32) (float32, bool) {
	if dpi < 48 {
		dpi = 96
	}
	var ncm nonClientMetricsW
	ncm.cbSize = uint32(unsafe.Sizeof(ncm))
	dpiScale := float32(dpi) / 96.0
	var ok bool
	if pSysParamsInfoForDpi.Find() == nil {
		r, _, _ := pSysParamsInfoForDpi.Call(
			spiGetNonClientMetrics,
			uintptr(ncm.cbSize),
			uintptr(unsafe.Pointer(&ncm)),
			0,
			uintptr(dpi),
		)
		ok = r != 0
	}
	if !ok {
		r, _, _ := pSysParamsInfoW.Call(
			spiGetNonClientMetrics,
			uintptr(ncm.cbSize),
			uintptr(unsafe.Pointer(&ncm)),
			0,
		)
		if r == 0 {
			return 1.0, false
		}
		dpiScale = float32(currentWin32SystemDPI()) / 96.0
	}
	h := ncm.lfMessageFont.lfHeight
	if h < 0 {
		h = -h
	}
	if h == 0 {
		return 1.0, false
	}
	scale := (float32(h) / dpiScale) / baselineMsgFontPx96DPI
	if math.IsNaN(float64(scale)) || math.IsInf(float64(scale), 0) || scale <= 0 {
		return 1.0, false
	}
	return scale, true
}

func combineWindowsTextScale(regScale float32, regOK bool, ncmScale float32, ncmOK bool) (float32, bool) {
	switch {
	case regOK && regScale != 1.0 && ncmOK && ncmScale > regScale:
		return ncmScale, true
	case regOK && regScale != 1.0:
		return regScale, true
	case ncmOK:
		return ncmScale, true
	case regOK:
		return regScale, true
	default:
		return 1.0, false
	}
}

func querySystemTextScale() (float32, bool) {
	regScale, regOK := queryAccessibilityTextScaleFactor()
	ncmScale, ncmOK := queryNonClientMetricsTextScale()
	return combineWindowsTextScale(regScale, regOK, ncmScale, ncmOK)
}

func querySystemHighContrast() (bool, bool) {
	var hc highContrastW
	hc.cbSize = uint32(unsafe.Sizeof(hc))
	r, _, _ := pSysParamsInfoW.Call(
		spiGetHighContrast,
		uintptr(hc.cbSize),
		uintptr(unsafe.Pointer(&hc)),
		0,
	)
	if r == 0 {
		return false, false
	}
	return hc.dwFlags&hcfHighContrastOn != 0, true
}

// systemA11yPrefsChanged runs on the WndProc thread after WM_SETTINGCHANGE.
func systemA11yPrefsChanged() {
	winA11yPrefsMu.Lock()
	wantScale := len(winTextScaleCBs) > 0
	wantContrast := len(winHighContrastCBs) > 0
	winA11yPrefsMu.Unlock()
	if wantScale {
		s, ok := winTextScaleQuery()
		noteSystemTextScale(s, ok)
	}
	if wantContrast {
		on, ok := winHighContrastQuery()
		noteSystemHighContrast(on, ok)
	}
}

func seedSystemTextScale(s float32, ok bool) {
	if !ok {
		return
	}
	winA11yPrefsMu.Lock()
	if !winTextScaleKnown {
		winTextScaleKnown, winTextScaleLast = true, s
	}
	winA11yPrefsMu.Unlock()
}

func noteSystemTextScale(s float32, ok bool) {
	if !ok {
		return
	}
	winA11yPrefsMu.Lock()
	if winTextScaleKnown && s == winTextScaleLast {
		winA11yPrefsMu.Unlock()
		return
	}
	winTextScaleKnown, winTextScaleLast = true, s
	cbs := make([]func(float32), 0, len(winTextScaleCBs))
	for _, cb := range winTextScaleCBs {
		cbs = append(cbs, cb)
	}
	winA11yPrefsMu.Unlock()
	for _, cb := range cbs {
		cb(s)
	}
}

func seedSystemHighContrast(on, ok bool) {
	if !ok {
		return
	}
	winA11yPrefsMu.Lock()
	if !winContrastKnown {
		winContrastKnown, winContrastLast = true, on
	}
	winA11yPrefsMu.Unlock()
}

func noteSystemHighContrast(on, ok bool) {
	if !ok {
		return
	}
	winA11yPrefsMu.Lock()
	if winContrastKnown && on == winContrastLast {
		winA11yPrefsMu.Unlock()
		return
	}
	winContrastKnown, winContrastLast = true, on
	cbs := make([]func(bool), 0, len(winHighContrastCBs))
	for _, cb := range winHighContrastCBs {
		cbs = append(cbs, cb)
	}
	winA11yPrefsMu.Unlock()
	for _, cb := range cbs {
		cb(on)
	}
}
