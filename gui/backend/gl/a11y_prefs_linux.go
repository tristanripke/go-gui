//go:build linux && !js && !android

package gl

import (
	"bufio"
	"bytes"
	"errors"
	"io"
	"math"
	"os/exec"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// Cached OS text scaling and high-contrast queries and live change monitors
// on Linux (GNOME gsettings). Uses the same lock-free TTL cache pattern as
// PrefersReducedMotion in appearance_x11.go so calling from the frame loop
// never blocks on a subprocess, and shares the same monitorSysProcAttr
// lifecycle for live gsettings change callbacks.

const (
	a11yInterfaceSchema = "org.gnome.desktop.a11y.interface"
	highContrastKey     = "high-contrast"
	textScaleKey        = "text-scaling-factor"
	gtkThemeKey         = "gtk-theme"

	maxMonitorStderrBytes = 512
	maxMonitorQuickFails  = 3
)

const (
	hcUnread uint32 = iota
	hcOff
	hcOn
)

var (
	a11yPrefsTTL        = 2 * time.Second
	a11yPrefsEpoch      = time.Now()
	a11yMonRestartDelay = monitorRestartDelay
)

var textScaleCache struct {
	bits       atomic.Uint32 // math.Float32bits; 0 = unread
	readAt     atomic.Int64
	refreshing atomic.Bool
}

var highContrastCache struct {
	value      atomic.Uint32 // hcUnread / hcOff / hcOn
	readAt     atomic.Int64
	refreshing atomic.Bool
}

var (
	linuxTextScaleQuery    = queryLinuxTextScale
	linuxHighContrastQuery = queryLinuxHighContrast
	textScaleMonCmd        = []string{"gsettings", "monitor", gsettingsSchema, textScaleKey}
	highContrastMonCmd     = []string{"gsettings", "monitor", a11yInterfaceSchema, highContrastKey}
)

type linuxA11yMonitor struct {
	cmd      *exec.Cmd
	stopCh   chan struct{}
	reaped   chan struct{}
	stopOnce sync.Once
	stopping atomic.Bool
}

func (m *linuxA11yMonitor) kill() {
	m.stopOnce.Do(func() {
		m.stopping.Store(true)
		close(m.stopCh)
		if m.cmd != nil && m.cmd.Process != nil {
			_ = m.cmd.Process.Kill()
		}
	})
}

type limitedStderrBuf struct {
	buf bytes.Buffer
}

func (b *limitedStderrBuf) Write(p []byte) (int, error) {
	rem := maxMonitorStderrBytes - b.buf.Len()
	if rem > 0 {
		if len(p) > rem {
			b.buf.Write(p[:rem])
		} else {
			b.buf.Write(p)
		}
	}
	return len(p), nil
}

func (b *limitedStderrBuf) String() string {
	return b.buf.String()
}

func isMissingGsettingsSchemaErr(stderr string) bool {
	s := strings.ToLower(stderr)
	return strings.Contains(s, "no such schema") ||
		strings.Contains(s, "no such key") ||
		(strings.Contains(s, "schema") && strings.Contains(s, "not installed"))
}

var (
	linuxA11yMu          sync.Mutex
	linuxTextScaleCBs    = make(map[*nativePlatform]func(float32))
	linuxContrastCBs     = make(map[*nativePlatform]func(bool))
	linuxScaleMon        *linuxA11yMonitor
	linuxContrastMon     *linuxA11yMonitor
	linuxScaleDisabled   bool
	linuxContrastDisable bool
	linuxScaleLast       float32
	linuxScaleKnown      bool
	linuxContrastLast    bool
	linuxContrastKnow    bool
)

func validLinuxTextScale(scale float32) bool {
	return !math.IsNaN(float64(scale)) && !math.IsInf(float64(scale), 0) && scale > 0
}

// SystemTextScale reports the cached GNOME text-scaling-factor.
func (n *nativePlatform) SystemTextScale() float32 {
	b := textScaleCache.bits.Load()
	if b == 0 {
		storeLinuxTextScale(linuxTextScaleQuery())
		b = textScaleCache.bits.Load()
		if b == 0 {
			return 1.0
		}
		s := math.Float32frombits(b)
		if !validLinuxTextScale(s) {
			return 1.0
		}
		return s
	}
	age := time.Since(a11yPrefsEpoch) - time.Duration(textScaleCache.readAt.Load())
	if age >= a11yPrefsTTL && textScaleCache.refreshing.CompareAndSwap(false, true) {
		query := linuxTextScaleQuery
		go func() {
			defer textScaleCache.refreshing.Store(false)
			storeLinuxTextScale(query())
		}()
	}
	s := math.Float32frombits(b)
	if !validLinuxTextScale(s) {
		return 1.0
	}
	return s
}

func storeLinuxTextScale(scale float32, ok bool) {
	if !ok || !validLinuxTextScale(scale) {
		scale = 1.0
	}
	textScaleCache.readAt.Store(int64(time.Since(a11yPrefsEpoch)))
	textScaleCache.bits.Store(math.Float32bits(scale))
}

// SystemHighContrast reports the cached GNOME high-contrast setting.
func (n *nativePlatform) SystemHighContrast() bool {
	v := highContrastCache.value.Load()
	if v == hcUnread {
		storeLinuxHighContrast(linuxHighContrastQuery())
		return highContrastCache.value.Load() == hcOn
	}
	age := time.Since(a11yPrefsEpoch) - time.Duration(highContrastCache.readAt.Load())
	if age >= a11yPrefsTTL && highContrastCache.refreshing.CompareAndSwap(false, true) {
		query := linuxHighContrastQuery
		go func() {
			defer highContrastCache.refreshing.Store(false)
			storeLinuxHighContrast(query())
		}()
	}
	return v == hcOn
}

func storeLinuxHighContrast(on, ok bool) {
	v := hcOff
	if ok && on {
		v = hcOn
	}
	highContrastCache.readAt.Store(int64(time.Since(a11yPrefsEpoch)))
	highContrastCache.value.Store(v)
}

// SetSystemTextScaleCallback registers cb for live GNOME text-scaling-factor
// changes. A nil cb unregisters and stops the monitor when no subscribers remain.
func (n *nativePlatform) SetSystemTextScaleCallback(cb func(float32)) {
	var stopMon *linuxA11yMonitor
	linuxA11yMu.Lock()
	if cb == nil {
		delete(linuxTextScaleCBs, n)
		if len(linuxTextScaleCBs) == 0 {
			stopMon = detachMonitorLocked(&linuxScaleMon)
			linuxScaleKnown = false
		}
		linuxA11yMu.Unlock()
		if stopMon != nil {
			<-stopMon.reaped
		}
		return
	}
	linuxTextScaleCBs[n] = cb
	if linuxScaleMon == nil && !linuxScaleDisabled {
		linuxScaleMon = startLinuxGsettingsMonitorLocked(
			textScaleMonCmd, &linuxScaleMon, &linuxScaleDisabled,
			func() bool { return len(linuxTextScaleCBs) > 0 },
			handleLinuxTextScaleLine, 0,
		)
	}
	linuxA11yMu.Unlock()
}

// SetSystemHighContrastCallback registers cb for live GNOME high-contrast
// changes. A nil cb unregisters and stops the monitor when no subscribers remain.
func (n *nativePlatform) SetSystemHighContrastCallback(cb func(bool)) {
	var stopMon *linuxA11yMonitor
	linuxA11yMu.Lock()
	if cb == nil {
		delete(linuxContrastCBs, n)
		if len(linuxContrastCBs) == 0 {
			stopMon = detachMonitorLocked(&linuxContrastMon)
			linuxContrastKnow = false
		}
		linuxA11yMu.Unlock()
		if stopMon != nil {
			<-stopMon.reaped
		}
		return
	}
	linuxContrastCBs[n] = cb
	if linuxContrastMon == nil && !linuxContrastDisable {
		linuxContrastMon = startLinuxGsettingsMonitorLocked(
			highContrastMonCmd, &linuxContrastMon, &linuxContrastDisable,
			func() bool { return len(linuxContrastCBs) > 0 },
			handleLinuxHighContrastLine, 0,
		)
	}
	linuxA11yMu.Unlock()
}

func detachMonitorLocked(slot **linuxA11yMonitor) *linuxA11yMonitor {
	mon := *slot
	*slot = nil
	if mon != nil {
		mon.kill()
	}
	return mon
}

func handleLinuxTextScaleLine(line string) {
	scale, ok := parseGsettingsTextScale(line)
	if !ok || !validLinuxTextScale(scale) {
		return
	}
	storeLinuxTextScale(scale, true)
	notifyLinuxTextScale(scale)
}

func handleLinuxHighContrastLine(line string) {
	on, ok := parseGsettingsHighContrast(line)
	if !ok {
		return
	}
	storeLinuxHighContrast(on, true)
	notifyLinuxHighContrast(on)
}

// startLinuxGsettingsMonitorLocked spawns argv and starts the sole reader
// goroutine that owns stdout scanning and cmd.Wait() reaping (preventing
// concurrent Wait/StdoutPipe races and non-GNOME zombie leaks).
func startLinuxGsettingsMonitorLocked(
	argv []string,
	slot **linuxA11yMonitor,
	disabled *bool,
	hasSubs func() bool,
	onLine func(string),
	fails int,
) *linuxA11yMonitor {
	if len(argv) == 0 {
		*disabled = true
		return nil
	}
	cmd := exec.Command(argv[0], argv[1:]...)
	cmd.SysProcAttr = monitorSysProcAttr()
	var stderrBuf limitedStderrBuf
	cmd.Stderr = &stderrBuf
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil
	}
	if err := cmd.Start(); err != nil {
		if errors.Is(err, exec.ErrNotFound) {
			*disabled = true
		}
		return nil
	}
	mon := &linuxA11yMonitor{
		cmd:    cmd,
		stopCh: make(chan struct{}),
		reaped: make(chan struct{}),
	}
	go runLinuxA11yMonitor(mon, stdout, &stderrBuf, argv, slot, disabled, hasSubs, onLine, fails)
	return mon
}

