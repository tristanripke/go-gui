package svg

import (
	"fmt"
	"io"
	"math"
	"os"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/go-gui-org/go-gui/gui/svg/css"
)

// maxElementIDLen caps pseudo-state element IDs forwarded into the
// cascade. SVG ids in practice are short (icon-set IDs rarely exceed
// 64 bytes); a cap protects the cache key, hash mixer, and per-
// element ID compare from a hostile multi-MB id.
const maxElementIDLen = 256

// maxFlatnessTolerance caps the upper bound on user-supplied
// FlatnessTolerance. Beyond a few units the tessellator collapses
// curves to chords already; refusing absurd values keeps the floor
// math, cache keying, and hash mixing on safe ranges.
const maxFlatnessTolerance float32 = 64

// sanitizeFlatness drops NaN/Inf/negative inputs and caps the upper
// bound. Returning 0 disables the override and falls back to the
// built-in 0.15 floor.
func sanitizeFlatness(t float32) float32 {
	t64 := float64(t)
	if math.IsNaN(t64) || math.IsInf(t64, 0) || t <= 0 {
		return 0
	}
	if t > maxFlatnessTolerance {
		return maxFlatnessTolerance
	}
	return t
}

// clampElementID truncates s to maxElementIDLen bytes, then
// drops a trailing partial rune so the cut never hands a broken
// encoding to the cascade or the hash mixer. Only the tail can
// break: the cut point is the one new edge. The cascade compares
// IDs by exact match so trimming a hostile string still produces
// correct (no-match) behavior.
func clampElementID(s string) string {
	if len(s) <= maxElementIDLen {
		return s
	}
	s = s[:maxElementIDLen]
	for len(s) > 0 {
		r, size := utf8.DecodeLastRuneInString(s)
		if r != utf8.RuneError || size > 1 {
			break
		}
		s = s[:len(s)-1]
	}
	return s
}

// ParseOptions controls environment-dependent parsing behavior.
// PrefersReducedMotion is the snapshot fed to
// `@media (prefers-reduced-motion: reduce)` evaluation; see
// docs/svg-css-design.md "prefers-reduced-motion".
// FlatnessTolerance overrides the tessellation tolerance floor when
// > 0. HoveredElementID / FocusedElementID feed :hover / :focus
// pseudo-class matching during the cascade.
type parseOptions struct {
	HoveredElementID     string
	FocusedElementID     string
	FlatnessTolerance    float32
	PrefersReducedMotion bool
}

// parseSvg parses an SVG string and returns a VectorGraphic.
func parseSvg(content string) (*vectorGraphic, error) {
	return parseSvgWith(content, parseOptions{})
}

func parseSvgRootViewport(root *xmlNode, vg *vectorGraphic) {
	// viewBox on root. Fall back to lowercase "viewbox" — SVG-in-HTML
	// authoring (and several svg-spinners assets) ship the attribute
	// lowercased; XHTML strict-mode is rare in the wild.
	vb, ok := root.attr("viewBox")
	if !ok {
		vb, ok = root.attr("viewbox")
	}
	if ok {
		var vbBuf [4]float32
		nums := appendNumberList(vbBuf[:0], vb)
		if len(nums) >= 4 {
			vg.ViewBoxX = nums[0]
			vg.ViewBoxY = nums[1]
			vg.Width = clampViewBoxDim(nums[2])
			vg.Height = clampViewBoxDim(nums[3])
		}
	} else {
		if w, ok := root.attr("width"); ok {
			vg.Width = clampViewBoxDim(parseLength(w))
		}
		if h, ok := root.attr("height"); ok {
			vg.Height = clampViewBoxDim(parseLength(h))
		}
	}
	vg.A11y = parseRootA11y(root)
	if par, ok := root.attr("preserveAspectRatio"); ok {
		vg.PreserveAlign, vg.PreserveSlice = parsePreserveAspectRatio(par)
	}
}

