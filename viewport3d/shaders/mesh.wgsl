// The meshes of triangles of viewport3d (SPEC §27.8): unlit and Blinn-Phong shading. The vertex entry points differ in the
// attributes they read (p position, n normal, u texture coordinates, c color); the renderer picks the one that a mesh has.
// The positions are float32 relative to the mesh's origin and the model-view matrix of each instance takes them to the view,
// whose origin is the eye (D30): the numbers are small near the camera.

//#include "common.wgsl.inc"

struct Material {
	color: vec4<f32>,
	// specular is the highlight's color, and its exponent in w.
	specular: vec4<f32>,
	// flags are: x 1 when the material is lit, y 1 for vertex colors, z 1 for a texture, w 1 when the output is opaque.
	flags: vec4<f32>,
}

@group(1) @binding(0) var<uniform> material: Material;
@group(1) @binding(1) var tex: texture_2d<f32>;
@group(1) @binding(2) var samp: sampler;

struct VOut {
	@builtin(position) clip: vec4<f32>,
	@location(0) view_pos: vec3<f32>,
	@location(1) normal: vec3<f32>,
	@location(2) uv: vec2<f32>,
	@location(3) color: vec4<f32>,
	// tint is the color of a selected item, and in a the part of it that replaces the material's.
	@location(4) tint: vec4<f32>,
}

fn vertex_common(p: vec3<f32>, n: vec3<f32>, uv: vec2<f32>, c: vec4<f32>, m0: vec4<f32>, m1: vec4<f32>, m2: vec4<f32>, m3: vec4<f32>, tint: vec4<f32>) -> VOut {
	let m = mat4x4<f32>(m0, m1, m2, m3);
	let vp = frame.view * (m * vec4<f32>(p, 1.0));
	var o: VOut;
	o.view_pos = vp.xyz;
	o.clip = frame.proj * vp;
	o.normal = (frame.view * (m * vec4<f32>(n, 0.0))).xyz;
	o.uv = uv;
	o.color = c;
	o.tint = tint;
	return o;
}

@vertex
fn vs_p(@location(0) p: vec3<f32>,
	@location(4) m0: vec4<f32>, @location(5) m1: vec4<f32>, @location(6) m2: vec4<f32>, @location(7) m3: vec4<f32>, @location(8) tint: vec4<f32>) -> VOut {
	return vertex_common(p, vec3<f32>(0.0), vec2<f32>(0.0), vec4<f32>(1.0), m0, m1, m2, m3, tint);
}

@vertex
fn vs_pn(@location(0) p: vec3<f32>, @location(1) n: vec3<f32>,
	@location(4) m0: vec4<f32>, @location(5) m1: vec4<f32>, @location(6) m2: vec4<f32>, @location(7) m3: vec4<f32>, @location(8) tint: vec4<f32>) -> VOut {
	return vertex_common(p, n, vec2<f32>(0.0), vec4<f32>(1.0), m0, m1, m2, m3, tint);
}

@vertex
fn vs_pu(@location(0) p: vec3<f32>, @location(2) uv: vec2<f32>,
	@location(4) m0: vec4<f32>, @location(5) m1: vec4<f32>, @location(6) m2: vec4<f32>, @location(7) m3: vec4<f32>, @location(8) tint: vec4<f32>) -> VOut {
	return vertex_common(p, vec3<f32>(0.0), uv, vec4<f32>(1.0), m0, m1, m2, m3, tint);
}

@vertex
fn vs_pc(@location(0) p: vec3<f32>, @location(3) c: vec4<f32>,
	@location(4) m0: vec4<f32>, @location(5) m1: vec4<f32>, @location(6) m2: vec4<f32>, @location(7) m3: vec4<f32>, @location(8) tint: vec4<f32>) -> VOut {
	return vertex_common(p, vec3<f32>(0.0), vec2<f32>(0.0), c, m0, m1, m2, m3, tint);
}

@vertex
fn vs_pnu(@location(0) p: vec3<f32>, @location(1) n: vec3<f32>, @location(2) uv: vec2<f32>,
	@location(4) m0: vec4<f32>, @location(5) m1: vec4<f32>, @location(6) m2: vec4<f32>, @location(7) m3: vec4<f32>, @location(8) tint: vec4<f32>) -> VOut {
	return vertex_common(p, n, uv, vec4<f32>(1.0), m0, m1, m2, m3, tint);
}

@vertex
fn vs_pnc(@location(0) p: vec3<f32>, @location(1) n: vec3<f32>, @location(3) c: vec4<f32>,
	@location(4) m0: vec4<f32>, @location(5) m1: vec4<f32>, @location(6) m2: vec4<f32>, @location(7) m3: vec4<f32>, @location(8) tint: vec4<f32>) -> VOut {
	return vertex_common(p, n, vec2<f32>(0.0), c, m0, m1, m2, m3, tint);
}