func runLinuxA11yMonitor(
	mon *linuxA11yMonitor,
	stdout io.Reader,
	stderrBuf *limitedStderrBuf,
	argv []string,
	slot **linuxA11yMonitor,
	disabled *bool,
	hasSubs func() bool,
	onLine func(string),
	fails int,
) {
	gotOutput := false
	sc := bufio.NewScanner(stdout)
	for sc.Scan() {
		gotOutput = true
		onLine(sc.Text())
	}
	// Only this goroutine calls cmd.Wait(), strictly after sc.Scan() finishes,
	// so StdoutPipe is never closed concurrently and every child is always reaped.
	waitErr := mon.cmd.Wait()
	close(mon.reaped)

	if mon.stopping.Load() {
		return
	}

	linuxA11yMu.Lock()
	if *slot != mon || !hasSubs() {
		linuxA11yMu.Unlock()
		return
	}
	if waitErr != nil && isMissingGsettingsSchemaErr(stderrBuf.String()) {
		*slot = nil
		*disabled = true
		linuxA11yMu.Unlock()
		return
	}
	nextFails := fails + 1
	if gotOutput {
		nextFails = 0
	}
	if nextFails >= maxMonitorQuickFails {
		*slot = nil
		*disabled = true
		linuxA11yMu.Unlock()
		return
	}
	delay := a11yMonRestartDelay
	if nextFails > 1 {
		delay <<= min(nextFails-1, 3)
	}
	linuxA11yMu.Unlock()

	timer := time.NewTimer(delay)
	select {
	case <-mon.stopCh:
		timer.Stop()
		return
	case <-timer.C:
	}

	linuxA11yMu.Lock()
	if !mon.stopping.Load() && *slot == mon && hasSubs() && !*disabled {
		*slot = startLinuxGsettingsMonitorLocked(argv, slot, disabled, hasSubs, onLine, nextFails)
	} else if *slot == mon {
		*slot = nil
	}
	linuxA11yMu.Unlock()
}

