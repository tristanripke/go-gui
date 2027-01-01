package markdown

// walker_postprocess.go — post-parse transforms: footnote
// references, abbreviations, typography, run merging.

import (
	"cmp"
	"slices"
	"strings"
)

// applyRunMatches splits non-special runs with match, leaving
// code, linked, tooltip and math runs alone: a pattern inside
// code is literal text, not a reference. It returns the input
// slice when nothing matched, so blocks with no hits pay no copy.
func applyRunMatches(runs []Run, match runMatchFunc) []Run {
	var result []Run
	for idx, run := range runs {
		if run.Format == FormatCode ||
			run.Link != "" || run.Tooltip != "" ||
			run.MathID != "" || len(run.Text) == 0 {
			if result != nil {
				result = append(result, run)
			}
			continue
		}
		t := run.Text
		start, end, repl, found := match(t, 0, run)
		if !found {
			if result != nil {
				result = append(result, run)
			}
			continue
		}
		if result == nil {
			result = make([]Run, 0, len(runs)+2)
			result = append(result, runs[:idx]...)
		}
		lastPos := 0
		for {
			if start > lastPos {
				r := run
				r.Text = t[lastPos:start]
				result = append(result, r)
			}
			result = append(result, repl)
			lastPos = end
			if lastPos >= len(t) {
				break
			}
			start, end, repl, found = match(t, lastPos, run)
			if !found {
				break
			}
		}
		if lastPos < len(t) {
			r := run
			r.Text = t[lastPos:]
			result = append(result, r)
		}
	}
	if result == nil {
		return runs
	}
	return result
}

// applyFootnoteRefs replaces [^id] patterns in run text
// with superscript tooltip runs. Code runs are left alone:
// a footnote pattern inside code is literal text, not a ref.
func applyFootnoteRefs(
	runs []Run, defs map[string]string,
) []Run {
	if len(defs) == 0 {
		return runs
	}
	return applyRunMatches(runs, footnoteMatchFunc(defs))
}

// runMatchFunc finds the next match at or after pos in text.
// Returns start/end indices, the replacement run, and whether
// a match was found.
type runMatchFunc func(
	text string, pos int, base Run,
) (start, end int, replacement Run, found bool)

func footnoteMatchFunc(
	defs map[string]string,
) runMatchFunc {
	return func(
		text string, pos int, base Run,
	) (int, int, Run, bool) {
		for pos < len(text) {
			idx := strings.Index(text[pos:], "[^")
			if idx < 0 {
				return 0, 0, Run{}, false
			}
			start := pos + idx
			end := strings.Index(text[start+2:], "]")
			if end < 0 {
				pos = start + 2
				continue
			}
			end = start + 2 + end
			id := text[start+2 : end]
			content, ok := defs[id]
			if !ok {
				pos = end + 1
				continue
			}
			return start, end + 1, Run{
				Text:          id,
				Format:        base.Format,
				Strikethrough: base.Strikethrough,
				Highlight:     base.Highlight,
				Underline:     base.Underline,
				Superscript:   true,
				Subscript:     base.Subscript,
				Tooltip:       content,
			}, true
		}
		return 0, 0, Run{}, false
	}
}

func (m *abbrMatcher) bucketFor(first byte) []abbrEntry {
	if m.firstMask[first>>6]&(uint64(1)<<(first&63)) == 0 {
		return nil
	}
	// Entries are sorted by (abbr[0] asc, len(abbr) desc).
	lo, hi := 0, len(m.entries)
	for lo < hi {
		mid := lo + (hi-lo)/2
		if m.entries[mid].abbr[0] < first {
			lo = mid + 1
		} else {
			hi = mid
		}
	}
	start := lo
	for lo < len(m.entries) && m.entries[lo].abbr[0] == first {
		lo++
	}
	return m.entries[start:lo]
}

