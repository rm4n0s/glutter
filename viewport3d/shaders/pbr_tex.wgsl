// The PBR material of pbr.wgsl for a device without storage buffers (WebGL 2; SPEC §27.13, step 67.9): the same body, with the
// joint matrices, the morph weights and the morph deltas in RGBA32Float textures (skin_texture.wgsl.inc), at the group and
// binding of the storage buffers that they replace.

@group(2) @binding(5) var joint_matrices: texture_2d<f32>;
@group(2) @binding(6) var morph_weights: texture_2d<f32>;
@group(3) @binding(0) var morph_deltas: texture_2d<f32>;
//#include "skin_texture.wgsl.inc"

//#include "pbr_body.wgsl.inc"
