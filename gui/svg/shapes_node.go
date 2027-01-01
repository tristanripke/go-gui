package svg

import (
	"strings"

	"github.com/go-gui-org/go-gui/gui"
)

// parseShapeNode builds a vectorPath for shape node c using the
// already-computed cascade style gs, avoiding redundant OpenTag
// scans and double style parsing.
func parseShapeNode(c *xmlNode, gs computedStyle) (vectorPath, bool) {
	switch c.Name {
	case "path":
		d, ok := c.attr("d")
		if !ok {
			return vectorPath{}, false
		}
		segs := parsePathD(d)
		if len(segs) == 0 {
			return vectorPath{}, false
		}
		vp := newCascadePath(segs, gs)
		vp.bbox = bboxFromSegments(segs)
		applyComputedStyle(&vp, gs)
		return vp, true

	case "rect":
		x := geomFloatNode(gs.geomXSet, gs.geomX, c, "x", 0)
		y := geomFloatNode(gs.geomYSet, gs.geomY, c, "y", 0)
		rw, wok := geomRequiredNode(gs.geomWSet, gs.geomW, c, "width")
		rh, hok := geomRequiredNode(gs.geomHSet, gs.geomH, c, "height")
		if !wok || !hok || rw < 0 || rh < 0 {
			return vectorPath{}, false
		}
		rx := max(geomFloatNode(gs.geomRXSet, gs.geomRX, c, "rx", 0), 0)
		ry := max(geomFloatNode(gs.geomRYSet, gs.geomRY, c, "ry", 0), 0)
		vp := newCascadePath(segmentsForRect(x, y, rw, rh, rx, ry), gs)
		vp.Primitive = gui.SvgPrimitive{
			Kind: gui.SvgPrimRect, X: x, Y: y, W: rw, H: rh, RX: rx, RY: ry,
		}
		vp.bbox = bboxFromRect(x, y, rw, rh)
		applyComputedStyle(&vp, gs)
		return vp, true

	case "circle":
		cx := geomFloatNode(gs.geomCXSet, gs.geomCX, c, "cx", 0)
		cy := geomFloatNode(gs.geomCYSet, gs.geomCY, c, "cy", 0)
		r, rok := geomRequiredNode(gs.geomRSet, gs.geomR, c, "r")
		if !rok || r < 0 {
			return vectorPath{}, false
		}
		vp := newCascadePath(segmentsForEllipse(cx, cy, r, r), gs)
		vp.Primitive = gui.SvgPrimitive{
			Kind: gui.SvgPrimCircle, CX: cx, CY: cy, R: r,
		}
		vp.bbox = bboxFromEllipse(cx, cy, r, r)
		applyComputedStyle(&vp, gs)
		return vp, true

	case "ellipse":
		cx := geomFloatNode(gs.geomCXSet, gs.geomCX, c, "cx", 0)
		cy := geomFloatNode(gs.geomCYSet, gs.geomCY, c, "cy", 0)
		rx, rxok := attrRadiusNode(c, "rx")
		if gs.geomRXSet {
			if gs.geomRX < 0 {
				rxok = false
			} else {
				rx, rxok = gs.geomRX, true
			}
		}
		ry, ryok := attrRadiusNode(c, "ry")
		if gs.geomRYSet {
			if gs.geomRY < 0 {
				ryok = false
			} else {
				ry, ryok = gs.geomRY, true
			}
		}
		if !rxok && !ryok {
			return vectorPath{}, false
		}
		if !rxok {
			rx = ry
		}
		if !ryok {
			ry = rx
		}
		vp := newCascadePath(segmentsForEllipse(cx, cy, rx, ry), gs)
		vp.Primitive = gui.SvgPrimitive{
			Kind: gui.SvgPrimEllipse, CX: cx, CY: cy, RX: rx, RY: ry,
		}
		vp.bbox = bboxFromEllipse(cx, cy, rx, ry)
		applyComputedStyle(&vp, gs)
		return vp, true

	case "polygon", "polyline":
		pointsStr, ok := c.attr("points")
		if !ok {
			return vectorPath{}, false
		}
		numbers := parseNumberList(pointsStr)
		if len(numbers) < 4 || len(numbers)%2 != 0 {
			return vectorPath{}, false
		}
		closed := c.Name == "polygon"
		nPts := len(numbers) / 2
		segs := make([]pathSegment, 0, nPts+1)
		segs = append(segs, pathSegment{cmdMoveTo, numbers[0:2:2]})
		for i := 2; i < len(numbers)-1; i += 2 {
			segs = append(segs, pathSegment{cmdLineTo, numbers[i : i+2 : i+2]})
		}
		if closed {
			segs = append(segs, pathSegment{cmdClose, nil})
		}
		vp := newCascadePath(segs, gs)
		vp.bbox = bboxFromSegments(segs)
		applyComputedStyle(&vp, gs)
		return vp, true

	case "line":
		x1 := geomFloatNode(gs.geomX1Set, gs.geomX1, c, "x1", 0)
		y1 := geomFloatNode(gs.geomY1Set, gs.geomY1, c, "y1", 0)
		x2 := geomFloatNode(gs.geomX2Set, gs.geomX2, c, "x2", 0)
		y2 := geomFloatNode(gs.geomY2Set, gs.geomY2, c, "y2", 0)
		if x1 == x2 && y1 == y2 {
			return vectorPath{}, false
		}
		vp := newCascadePath(segmentsForLine(x1, y1, x2, y2), gs)
		vp.FillColor = colorTransparent
		vp.Primitive = gui.SvgPrimitive{
			Kind: gui.SvgPrimLine, X: x1, Y: y1, X2: x2, Y2: y2,
		}
		vp.bbox = bboxFromLine(x1, y1, x2, y2)
		applyComputedStyle(&vp, gs)
		return vp, true
	}
	return vectorPath{}, false
}

func newCascadePath(segs []pathSegment, gs computedStyle) vectorPath {
	return vectorPath{
		Segments:      segs,
		FillColor:     colorInherit,
		StrokeColor:   colorInherit,
		StrokeWidth:   -1,
		strokeCap:     strokeCapInherit,
		strokeJoin:    strokeJoinInherit,
		Opacity:       1,
		FillOpacity:   1,
		StrokeOpacity: 1,
		fillRule:      gs.fillRule,
	}
}

func geomFloatNode(set bool, v float32, c *xmlNode, name string, fallback float32) float32 {
	if set {
		return v
	}
	s, ok := c.attr(name)
	if !ok {
		return fallback
	}
	return parseF32(s)
}

func geomRequiredNode(set bool, v float32, c *xmlNode, name string) (float32, bool) {
	if set {
		return v, true
	}
	s, ok := c.attr(name)
	if !ok {
		return 0, false
	}
	return parseF32(s), true
}

func attrRadiusNode(c *xmlNode, name string) (float32, bool) {
	v, found := c.attr(name)
	if !found {
		return 0, false
	}
	r, ok := parseFloatStrict(strings.TrimSuffix(strings.TrimSpace(v), "px"))
	if !ok || r < 0 {
		return 0, false
	}
	return r, true
}
