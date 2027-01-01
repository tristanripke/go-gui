package gui

import "unicode/utf8"

// defsPathScanner streams SVG path tokens directly from d without
// allocating a []string slice, matching tokenizeSvgPath's exact
// boundaries and maxSvgPathTokens cap.
type defsPathScanner struct {
	d       string
	pos     int
	count   int
	peeked  string
	hasPeek bool
}

func isSvgSepByte(c byte) bool {
	return c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == ',' ||
		c == '\f' || c == '\v'
}

func scanSvgNumberEnd(d string, start int) int {
	i := start
	hasDot := false
	for i < len(d) {
		ch := d[i]
		if ch == ' ' || ch == '\t' || ch == '\n' || ch == '\r' || ch == ',' ||
			isSvgCommandByte(ch) {
			break
		}
		if ch == '.' {
			if hasDot {
				break
			}
			hasDot = true
			i++
			continue
		}
		if (ch == '-' || ch == '+') && i > start &&
			d[i-1] != 'e' && d[i-1] != 'E' {
			break
		}
		if (ch >= '0' && ch <= '9') ||
			ch == '-' || ch == '+' || ch == 'e' || ch == 'E' {
			i++
			continue
		}
		break
	}
	return i
}

func (sc *defsPathScanner) next() (string, bool) {
	if sc.hasPeek {
		tok := sc.peeked
		sc.peeked = ""
		sc.hasPeek = false
		return tok, true
	}
	d := sc.d
	i := sc.pos
	for i < len(d) {
		if sc.count >= maxSvgPathTokens {
			sc.pos = len(d)
			return "", false
		}
		c := d[i]
		if c >= utf8.RuneSelf {
			_, size := utf8.DecodeRuneInString(d[i:])
			i += size
			continue
		}
		if isSvgSepByte(c) {
			i++
			continue
		}
		if isSvgCommandByte(c) {
			sc.pos = i + 1
			sc.count++
			return d[i : i+1], true
		}
		end := scanSvgNumberEnd(d, i)
		if end > i {
			sc.pos = end
			sc.count++
			return d[i:end], true
		}
		i++
	}
	sc.pos = i
	return "", false
}

func (sc *defsPathScanner) peek() (string, bool) {
	if !sc.hasPeek {
		tok, ok := sc.next()
		if !ok {
			return "", false
		}
		sc.peeked = tok
		sc.hasPeek = true
	}
	return sc.peeked, true
}

func (sc *defsPathScanner) hasNum() bool {
	tok, ok := sc.peek()
	return ok && !isSvgCommand(tok)
}

func (sc *defsPathScanner) nextNum() (float32, bool) {
	tok, ok := sc.peek()
	if !ok || isSvgCommand(tok) {
		return 0, false
	}
	sc.hasPeek = false
	sc.peeked = ""
	return parseFloat(tok), true
}

func isSvgCommandByte(ch byte) bool {
	switch ch {
	case 'M', 'm', 'L', 'l', 'H', 'h', 'V', 'v',
		'C', 'c', 'Q', 'q', 'A', 'a', 'Z', 'z',
		'S', 's', 'T', 't':
		return true
	}
	return false
}

// flattenArcCmdScan flattens one run of SVG arc commands from sc,
// appending to out and moving the current point.
func flattenArcCmdScan(out *[]float32, sc *defsPathScanner,
	cx, cy *float32, rel bool, scale float32) {
	ok := true
	more := func() bool {
		ok = ok && sc.hasNum()
		return ok
	}
	num := func() float32 {
		if !more() {
			return 0
		}
		v, _ := sc.nextNum()
		return v
	}
	arcFlag := func() bool {
		if !more() {
			return false
		}
		tok, _ := sc.peek()
		if tok == "" || (tok[0] != '0' && tok[0] != '1') {
			return num() != 0
		}
		if len(tok) > 1 {
			sc.peeked = tok[1:]
		} else {
			sc.hasPeek = false
			sc.peeked = ""
		}
		return tok[0] == '1'
	}
	arcFlags := func() (bool, bool) {
		if more() {
			tok, _ := sc.peek()
			if tok != "" && ((tok[0] != '0' && tok[0] != '1') ||
				(len(tok) > 1 && tok[1] == '.')) {
				a, b := num(), num()
				return a != 0, b != 0
			}
		}
		largeArc := arcFlag()
		return largeArc, arcFlag()
	}
	for len(*out) < maxDefsPathFloats && more() {
		rx, ry, rot := num(), num(), num()
		largeArc, sweep := arcFlags()
		x, y := num(), num()
		if !ok {
			break // truncated arc: draw nothing for it
		}
		if rel {
			x += *cx
			y += *cy
		}
		flattenArc(out, *cx, *cy, rx, ry, rot,
			largeArc, sweep, x, y, scale)
		*cx, *cy = x, y
	}
}

func parseFastDecimal(s string) (float32, bool) {
	i := 0
	neg := false
	switch s[0] {
	case '-':
		neg = true
		i = 1
	case '+':
		i = 1
	}
	if i >= len(s) {
		return 0, false
	}
	var mant uint64
	digits := 0
	frac := 0
	seenDot := false
	for ; i < len(s); i++ {
		c := s[i]
		if c >= '0' && c <= '9' {
			mant = mant*10 + uint64(c-'0')
			digits++
			if seenDot {
				frac++
			}
		} else if c == '.' && !seenDot {
			seenDot = true
		} else {
			return 0, false
		}
	}
	if digits == 0 || digits > 7 {
		return 0, false
	}
	val := float64(mant)
	if frac > 0 {
		var div float64 = 1
		for range frac {
			div *= 10
		}
		val /= div
	}
	if neg {
		val = -val
	}
	return float32(val), true
}
