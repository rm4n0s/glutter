// How pbr_tex.wgsl and shadow_tex.wgsl read the skins and the morph targets on a device without storage buffers (WebGL 2;
// SPEC §27.13, step 67.9): the same functions as skin_storage.wgsl.inc, over RGBA32Float textures of 1024 texels a row that
// the shader declares (joint_matrices, morph_weights, morph_deltas). The element i of an array is the texel (i mod 1024,
// i / 1024); a joint matrix is four texels, its columns; a morph weight is one texel, the weight in x; a morph delta is one
// texel.

fn skin_texel(i: u32) -> vec2<i32> {
	return vec2<i32>(i32(i % 1024u), i32(i / 1024u));
}

fn joint_matrix(i: u32) -> mat4x4<f32> {
	let b = 4u * i;
	return mat4x4<f32>(textureLoad(joint_matrices, skin_texel(b), 0), textureLoad(joint_matrices, skin_texel(b + 1u), 0),
		textureLoad(joint_matrices, skin_texel(b + 2u), 0), textureLoad(joint_matrices, skin_texel(b + 3u), 0));
}

fn morph_weight(i: u32) -> f32 {
	return textureLoad(morph_weights, skin_texel(i), 0).x;
}

fn morph_delta(i: u32) -> vec4<f32> {
	return textureLoad(morph_deltas, skin_texel(i), 0);
}
