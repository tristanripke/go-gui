package gui

// renderImage renders an image shape by emitting a RenderImage
// command with the shape's resource path and clip radius.
func renderImage(shape *Shape, clip drawClip, w *Window) {
	if !rectsOverlap(shapeBounds(shape), clip) {
		return
	}

	// Hide Color from renderContainer so it doesn't draw a
	// redundant bg rect; the backend handles the fill itself.
	// Opacity already rides on shape.Color via renderShape's
	// mutation; only the disabled dim is left to apply here.
	// The dim goes to a local: restoring it onto shape.Color would
	// halve again on the next frame, because renderShape only
	// restores the shape when Opacity < 1.
	origColor := shape.Color
	bgColor := origColor
	if shape.Disabled {
		bgColor = dimAlpha(bgColor)
	}
	shape.Color = ColorTransparent
	// Deferred for the reason renderShape defers its own restore: a
	// panic below must not leave the shape transparent for the next
	// frame. Shapes persist in the layout tree. The emit below reads
	// bgColor, not shape.Color, so restoring at return is equivalent.
	defer func() { shape.Color = origColor }()
	renderContainer(shape, ColorTransparent, clip, w)

	var surface *PixelSurface
	if shape.fx != nil && shape.fx.imageSurface != nil {
		surface = shape.fx.imageSurface
		w.pixelSurfaces.drew = true
	}
	clipRad, clipCorners := imageClipRadii(shape, w.clipRadius, w.clipCornerRadii)
	emitRenderer(RenderCmd{
		Kind:        RenderImage,
		X:           shape.X,
		Y:           shape.Y,
		W:           shape.Width,
		H:           shape.Height,
		Color:       bgColor,
		Resource:    shape.Resource,
		Surface:     surface,
		ClipRadius:  clipRad,
		CornerRadii: clipCorners,
		Opacity:     imageAlpha(shape.Opacity, shape.Disabled),
		// known() maps a value no backend knows to linear, as
		// DrawContext does, so a backend only tests for nearest.
		ImageFilter: shape.imageFilter.known(),
	}, w)
}

// imageClipRadii returns the uniform clip radius or per-corner clip radii
// for an image, combining its own radius with an ancestor clipping container's
// uniform or per-corner radius.
func imageClipRadii(
	shape *Shape, parentRadius float32, parentCorners [4]float32,
) (float32, [4]float32) {
	ownCorners := shapeCornerRadii(shape)
	if ownCorners == ([4]float32{}) && parentCorners == ([4]float32{}) {
		return imageClipRadius(shape, parentRadius), [4]float32{}
	}
	if ownCorners == ([4]float32{}) && f32IsFinite(shape.Radius) && shape.Radius > 0 {
		ownCorners = [4]float32{shape.Radius, shape.Radius, shape.Radius, shape.Radius}
	}
	if parentCorners == ([4]float32{}) && f32IsFinite(parentRadius) && parentRadius > 0 {
		parentCorners = [4]float32{parentRadius, parentRadius, parentRadius, parentRadius}
	}
	var out [4]float32
	for i := range 4 {
		var r float32
		if f32IsFinite(ownCorners[i]) && ownCorners[i] > 0 {
			r = ownCorners[i]
		}
		if f32IsFinite(parentCorners[i]) && parentCorners[i] > r {
			r = parentCorners[i]
		}
		out[i] = r
	}
	// Apply CSS L3 proportional clamping to the image's own dimensions.
	w, h := shape.Width, shape.Height
	if f32IsFinite(w) && f32IsFinite(h) && w > 0 && h > 0 {
		f := float32(1.0)
		if sum := out[0] + out[1]; sum > 0 {
			f = f32Min(f, w/sum)
		}
		if sum := out[3] + out[2]; sum > 0 {
			f = f32Min(f, w/sum)
		}
		if sum := out[0] + out[3]; sum > 0 {
			f = f32Min(f, h/sum)
		}
		if sum := out[1] + out[2]; sum > 0 {
			f = f32Min(f, h/sum)
		}
		if f < 1.0 {
			for i := range out {
				out[i] *= f
			}
		}
	} else {
		out = [4]float32{}
	}
	if !hasDistinctCorners(out) {
		return out[0], [4]float32{}
	}
	return 0, out
}

// imageClipRadius returns the corner radius of an image: the larger of
// its own radius and the radius of the rounded clip container around
// it, limited to half the shorter side. So NoRadius inside a rounded
// clip stays rounded, because the parent clip wins.
//
// A non-finite radius counts as 0. validImageCmd drops the whole
// command for one, which loses the image and not only the corners.
func imageClipRadius(shape *Shape, parent float32) float32 {
	var r float32
	if f32IsFinite(shape.Radius) {
		r = max(r, shape.Radius)
	}
	if f32IsFinite(parent) {
		r = max(r, parent)
	}
	return max(0, min(r, shape.Width/2, shape.Height/2))
}

// imageAlpha folds widget opacity and the disabled dim into one
// 0..1 multiplier for image texels. Built on dimColor so images
// dim identically to text, gradients and fills; a NaN opacity
// applies nothing, matching renderShape.
func imageAlpha(opacity float32, disabled bool) float32 {
	return float32(dimColor(White, opacity, disabled).A) / 255
}
