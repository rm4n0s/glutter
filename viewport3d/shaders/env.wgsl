// The environment of viewport3d's image-based lighting (SPEC §28.5), made by compute passes: the neutral default sky, the
// prefiltered specular levels (GGX, importance sampled; one level for each roughness) and the diffuse irradiance. Each entry
// point writes one level of a cube, as a texture array of six layers (a storage binding cannot take a cube), which the renderer
// copies into the cube that the material samples. The colors are computed by env_common.wgsl.inc, which env_render.wgsl (the
// render passes of a device without compute) shares.

//#include "env_common.wgsl.inc"

@group(0) @binding(3) var dst: texture_storage_2d_array<rgba16float, write>;

// cs_sky writes the default sky.
@compute @workgroup_size(8, 8, 1)
fn cs_sky(@builtin(global_invocation_id) id: vec3<u32>) {
	let size = u32(params.size.x);
	if (id.x >= size || id.y >= size) {
		return;
	}
	let d = face_direction(id.z, i32(id.x), i32(id.y), params.size.x);
	textureStore(dst, vec2<i32>(i32(id.x), i32(id.y)), i32(id.z), vec4<f32>(sky(d), 1.0));
}

// cs_specular writes a prefiltered specular level (specular_color).
@compute @workgroup_size(8, 8, 1)
fn cs_specular(@builtin(global_invocation_id) id: vec3<u32>) {
	let size = u32(params.size.x);
	if (id.x >= size || id.y >= size) {
		return;
	}
	let n = face_direction(id.z, i32(id.x), i32(id.y), params.size.x);
	textureStore(dst, vec2<i32>(i32(id.x), i32(id.y)), i32(id.z), vec4<f32>(specular_color(n), 1.0));
}

// cs_irradiance writes the irradiance (irradiance_color).
@compute @workgroup_size(8, 8, 1)
fn cs_irradiance(@builtin(global_invocation_id) id: vec3<u32>) {
	let size = u32(params.size.x);
	if (id.x >= size || id.y >= size) {
		return;
	}
	let n = face_direction(id.z, i32(id.x), i32(id.y), params.size.x);
	textureStore(dst, vec2<i32>(i32(id.x), i32(id.y)), i32(id.z), vec4<f32>(irradiance_color(n), 1.0));
}