@vertex
fn vs_puc(@location(0) p: vec3<f32>, @location(2) uv: vec2<f32>, @location(3) c: vec4<f32>,
	@location(4) m0: vec4<f32>, @location(5) m1: vec4<f32>, @location(6) m2: vec4<f32>, @location(7) m3: vec4<f32>, @location(8) tint: vec4<f32>) -> VOut {
	return vertex_common(p, vec3<f32>(0.0), uv, c, m0, m1, m2, m3, tint);
}

@vertex
fn vs_pnuc(@location(0) p: vec3<f32>, @location(1) n: vec3<f32>, @location(2) uv: vec2<f32>, @location(3) c: vec4<f32>,
	@location(4) m0: vec4<f32>, @location(5) m1: vec4<f32>, @location(6) m2: vec4<f32>, @location(7) m3: vec4<f32>, @location(8) tint: vec4<f32>) -> VOut {
	return vertex_common(p, n, uv, c, m0, m1, m2, m3, tint);
}

// The merged meshes (retained.go): the vertices of many items in one buffer, each with the number of its item, whose matrix is
// four texels (its columns) of a texture of 1024 texels a row.
@group(2) @binding(0) var item_matrices: texture_2d<f32>;

fn item_column(i: u32) -> vec4<f32> {
	return textureLoad(item_matrices, vec2<i32>(i32(i % 1024u), i32(i / 1024u)), 0);
}

@vertex
fn vs_merged_p(@location(0) p: vec3<f32>, @location(9) item: u32) -> VOut {
	let i = 4u * item;
	return vertex_common(p, vec3<f32>(0.0), vec2<f32>(0.0), vec4<f32>(1.0), item_column(i), item_column(i + 1u), item_column(i + 2u), item_column(i + 3u), vec4<f32>(0.0));
}

@vertex
fn vs_merged_pn(@location(0) p: vec3<f32>, @location(1) n: vec3<f32>, @location(9) item: u32) -> VOut {
	let i = 4u * item;
	return vertex_common(p, n, vec2<f32>(0.0), vec4<f32>(1.0), item_column(i), item_column(i + 1u), item_column(i + 2u), item_column(i + 3u), vec4<f32>(0.0));
}

@fragment
fn fs_main(in: VOut, @builtin(front_facing) front: bool) -> @location(0) vec4<f32> {
	// Derivatives and sampling are taken where the control flow is uniform, then selected.
	let flat_normal = cross(dpdx(in.view_pos), dpdy(in.view_pos));
	let texel = textureSample(tex, samp, in.uv);
	if (section_clipped(in.view_pos, -1)) {
		discard;
	}

	var base = material.color;
	if (material.flags.y > 0.5) {
		base = base * in.color;
	}
	if (material.flags.z > 0.5) {
		base = base * texel;
	}
	var rgb = mix(base.rgb, in.tint.rgb, in.tint.a);
	if (material.flags.x > 0.5) {
		let v = normalize(-in.view_pos);
		var n = in.normal;
		if (dot(n, n) < 0.25) {
			// No normals: the face is flat, and shaded as seen from the camera.
			n = normalize(flat_normal);
			if (dot(n, v) < 0.0) {
				n = -n;
			}
		} else {
			n = normalize(n);
			if (!front) {
				n = -n;
			}
		}
		var light = frame.ambient.rgb;
		var spec = vec3<f32>(0.0);
		for (var i = 0; i < 5; i = i + 1) {
			let l = normalize(frame.lights[i].dir.xyz);
			let nl = max(dot(n, l), 0.0);
			light = light + frame.lights[i].color.rgb * nl;
			if (nl > 0.0) {
				let h = normalize(l + v);
				spec = spec + frame.lights[i].color.rgb * pow(max(dot(n, h), 0.0), material.specular.w);
			}
		}
		rgb = rgb * light + material.specular.rgb * spec;
	}
	var a = base.a;
	if (material.flags.w > 0.5) {
		a = 1.0;
	}
	// Premultiplied alpha, for the blending of transparent items.
	return vec4<f32>(min(rgb, vec3<f32>(1.0)) * a, a);
}

// fs_mask is the fragment function of the mask that the outline of a selection is made from: white where a selected item is.
@fragment
fn fs_mask(in: VOut) -> @location(0) vec4<f32> {
	if (section_clipped(in.view_pos, -1)) {
		discard;
	}
	return vec4<f32>(1.0);
}