// parseSvgWith is the options-aware variant of parseSvg. opts is
// snapshotted into the cascade (e.g. for @media reduced-motion).
func parseSvgWith(content string, opts parseOptions) (*vectorGraphic, error) {
	if len(content) > maxSvgFileSize {
		return nil, fmt.Errorf("svg: content too large: %d bytes", len(content))
	}
	root, meta, err := decodeSvgTreeWithMeta(content, false)
	if err != nil {
		return nil, err
	}
	if meta.hasUse {
		populateCompatTree(root)
		expandUseElements(root)
		// <use> expansion may synthesize <defs><clipPath> or clone
		// arbitrary subtrees, so enable all def/style passes.
		meta.hasDefs = true
		meta.hasClip = true
		meta.hasGrad = true
		meta.hasFilter = true
		meta.hasStyle = true
	}

	vg := &vectorGraphic{
		Width:  defaultIconSize,
		Height: defaultIconSize,
	}
	parseSvgRootViewport(root, vg)

	// Pre-pass: extract <defs> only when matching tags exist.
	if meta.hasClip {
		vg.clipPaths = parseDefsClipPaths(root)
	}
	if meta.hasGrad {
		vg.Gradients = parseDefsGradients(root)
	}
	if meta.hasFilter {
		vg.Filters = parseDefsFilters(root)
	}
	if meta.hasDefs {
		vg.DefsPaths = parseDefsPaths(root)
	}

	// viewBox offset is applied at render time; triangles, animation
	// centers, and motion paths all stay in raw viewBox space.
	var sheet css.Stylesheet
	if meta.hasStyle {
		if blocks := collectStyleBlocks(root); blocks != "" {
			sheet = css.ParseFull(blocks, css.ParseOptions{
				PrefersReducedMotion: opts.PrefersReducedMotion,
			})
		}
	}
	state := &parseState{
		defsPaths:    vg.DefsPaths,
		cssRules:     sheet.Rules,
		cssKeyframes: sheet.Keyframes,
		hoveredID:    clampElementID(opts.HoveredElementID),
		focusedID:    clampElementID(opts.FocusedElementID),
		curViewport: viewportRect{
			X: vg.ViewBoxX, Y: vg.ViewBoxY,
			W: vg.Width, H: vg.Height,
		},
	}
	state.vg = vg
	vg.FlatnessTolerance = sanitizeFlatness(opts.FlatnessTolerance)
	// Merge presentation attributes (and matched author rules, when
	// any) from the root <svg> tag so shapes that inherit e.g.
	// fill="currentColor" pick it up.
	hasRules := len(state.cssRules) > 0
	var rootInfo css.ElementInfo
	var ancestors []css.ElementInfo
	if hasRules {
		rootInfo = makeElementInfoNode(root, 1, true, true)
		applyPseudoState(&rootInfo, state)
		ancestors = []css.ElementInfo{rootInfo}
	}
	defStyle := computeStyleNode(root,
		defaultComputedStyle(identityTransform), state, rootInfo, nil, nil)
	allPaths := parseSvgContent(root, defStyle, 0, state, ancestors)

	// Separate filtered paths from main paths.
	if len(vg.Filters) > 0 {
		// Bucket by per-occurrence key: non-contiguous filter uses must
		// composite separately or z-order against unfiltered siblings
		// between them is wrong. Map records first-seen index per key
		// so groups stay in document order across map iteration.
		idx := map[uint32]int{}
		for _, p := range allPaths {
			key := p.FilterGroupKey
			if key == 0 || p.FilterID == "" {
				vg.Paths = append(vg.Paths, p)
				continue
			}
			if _, ok := vg.Filters[p.FilterID]; !ok {
				vg.Paths = append(vg.Paths, p)
				continue
			}
			i, ok := idx[key]
			if !ok {
				i = len(vg.FilteredGroups)
				idx[key] = i
				vg.FilteredGroups = append(vg.FilteredGroups,
					svgFilteredGroup{FilterID: p.FilterID, GroupKey: key})
			}
			vg.FilteredGroups[i].Paths = append(
				vg.FilteredGroups[i].Paths, p)
		}
		for _, t := range state.texts {
			key := t.FilterGroupKey
			if key == 0 || t.FilterID == "" {
				vg.Texts = append(vg.Texts, t)
				continue
			}
			if _, ok := vg.Filters[t.FilterID]; !ok {
				vg.Texts = append(vg.Texts, t)
				continue
			}
			gi, ok := idx[key]
			if !ok {
				gi = len(vg.FilteredGroups)
				idx[key] = gi
				vg.FilteredGroups = append(vg.FilteredGroups,
					svgFilteredGroup{FilterID: t.FilterID, GroupKey: key})
			}
			vg.FilteredGroups[gi].Texts = append(
				vg.FilteredGroups[gi].Texts, t)
		}
		for _, tp := range state.textPaths {
			key := tp.FilterGroupKey
			if key == 0 || tp.FilterID == "" {
				vg.TextPaths = append(vg.TextPaths, tp)
				continue
			}
			if _, ok := vg.Filters[tp.FilterID]; !ok {
				vg.TextPaths = append(vg.TextPaths, tp)
				continue
			}
			gi, ok := idx[key]
			if !ok {
				gi = len(vg.FilteredGroups)
				idx[key] = gi
				vg.FilteredGroups = append(vg.FilteredGroups,
					svgFilteredGroup{FilterID: tp.FilterID, GroupKey: key})
			}
			vg.FilteredGroups[gi].TextPaths = append(
				vg.FilteredGroups[gi].TextPaths, tp)
		}
	} else {
		vg.Paths = allPaths
		vg.Texts = state.texts
		vg.TextPaths = state.textPaths
	}

	vg.Animations = state.animations
	vg.groupParent = state.groupParent
	resolveBegins(vg.Animations, state.animBeginSpecs, state.animIDIndex)
	return vg, nil
}

