package shader

// shaders_glsl.go — GLSL 3.30 shader string constants
// ported from V's shaders_glsl.v.

// glslCornerSDF is the shared CSS Backgrounds Level 3 per-corner SDF
// helper spliced into each GLSL fragment shader that supports CornerRadii.
const glslCornerSDF = `
    vec4 clamp_css_radii(vec4 cr, vec2 size) {
        vec4 r = max(cr, vec4(0.0));
        float f = 1.0;
        float s01 = r.x + r.y;
        if (s01 > 0.0) f = min(f, size.x / s01);
        float s32 = r.w + r.z;
        if (s32 > 0.0) f = min(f, size.x / s32);
        float s03 = r.x + r.w;
        if (s03 > 0.0) f = min(f, size.y / s03);
        float s12 = r.y + r.z;
        if (s12 > 0.0) f = min(f, size.y / s12);
        return r * f;
    }

    float sd_rounded_box_corners(vec2 pos, vec2 hs, vec4 cr) {
        vec4 r = clamp_css_radii(cr, hs * 2.0);
        vec2 b = abs(pos) - hs;
        float d = length(max(b, vec2(0.0))) + min(max(b.x, b.y), 0.0);
        vec2 cTL = vec2(-hs.x + r.x, -hs.y + r.x);
        if (pos.x < cTL.x && pos.y < cTL.y) {
            d = max(d, length(pos - cTL) - r.x);
        }
        vec2 cTR = vec2(hs.x - r.y, -hs.y + r.y);
        if (pos.x > cTR.x && pos.y < cTR.y) {
            d = max(d, length(pos - cTR) - r.y);
        }
        vec2 cBR = vec2(hs.x - r.z, hs.y - r.z);
        if (pos.x > cBR.x && pos.y > cBR.y) {
            d = max(d, length(pos - cBR) - r.z);
        }
        vec2 cBL = vec2(-hs.x + r.w, hs.y - r.w);
        if (pos.x < cBL.x && pos.y > cBL.y) {
            d = max(d, length(pos - cBL) - r.w);
        }
        return d;
    }
`

