// The shadow map of shadow.wgsl for a device without storage buffers (WebGL 2; SPEC §27.13, step 67.9): the same body, with the
// skins and the morph targets in textures (skin_texture.wgsl.inc), at the group and binding of the storage buffers that they
// replace.

@group(0) @binding(0) var joint_matrices: texture_2d<f32>;
@group(0) @binding(1) var morph_weights: texture_2d<f32>;
@group(1) @binding(0) var morph_deltas: texture_2d<f32>;
//#include "skin_texture.wgsl.inc"

//#include "shadow_body.wgsl.inc"