func notifyLinuxTextScale(scale float32) {
	if !validLinuxTextScale(scale) {
		return
	}
	linuxA11yMu.Lock()
	if linuxScaleKnown && scale == linuxScaleLast {
		linuxA11yMu.Unlock()
		return
	}
	linuxScaleKnown = true
	linuxScaleLast = scale
	cbs := make([]func(float32), 0, len(linuxTextScaleCBs))
	for _, cb := range linuxTextScaleCBs {
		cbs = append(cbs, cb)
	}
	linuxA11yMu.Unlock()
	for _, cb := range cbs {
		cb(scale)
	}
}

func notifyLinuxHighContrast(on bool) {
	linuxA11yMu.Lock()
	if linuxContrastKnow && on == linuxContrastLast {
		linuxA11yMu.Unlock()
		return
	}
	linuxContrastKnow = true
	linuxContrastLast = on
	cbs := make([]func(bool), 0, len(linuxContrastCBs))
	for _, cb := range linuxContrastCBs {
		cbs = append(cbs, cb)
	}
	linuxA11yMu.Unlock()
	for _, cb := range cbs {
		cb(on)
	}
}

func queryLinuxTextScale() (float32, bool) {
	out, err := exec.Command("gsettings", "get", gsettingsSchema, textScaleKey).Output()
	if err != nil {
		return 1.0, false
	}
	return parseGsettingsTextScale(string(out))
}

func queryLinuxHighContrast() (bool, bool) {
	if out, err := exec.Command("gsettings", "get", a11yInterfaceSchema, highContrastKey).Output(); err == nil {
		if on, ok := parseGsettingsHighContrast(string(out)); ok {
			return on, true
		}
	}
	if out, err := exec.Command("gsettings", "get", gsettingsSchema, gtkThemeKey).Output(); err == nil {
		return parseGsettingsHighContrastTheme(string(out))
	}
	return false, false
}