func abbrMatchFunc(matcher *abbrMatcher) runMatchFunc {
	return func(
		text string, pos int, base Run,
	) (int, int, Run, bool) {
		for pos < len(text) {
			bucket := matcher.bucketFor(text[pos])
			if len(bucket) == 0 {
				pos++
				continue
			}
			if !isWordBoundary(text, pos-1) {
				pos++
				continue
			}
			for i := range bucket {
				abbr := bucket[i].abbr
				end := pos + len(abbr)
				if end > len(text) ||
					text[pos:end] != abbr ||
					!isWordBoundary(text, end) {
					continue
				}
				return pos, end, Run{
					Text:          abbr,
					Format:        base.Format,
					Strikethrough: base.Strikethrough,
					Highlight:     base.Highlight,
					Underline:     base.Underline,
					Superscript:   base.Superscript,
					Subscript:     base.Subscript,
					Tooltip:       bucket[i].def,
				}, true
			}
			pos++
		}
		return 0, 0, Run{}, false
	}
}

// replaceAbbreviations scans runs for abbreviation occurrences
// and splits/marks them with tooltips. Code runs are left
// alone: identifiers in code are not prose abbreviations.
func replaceAbbreviations(
	runs []Run, matcher *abbrMatcher,
) []Run {
	if matcher == nil {
		return runs
	}
	return applyRunMatches(runs, abbrMatchFunc(matcher))
}

func buildAbbrMatcher(defs map[string]string) *abbrMatcher {
	if len(defs) == 0 {
		return nil
	}
	entries := make([]abbrEntry, 0, len(defs))
	var firstMask [4]uint64
	for k, v := range defs {
		if len(k) == 0 {
			continue
		}
		b := k[0]
		firstMask[b>>6] |= uint64(1) << (b & 63)
		entries = append(entries, abbrEntry{abbr: k, def: v})
	}
	if len(entries) == 0 {
		return nil
	}
	slices.SortFunc(entries, func(a, b abbrEntry) int {
		if c := cmp.Compare(a.abbr[0], b.abbr[0]); c != 0 {
			return c
		}
		if c := cmp.Compare(len(b.abbr), len(a.abbr)); c != 0 {
			return c
		}
		return cmp.Compare(a.abbr, b.abbr)
	})
	return &abbrMatcher{
		firstMask: firstMask,
		entries:   entries,
	}
}

func isWordBoundary(text string, pos int) bool {
	// ASCII-only by design, matching headingSlug: bytes
	// outside [a-zA-Z0-9_] count as boundaries.
	if pos < 0 || pos >= len(text) {
		return true
	}
	c := text[pos]
	return (c < 'a' || c > 'z') &&
		(c < 'A' || c > 'Z') &&
		(c < '0' || c > '9') && c != '_'
}

// --- Helpers ---

// mergeAdjacentRuns combines consecutive runs with identical
// formatting into single runs. Needed because goldmark may
// split text across multiple Text nodes (e.g. [^1] becomes
// "[" and "^1]" separately).
func mergeAdjacentRuns(runs []Run) []Run {
	if len(runs) <= 1 {
		return runs
	}
	firstMerge := -1
	for i := 1; i < len(runs); i++ {
		if canMergeRuns(runs[i-1], runs[i]) {
			firstMerge = i
			break
		}
	}
	if firstMerge < 0 {
		return runs
	}
	result := make([]Run, 0, len(runs)-1)
	result = append(result, runs[:firstMerge-1]...)
	cur := runs[firstMerge-1]
	var sb strings.Builder
	merging := false
	for _, r := range runs[firstMerge:] {
		if canMergeRuns(cur, r) {
			if !merging {
				sb.Grow(len(cur.Text) + len(r.Text))
				sb.WriteString(cur.Text)
				merging = true
			}
			sb.WriteString(r.Text)
		} else {
			if merging {
				cur.Text = sb.String()
				sb.Reset()
				merging = false
			}
			result = append(result, cur)
			cur = r
		}
	}
	if merging {
		cur.Text = sb.String()
	}
	result = append(result, cur)
	return result
}

