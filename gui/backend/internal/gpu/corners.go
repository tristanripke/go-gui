package gpu

import "math"

// HasCornerRadii reports whether any per-corner radius is positive.
func HasCornerRadii(cr [4]float32) bool {
	return cr[0] > 0 || cr[1] > 0 || cr[2] > 0 || cr[3] > 0
}

// ScaleCornerRadii scales per-corner radii by scale, clamping negative
// and non-finite entries to 0.
func ScaleCornerRadii(cr [4]float32, scale float32) [4]float32 {
	if isBadFloat(scale) || scale <= 0 {
		return [4]float32{}
	}
	var out [4]float32
	for i, r := range cr {
		if isBadFloat(r) || r <= 0 {
			continue
		}
		v := r * scale
		if !isBadFloat(v) && v > 0 {
			out[i] = v
		}
	}
	return out
}

// ClampCornerRadii clamps per-corner radii (TL, TR, BR, BL) to box
// dimensions w×h using the CSS Backgrounds Level 3 proportional scale
// rule so adjacent rounded corners never overlap.
func ClampCornerRadii(w, h float32, cr [4]float32) [4]float32 {
	if isBadFloat(w) || isBadFloat(h) || w <= 0 || h <= 0 {
		return [4]float32{}
	}
	var out [4]float32
	for i, r := range cr {
		if !isBadFloat(r) && r > 0 {
			out[i] = r
		}
	}
	f := float32(1.0)
	if sum := out[0] + out[1]; sum > 0 {
		f = min(f, w/sum)
	}
	if sum := out[3] + out[2]; sum > 0 {
		f = min(f, w/sum)
	}
	if sum := out[0] + out[3]; sum > 0 {
		f = min(f, h/sum)
	}
	if sum := out[1] + out[2]; sum > 0 {
		f = min(f, h/sum)
	}
	if f < 1.0 {
		for i := range out {
			out[i] *= f
		}
	}
	return out
}

// InsetCornerRadii shrinks each corner radius by inset, clamping at 0.
func InsetCornerRadii(cr [4]float32, inset float32) [4]float32 {
	if isBadFloat(inset) || inset <= 0 {
		return cr
	}
	var out [4]float32
	for i, r := range cr {
		if !isBadFloat(r) && r > inset {
			out[i] = r - inset
		}
	}
	return out
}

// InflateCornerRadii expands non-zero corner radii by spread for box
// shadows while keeping square corners square.
func InflateCornerRadii(cr [4]float32, spread float32) [4]float32 {
	if isBadFloat(spread) || spread == 0 {
		return cr
	}
	var out [4]float32
	for i, r := range cr {
		if isBadFloat(r) || r <= 0 {
			continue
		}
		v := r + spread
		if !math.IsNaN(float64(v)) && !math.IsInf(float64(v), 0) && v > 0 {
			out[i] = v
		}
	}
	return out
}

// SDCornerRadiiBox evaluates the exact Euclidean signed distance from point
// (px, py) relative to the center of a box with half-extents (hw, hh) and
// CSS-L3-clamped per-corner radii cr = (TL, TR, BR, BL) in y-down screen
// coordinates. Negative values are inside the rounded box, positive outside.
//
// This mirrors the GPU fragment shader sd_rounded_box_corners across OpenGL,
// Metal, and Android GLES so corner radii larger than min(hw, hh) (such as
// TL=TR=32, BL=BR=0 on a 100x40 rect) match CPU/Web/PDF CSS L3 clamping.
func SDCornerRadiiBox(px, py, hw, hh float32, cr [4]float32) float32 {
	r := ClampCornerRadii(hw*2, hh*2, cr)
	bx := float32(math.Abs(float64(px))) - hw
	by := float32(math.Abs(float64(py))) - hh
	ox, oy := max(bx, 0), max(by, 0)
	d := float32(math.Hypot(float64(ox), float64(oy))) + min(max(bx, by), 0)

	cTLx, cTLy := -hw+r[0], -hh+r[0]
	if px < cTLx && py < cTLy {
		d = max(d, float32(math.Hypot(float64(px-cTLx), float64(py-cTLy)))-r[0])
	}
	cTRx, cTRy := hw-r[1], -hh+r[1]
	if px > cTRx && py < cTRy {
		d = max(d, float32(math.Hypot(float64(px-cTRx), float64(py-cTRy)))-r[1])
	}
	cBRx, cBRy := hw-r[2], hh-r[2]
	if px > cBRx && py > cBRy {
		d = max(d, float32(math.Hypot(float64(px-cBRx), float64(py-cBRy)))-r[2])
	}
	cBLx, cBLy := -hw+r[3], hh-r[3]
	if px < cBLx && py > cBLy {
		d = max(d, float32(math.Hypot(float64(px-cBLx), float64(py-cBLy)))-r[3])
	}
	return d
}
