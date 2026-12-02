// How pbr.wgsl and shadow.wgsl read the skins and the morph targets on a device with storage buffers: by index in the
// arrays that the shader declares (joint_matrices, morph_weights, morph_deltas). skin_texture.wgsl.inc has the same functions
// over textures (step 67.9).
fn joint_matrix(i: u32) -> mat4x4<f32> {
	return joint_matrices[i];
}

fn morph_weight(i: u32) -> f32 {
	return morph_weights[i];
}

fn morph_delta(i: u32) -> vec4<f32> {
	return morph_deltas[i];
}