// GLSL shader sources.
const (
	VsGLSL = `
    #version 330
    layout(location=0) in vec3 position;
    layout(location=1) in vec2 texcoord0;
    layout(location=2) in vec4 color0;

    uniform mat4 mvp;

    out vec2 uv;
    out vec4 color;
    out float params; // z stores packed radius and thickness

    void main() {
        gl_Position = mvp * vec4(position.xy, 0.0, 1.0);
        uv = texcoord0;
        color = color0;
        // Pass unpacked z-coordinate as "params" to fragment shader.
        // Rasterizer will interpolate this, but since it is constant per quad,
        // it acts as a flat uniform per-primitive.
        params = position.z;
    }
`

	FsGLSL = `
    #version 330
    uniform sampler2D tex;
    uniform vec4 corner_radii;
    in vec2 uv;
    in vec4 color;
    in float params;

    out vec4 frag_color;
` + glslCornerSDF + `
    void main() {
        // Unpack 12-bit fixed-point radius/thickness (quarter-pixel precision).
        float radius = floor(params / 4096.0) / 4.0;
        float thickness = mod(params, 4096.0) / 4.0;

        vec2 uv_to_px = 1.0 / (vec2(fwidth(uv.x), fwidth(uv.y)) + 1e-6);
        vec2 half_size = uv_to_px;
        vec2 pos = uv * half_size;

        float d;
        if (corner_radii.x + corner_radii.y + corner_radii.z + corner_radii.w > 0.0) {
            d = sd_rounded_box_corners(pos, half_size, corner_radii);
        } else {
            vec2 q = abs(pos) - half_size + vec2(radius);
            d = length(max(q, 0.0)) + min(max(q.x, q.y), 0.0) - radius;
        }

        if (thickness > 0.0) {
            d = abs(d + thickness * 0.5) - thickness * 0.5;
        }

        // Normalize by gradient length for uniform anti-aliasing
        float grad_len = length(vec2(dFdx(d), dFdy(d)));
        d = d / max(grad_len, 0.001);
        float alpha = 1.0 - smoothstep(-0.59, 0.59, d);
        frag_color = vec4(color.rgb, color.a * alpha);
        
        // sgl workaround: dummy texture sample
        if (frag_color.a < 0.0) {
            frag_color += texture(tex, uv);
        }
    }
`

	VsShadowGLSL = `
    #version 330
    layout(location=0) in vec3 position;
    layout(location=1) in vec2 texcoord0;
    layout(location=2) in vec4 color0;

    uniform mat4 mvp;
    uniform mat4 tm; // Texture matrix

    out vec2 uv;
    out vec4 color;
    out float params; // z stores packed radius and blur
    out vec2 offset;
    out float spread; // tm[14]: shadow growth beyond the caster

    void main() {
        gl_Position = mvp * vec4(position.xy, 0.0, 1.0);
        uv = texcoord0;
        color = color0;
        params = position.z;
        vec4 tm_origin = tm * vec4(0,0,0,1);
        offset = tm_origin.xy; // Extract translation
        spread = tm_origin.z;  // tm[14]: shadow growth
    }
`

	FsShadowGLSL = `
    #version 330
    uniform sampler2D tex;
    uniform vec4 corner_radii;
    in vec2 uv;
    in vec4 color;
    in float params;
    in vec2 offset;
    in float spread;

    out vec4 frag_color;
` + glslCornerSDF + `
    void main() {
        float radius = floor(params / 4096.0) / 4.0;
        float blur = mod(params, 4096.0) / 4.0;

        vec2 uv_to_px = 1.0 / (vec2(fwidth(uv.x), fwidth(uv.y)) + 1e-6);
        vec2 half_size = uv_to_px;
        vec2 pos = uv * half_size;

        float d;
        float d_c;
        if (corner_radii.x + corner_radii.y + corner_radii.z + corner_radii.w > 0.0) {
            vec2 s_hs = max(half_size - vec2(1.5 * blur), vec2(0.0));
            vec2 c_hs = max(half_size - vec2(spread + 1.5 * blur), vec2(0.0));
            vec4 cr_s = vec4(
                (corner_radii.x > 0.0) ? max(corner_radii.x + spread, 0.0) : 0.0,
                (corner_radii.y > 0.0) ? max(corner_radii.y + spread, 0.0) : 0.0,
                (corner_radii.z > 0.0) ? max(corner_radii.z + spread, 0.0) : 0.0,
                (corner_radii.w > 0.0) ? max(corner_radii.w + spread, 0.0) : 0.0
            );
            d = sd_rounded_box_corners(pos, s_hs, cr_s);
            d_c = sd_rounded_box_corners(pos + offset, c_hs, corner_radii);
        } else {
            vec2 q = abs(pos) - half_size + vec2(radius + 1.5 * blur);
            d = length(max(q, 0.0)) + min(max(q.x, q.y), 0.0) - radius;

            float radius_caster = radius - spread;
            vec2 q_c = abs(pos + offset) - (half_size - spread)
                     + vec2(radius_caster + 1.5 * blur);
            d_c = length(max(q_c, 0.0)) + min(max(q_c.x, q_c.y), 0.0)
                - radius_caster;
        }

        float b_half = max(1.0, blur);
        float alpha_falloff = 1.0 - smoothstep(-b_half, b_half, d);
        float alpha_clip = smoothstep(-1.0, 0.0, d_c);
        float alpha = alpha_falloff * alpha_clip;

        frag_color = vec4(color.rgb, color.a * alpha);

        // sgl workaround: dummy texture sample to keep sampler bound.
        if (frag_color.a < 0.0) {
            frag_color += texture(tex, uv);
        }
    }
`

	FsBlurGLSL = `
    #version 330
    uniform sampler2D tex;
    uniform vec4 corner_radii;
    in vec2 uv;
    in vec4 color;
    in float params;

    out vec4 frag_color;
` + glslCornerSDF + `
    void main() {
        float radius = floor(params / 4096.0) / 4.0;
        float blur = mod(params, 4096.0) / 4.0;

        vec2 uv_to_px = 1.0 / (vec2(fwidth(uv.x), fwidth(uv.y)) + 1e-6);
        vec2 half_size = uv_to_px;
        vec2 pos = uv * half_size;

        float d;
        if (corner_radii.x + corner_radii.y + corner_radii.z + corner_radii.w > 0.0) {
            vec2 b_hs = max(half_size - vec2(1.5 * blur), vec2(0.0));
            d = sd_rounded_box_corners(pos, b_hs, corner_radii);
        } else {
            vec2 q = abs(pos) - half_size + vec2(radius + 1.5 * blur);
            d = length(max(q, 0.0)) + min(max(q.x, q.y), 0.0) - radius;
        }

        // Guarded: smoothstep with identical edges is undefined,
        // and a sub-quarter-pixel blur packs to exactly 0.
        float b_half = max(1.0, blur);
        float alpha = 1.0 - smoothstep(-b_half, b_half, d);

        frag_color = vec4(color.rgb, color.a * alpha);

        if (frag_color.a < 0.0) {
            frag_color += texture(tex, uv);
        }
    }
`

	VsBlurGLSL = `
    #version 330
    layout(location=0) in vec3 position;
    layout(location=1) in vec2 texcoord0;
    layout(location=2) in vec4 color0;

    uniform mat4 mvp;

    out vec2 uv;
    out vec4 color;
    out float params; // z stores packed radius and blur

    void main() {
        gl_Position = mvp * vec4(position.xy, 0.0, 1.0);
        uv = texcoord0;
        color = color0;
        params = position.z;
    }
`

	VsGradientGLSL = `
    #version 330
    layout(location=0) in vec3 position;
    layout(location=1) in vec2 texcoord0;
    layout(location=2) in vec4 color0;

    uniform mat4 mvp;
    uniform mat4 tm;

    out vec2 uv;
    out vec4 color;
    out float params;
    out vec4 stop12;
    out vec4 stop34;
    out vec4 axis;
    out vec4 meta;

    void main() {
        gl_Position = mvp * vec4(position.xy, 0.0, 1.0);
        uv = texcoord0;
        color = color0;
        params = position.z;
        stop12 = tm[0];
        stop34 = tm[1];
        axis = tm[2];
        meta = tm[3];
    }
`

	FsGradientGLSL = `
    #version 330
    uniform sampler2D tex;
    // Stops 4-7. Read here rather than passed through the vertex
    // stage: they are constant across the quad, so interpolating them
    // would cost four more varyings to deliver the same numbers.
    uniform mat4 tm2;
    uniform vec4 corner_radii;
    in vec2 uv;
    in vec4 color;
    in float params;
    in vec4 stop12;
    in vec4 stop34;
    // axis carries the linear direction (zw) or the radial target
    // radius (w). Its xy pair is spare.
    in vec4 axis;
    in vec4 meta;

    out vec4 frag_color;
` + glslCornerSDF + `
    float random(vec2 coords) {
        return fract(sin(dot(coords.xy, vec2(12.9898,78.233))) * 43758.5453);
    }

    void unpack_gradient_data(float val1, float val2, out vec4 c, out float p) {
        float r = mod(val1, 256.0);
        float g = mod(floor(val1 / 256.0), 256.0);
        float b = floor(val1 / 65536.0);
        
        float a = mod(val2, 256.0);
        p = floor(val2 / 256.0) / 10000.0;
        
        c = vec4(r/255.0, g/255.0, b/255.0, a/255.0);
    }

    void main() {
        float radius = floor(params / 4096.0) / 4.0;

        // Metadata extraction
        float hw = meta.x;
        float hh = meta.y;
        float grad_type = meta.z;
        int stop_count = int(meta.w);

        // Pixel-based position from UV
        vec2 pos = uv * vec2(hw, hh);

        float d;
        if (corner_radii.x + corner_radii.y + corner_radii.z + corner_radii.w > 0.0) {
            d = sd_rounded_box_corners(pos, vec2(hw, hh), corner_radii);
        } else {
            vec2 q = abs(pos) - vec2(hw, hh) + vec2(radius);
            d = length(max(q, 0.0)) + min(max(q.x, q.y), 0.0) - radius;
        }

        // Normalize by gradient length for uniform anti-aliasing
        float grad_len = length(vec2(dFdx(d), dFdy(d)));
        d = d / max(grad_len, 0.001);
        float sdf_alpha = 1.0 - smoothstep(-0.59, 0.59, d);

        // Unified gradient t calculation
        float t;
        if (grad_type > 0.5) {
            float target_radius = axis.w; // Packed in tm_data[11]
            t = length(pos) / target_radius;
        } else {
            vec2 stop_dir = vec2(axis.z, axis.w); // tm_data[10, 11]
            t = dot(uv, stop_dir) * 0.5 + 0.5;
        }
        t = clamp(t, 0.0, 1.0);

        // Four stops per matrix: tm's tail is spoken for by the axis
        // and metadata columns, so stops 4-7 live in tm2.
        vec4 stop_colors[12];
        float stop_positions[12];

        unpack_gradient_data(stop12.x, stop12.y, stop_colors[0], stop_positions[0]);
        unpack_gradient_data(stop12.z, stop12.w, stop_colors[1], stop_positions[1]);
        unpack_gradient_data(stop34.x, stop34.y, stop_colors[2], stop_positions[2]);
        unpack_gradient_data(stop34.z, stop34.w, stop_colors[3], stop_positions[3]);
        unpack_gradient_data(tm2[0].x, tm2[0].y, stop_colors[4], stop_positions[4]);
        unpack_gradient_data(tm2[0].z, tm2[0].w, stop_colors[5], stop_positions[5]);
        unpack_gradient_data(tm2[1].x, tm2[1].y, stop_colors[6], stop_positions[6]);
        unpack_gradient_data(tm2[1].z, tm2[1].w, stop_colors[7], stop_positions[7]);
        unpack_gradient_data(tm2[2].x, tm2[2].y, stop_colors[8], stop_positions[8]);
        unpack_gradient_data(tm2[2].z, tm2[2].w, stop_colors[9], stop_positions[9]);
        unpack_gradient_data(tm2[3].x, tm2[3].y, stop_colors[10], stop_positions[10]);
        unpack_gradient_data(tm2[3].z, tm2[3].w, stop_colors[11], stop_positions[11]);

        // Multi-stop interpolation loop
        vec4 c1 = stop_colors[0];
        vec4 c2 = c1;
        float p1 = stop_positions[0];
        float p2 = p1;

        for (int i = 1; i < 12; i++) {
            if (i >= stop_count) break;
            if (t <= stop_positions[i]) {
                c2 = stop_colors[i];
                p2 = stop_positions[i];
                c1 = stop_colors[i-1];
                p1 = stop_positions[i-1];
                break;
            }
            if (i == stop_count - 1) {
                c1 = stop_colors[i];
                c2 = c1;
                p1 = stop_positions[i];
                p2 = p1;
            }
        }

        float local_t = (t - p1) / max(p2 - p1, 0.0001);

        // Premultiplied alpha interpolation (CSS spec)
        vec3 c1_pre = c1.rgb * c1.a;
        vec3 c2_pre = c2.rgb * c2.a;
        vec3 rgb_pre = mix(c1_pre, c2_pre, local_t);
        float alpha = mix(c1.a, c2.a, local_t);
        vec3 rgb = rgb_pre / max(alpha, 0.0001);
        vec4 gradient_color = vec4(rgb, alpha);

        // Add dithering to prevent color banding
        float dither = (random(gl_FragCoord.xy) - 0.5) / 255.0;
        gradient_color.rgb += vec3(dither);

        // Combine gradient with SDF clipping and vertex opacity
        frag_color = vec4(gradient_color.rgb, gradient_color.a * sdf_alpha * color.a);

        // sgl workaround: dummy texture sample
        if (frag_color.a < 0.0) {
            frag_color += texture(tex, uv);
        }
    }
`

	VsCustomGLSL = `
    #version 330
    layout(location=0) in vec3 position;
    layout(location=1) in vec2 texcoord0;
    layout(location=2) in vec4 color0;

    uniform mat4 mvp;
    uniform mat4 tm;

    out vec2 uv;
    out vec4 color;
    out float params;
    out vec4 p0;
    out vec4 p1;
    out vec4 p2;
    out vec4 p3;

    void main() {
        gl_Position = mvp * vec4(position.xy, 0.0, 1.0);
        uv = texcoord0;
        color = color0;
        params = position.z;
        p0 = tm[0];
        p1 = tm[1];
        p2 = tm[2];
        p3 = tm[3];
    }
`

	VsFilterBlurGLSL = `
    #version 330
    layout(location=0) in vec3 position;
    layout(location=1) in vec2 texcoord0;
    layout(location=2) in vec4 color0;

    uniform mat4 mvp;
    uniform mat4 tm;

    out vec2 uv;
    out vec4 color;
    out float std_dev;

    void main() {
        gl_Position = mvp * vec4(position.xy, 0.0, 1.0);
        uv = texcoord0;
        color = color0;
        std_dev = tm[0][0];
    }
`

	FsFilterBlurHGLSL = `
    #version 330
    uniform sampler2D tex_smp;
    in vec2 uv;
    in float std_dev;

    out vec4 frag_color;

    void main() {
        // Normalized Gaussian weights for sigma=1, 13 taps
        float w[7] = float[7](0.19947, 0.17603, 0.12098, 0.06476, 0.02700, 0.00877, 0.00222);
        vec2 tex_size = vec2(textureSize(tex_smp, 0));
        float step_size = std_dev / tex_size.x;

        frag_color = texture(tex_smp, uv) * w[0];
        for (int i = 1; i < 7; i++) {
            float off = float(i) * step_size;
            frag_color += texture(tex_smp, uv + vec2(off, 0.0)) * w[i];
            frag_color += texture(tex_smp, uv - vec2(off, 0.0)) * w[i];
        }
    }
`

	FsFilterBlurVGLSL = `
    #version 330
    uniform sampler2D tex_smp;
    in vec2 uv;
    in float std_dev;

    out vec4 frag_color;

    void main() {
        float w[7] = float[7](0.19947, 0.17603, 0.12098, 0.06476, 0.02700, 0.00877, 0.00222);
        vec2 tex_size = vec2(textureSize(tex_smp, 0));
        float step_size = std_dev / tex_size.y;

        frag_color = texture(tex_smp, uv) * w[0];
        for (int i = 1; i < 7; i++) {
            float off = float(i) * step_size;
            frag_color += texture(tex_smp, uv + vec2(0.0, off)) * w[i];
            frag_color += texture(tex_smp, uv - vec2(0.0, off)) * w[i];
        }
    }
`

	FsFilterColorGLSL = `
    #version 330
    uniform sampler2D tex_smp;
    uniform mat4 tm;
    in vec2 uv;

    out vec4 frag_color;

    void main() {
        vec4 src = texture(tex_smp, uv);
        frag_color = clamp(tm * src, 0.0, 1.0);
    }
`

	FsImageClipGLSL = `
    #version 330
    uniform sampler2D tex;
    uniform vec4 corner_radii;
    in vec2 uv;
    in vec4 color;
    in float params;

    out vec4 frag_color;
` + glslCornerSDF + `
    void main() {
        float radius = floor(params / 4096.0) / 4.0;

        vec2 uv_to_px = 1.0 / (vec2(fwidth(uv.x), fwidth(uv.y)) + 1e-6);
        vec2 half_size = uv_to_px;
        vec2 pos = uv * half_size;

        float d;
        if (corner_radii.x + corner_radii.y + corner_radii.z + corner_radii.w > 0.0) {
            d = sd_rounded_box_corners(pos, half_size, corner_radii);
        } else {
            vec2 q = abs(pos) - half_size + vec2(radius);
            d = length(max(q, 0.0)) + min(max(q.x, q.y), 0.0) - radius;
        }

        float grad_len = length(vec2(dFdx(d), dFdy(d)));
        d = d / max(grad_len, 0.001);
        float alpha = 1.0 - smoothstep(-0.59, 0.59, d);

        // Remap -1..1 to 0..1 for texture sampling
        vec2 tex_uv = uv * 0.5 + 0.5;
        vec4 tex_color = texture(tex, tex_uv);
        frag_color = vec4(tex_color.rgb, tex_color.a * alpha * color.a);
    }
`

	FsStencilGLSL = `
    #version 330
    uniform sampler2D tex;
    uniform vec4 corner_radii;
    in vec2 uv;
    in vec4 color;
    in float params;

    out vec4 frag_color;
` + glslCornerSDF + `
    void main() {
        float radius = floor(params / 4096.0) / 4.0;

        vec2 uv_to_px = 1.0 / (vec2(fwidth(uv.x), fwidth(uv.y)) + 1e-6);
        vec2 half_size = uv_to_px;
        vec2 pos = uv * half_size;

        float d;
        if (corner_radii.x + corner_radii.y + corner_radii.z + corner_radii.w > 0.0) {
            d = sd_rounded_box_corners(pos, half_size, corner_radii);
        } else {
            vec2 q = abs(pos) - half_size + vec2(radius);
            d = length(max(q, 0.0)) + min(max(q.x, q.y), 0.0) - radius;
        }

        float grad_len = length(vec2(dFdx(d), dFdy(d)));
        d = d / max(grad_len, 0.001);
        float alpha = 1.0 - smoothstep(-0.59, 0.59, d);

        if (alpha < 0.5) discard;
        frag_color = vec4(1.0);

        // sgl workaround: dummy texture sample
        if (frag_color.a < 0.0) {
            frag_color += texture(tex, uv);
        }
    }
`

	FsFilterTextureGLSL = `
    #version 330
    uniform sampler2D tex_smp;
    in vec2 uv;
    in vec4 color;

    out vec4 frag_color;

    void main() {
        frag_color = texture(tex_smp, uv) * color;
    }
`
)