const maxSvgFileSize = 4 << 20 // 4 MB

// parseSvgFile loads and parses an SVG file.
func parseSvgFile(path string) (*vectorGraphic, error) {
	data, err := loadSvgFile(path)
	if err != nil {
		return nil, err
	}
	return parseSvg(string(data))
}

func loadSvgFile(path string) ([]byte, error) {
	// #nosec G304 — path validated by caller through AllowedSvgRoots
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("read SVG file: %w", err)
	}
	defer f.Close() //nolint:errcheck // read-only; no data in error
	// Read with a cap, not Stat then ReadFile. The file can grow
	// between the two calls, and the extra byte detects that case.
	data, err := io.ReadAll(io.LimitReader(f, maxSvgFileSize+1))
	if err != nil {
		return nil, fmt.Errorf("read SVG file: %w", err)
	}
	if len(data) > maxSvgFileSize {
		return nil, fmt.Errorf("SVG file too large: %d bytes", len(data))
	}
	return data, nil
}

// parseSvgDimensions extracts only width/height without a full
// parse. Operates on the raw string so callers can probe dimensions
// on incomplete or fragment-only SVG content (no closing tag
// required).
func parseSvgDimensions(content string) (float32, float32) {
	// Cap probe input. Caller-supplied string of arbitrary length
	// would force extractRootSVGOpenTag/findAttr to scan unbounded
	// memory; the dimension probe never needs more than the root
	// open tag, well under maxSvgFileSize.
	if len(content) > maxSvgFileSize {
		content = content[:maxSvgFileSize]
	}
	openTag := extractRootSVGOpenTag(content)
	if openTag == "" {
		openTag = content
	}
	vb, ok := findAttr(openTag, "viewBox")
	if !ok {
		vb, ok = findAttr(openTag, "viewbox")
	}
	if ok {
		nums := parseNumberList(vb)
		if len(nums) >= 4 {
			return clampViewBoxDim(nums[2]), clampViewBoxDim(nums[3])
		}
	}
	w := float32(defaultIconSize)
	h := float32(defaultIconSize)
	if ws, ok := findAttr(openTag, "width"); ok {
		w = clampViewBoxDim(parseLength(ws))
	}
	if hs, ok := findAttr(openTag, "height"); ok {
		h = clampViewBoxDim(parseLength(hs))
	}
	return w, h
}

func extractRootSVGOpenTag(content string) string {
	start := strings.Index(content, "<svg")
	if start < 0 {
		return ""
	}
	nameEnd := start + len("<svg")
	if nameEnd < len(content) {
		switch content[nameEnd] {
		case '>', '/', ' ', '\t', '\n', '\r':
		default:
			return ""
		}
	}
	inQuote := byte(0)
	for i := nameEnd; i < len(content); i++ {
		switch c := content[i]; c {
		case '"', '\'':
			switch inQuote {
			case 0:
				inQuote = c
			case c:
				inQuote = 0
			}
		case '>':
			if inQuote == 0 {
				return content[start : i+1]
			}
		}
	}
	return content[start:]
}

// mintSynthID bumps n and returns prefix+N. Callers split counters
// per id namespace so concurrent prefixes never alias on the integer.
func mintSynthID(prefix string, n *int) string {
	*n++
	return prefix + strconv.Itoa(*n)
}

var synthAnimIDs = [16]string{
	"__anim_1", "__anim_2", "__anim_3", "__anim_4",
	"__anim_5", "__anim_6", "__anim_7", "__anim_8",
	"__anim_9", "__anim_10", "__anim_11", "__anim_12",
	"__anim_13", "__anim_14", "__anim_15", "__anim_16",
}

func (s *parseState) synthGroupID() string {
	if s.synthID >= 0 && s.synthID < len(synthAnimIDs) {
		s.synthID++
		return synthAnimIDs[s.synthID-1]
	}
	return mintSynthID("__anim_", &s.synthID)
}

func (s *parseState) synthNestedClipID() string {
	return mintSynthID(synthNestedClipPrefix, &s.synthClipID)
}

// recordGroupParent registers child→parent in the GroupParent edge
// map, lazy-initing the map on first write. Top-level groups (empty
// parent) have no ancestor to walk to and need no map entry.
func (s *parseState) recordGroupParent(child, parent string) {
	if child == "" || parent == "" {
		return
	}
	if s.groupParent == nil {
		s.groupParent = make(map[string]string, 8)
	}
	s.groupParent[child] = parent
}
