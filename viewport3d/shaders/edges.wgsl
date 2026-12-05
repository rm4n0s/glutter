// The feature edges of the retained items (viewport3d/retained.go): the segments of many items in one buffer, each with the number of
// its item, whose matrix is four texels (its columns) of a texture of 1024 texels a row. They look as the edges of line.wgsl do, in
// one color and without dashes.

//#include "common.wgsl.inc"
//#include "segment.wgsl.inc"

struct LineMaterial {
	color: vec4<f32>,
	// params are: x the width in logical pixels, z the relative pull of the line towards the camera (line.wgsl).
	params: vec4<f32>,
	pattern: array<vec4<f32>, 2>,
}

@group(1) @binding(0) var<uniform> line: LineMaterial;
@group(2) @binding(0) var item_matrices: texture_2d<f32>;

struct VOut {
	@builtin(position) clip: vec4<f32>,
	@location(0) across: f32,
	@location(1) along: f32,
	@location(2) length_px: f32,
}

fn item_column(i: u32) -> vec4<f32> {
	return textureLoad(item_matrices, vec2<i32>(i32(i % 1024u), i32(i / 1024u)), 0);
}

@vertex
fn vs_main(@location(0) p0: vec3<f32>, @location(1) p1: vec3<f32>, @location(2) number: u32, @location(3) corner: vec2<f32>) -> VOut {
	let i = 4u * number;
	let m = mat4x4<f32>(item_column(i), item_column(i + 1u), item_column(i + 2u), item_column(i + 3u));
	let a = (frame.view * (m * vec4<f32>(p0, 1.0))).xyz;
	let b = (frame.view * (m * vec4<f32>(p1, 1.0))).xyz;
	let q = segment_quad(a, b, corner, line.params.x, line.params.z);
	var o: VOut;
	o.clip = q.clip;
	if (dot(m[0], m[0]) == 0.0) {
		// An item that is not drawn from here: a line of no length would be a dot.
		o.clip = vec4<f32>(2.0, 2.0, 2.0, 1.0);
	}
	o.across = q.across;
	o.along = q.along;
	o.length_px = q.length_px;
	return o;
}

@fragment
fn fs_main(in: VOut) -> @location(0) vec4<f32> {
	let a = line.color.a * segment_cover(line.params.x, in.across, in.along, in.length_px);
	return vec4<f32>(line.color.rgb * a, a);
}