func canMergeRuns(a, b Run) bool {
	return a.Format == b.Format &&
		a.Strikethrough == b.Strikethrough &&
		a.Highlight == b.Highlight &&
		a.Superscript == b.Superscript &&
		a.Subscript == b.Subscript &&
		a.Link == b.Link &&
		a.Tooltip == b.Tooltip &&
		a.MathID == "" && b.MathID == "" &&
		a.CodeToken == b.CodeToken &&
		a.Underline == b.Underline
}

// applyTypography replaces --- with em dash, -- with en dash,
// and ... with ellipsis in non-code runs.
// Must replace --- before --.
func applyTypography(runs []Run) {
	for i := range runs {
		if runs[i].Format == FormatCode || runs[i].MathID != "" {
			continue
		}
		t := runs[i].Text
		if !strings.Contains(t, "--") && !strings.Contains(t, "...") {
			continue
		}
		t = strings.ReplaceAll(t, "---", "\u2014")
		t = strings.ReplaceAll(t, "--", "\u2013")
		t = strings.ReplaceAll(t, "...", "\u2026")
		runs[i].Text = t
	}
}

func trimTrailingBreaks(runs []Run) []Run {
	for len(runs) > 0 &&
		runs[len(runs)-1].Text == "\n" &&
		runs[len(runs)-1].Link == "" {
		runs = runs[:len(runs)-1]
	}
	return runs
}

// RunsToText concatenates run text into a single string.
// exportaudit:keep — documented API (showcase docs/widget_markdown.md)
func RunsToText(runs []Run) string {
	var sb strings.Builder
	for _, r := range runs {
		sb.WriteString(r.Text)
	}
	return sb.String()
}

// parseImageSrc parses dimension suffixes from image URLs.
// Handles both "path.png =WxH" (original) and
// "path.png#dim=WxH" (preprocessed for goldmark).
func parseImageSrc(raw string) (string, float32, float32) {
	raw = strings.TrimSpace(raw)
	// Check preprocessed fragment form first.
	if idx := strings.LastIndex(raw, "#dim="); idx >= 0 {
		src := raw[:idx]
		dims := raw[idx+5:]
		if w, h, ok := parseDims(dims); ok {
			return src, w, h
		}
	}
	// Original space-separated form.
	if idx := strings.LastIndex(raw, " ="); idx >= 0 {
		dims := raw[idx+2:]
		if w, h, ok := parseDims(dims); ok {
			return strings.TrimSpace(raw[:idx]), w, h
		}
	}
	return raw, 0, 0
}

func parseDims(s string) (float32, float32, bool) {
	before, after, found := strings.Cut(s, "x")
	if !found {
		return 0, 0, false
	}
	w := parseFloat32(before)
	h := parseFloat32(after)
	return w, h, w > 0 || h > 0
}

func parseFloat32(s string) float32 {
	// Pixels on screen: anything larger clamps rather than
	// overflowing to +Inf on adversarial digit runs.
	const maxImageDim = 100000
	var v float32
	for _, c := range s {
		if c >= '0' && c <= '9' {
			v = v*10 + float32(c-'0')
			if v > maxImageDim {
				return maxImageDim
			}
		} else {
			return 0
		}
	}
	return v
}

// FNV-1a 64-bit constants. They repeat gui.Fnv64Offset and
// gui.Fnv64Prime, which this package cannot import without a
// cycle (gui imports markdown). Keep the values in step.
const (
	mathHashOffset = uint64(14695981039346656037)
	mathHashPrime  = uint64(1099511628211)
)

// MathHash computes a FNV-1a hash of a string.
func MathHash(s string) uint64 {
	h := mathHashOffset // FNV offset basis
	for i := range len(s) {
		h ^= uint64(s[i])
		h *= mathHashPrime // FNV prime
	}
	return h
}
