// The environment passes of a device without compute (WebGL 2; SPEC §27.13, step 67.8): the colors of env.wgsl, drawn by
// render passes instead of written by compute passes. Each pass draws one full-screen triangle into one layer (a face) of the
// array texture of a level; the face is params.options.z. Row 0 of a target is its top row on every device (SPEC §27.13), so
// the texel (x, y) of a fragment is the texel (x, y) that the compute version writes.

//#include "env_common.wgsl.inc"

// vs_main passes on the corners of the triangle that covers the target: (-1, -1), (3, -1) and (-1, 3), from a vertex buffer
// (a shader never reads the vertex index on every device, SPEC §27.1).
@vertex
fn vs_main(@location(0) corner: vec2<f32>) -> @builtin(position) vec4<f32> {
	return vec4<f32>(corner, 0.0, 1.0);
}

// texel_direction is the direction of the texel under the fragment, on the face of the pass.
fn texel_direction(p: vec4<f32>) -> vec3<f32> {
	return face_direction(u32(params.options.z), i32(p.x), i32(p.y), params.size.x);
}

// fs_sky draws the default sky.
@fragment
fn fs_sky(@builtin(position) p: vec4<f32>) -> @location(0) vec4<f32> {
	return vec4<f32>(sky(texel_direction(p)), 1.0);
}

// fs_specular draws a prefiltered specular level.
@fragment
fn fs_specular(@builtin(position) p: vec4<f32>) -> @location(0) vec4<f32> {
	return vec4<f32>(specular_color(texel_direction(p)), 1.0);
}

// fs_irradiance draws the irradiance.
@fragment
fn fs_irradiance(@builtin(position) p: vec4<f32>) -> @location(0) vec4<f32> {
	return vec4<f32>(irradiance_color(texel_direction(p)), 1.0);
}
