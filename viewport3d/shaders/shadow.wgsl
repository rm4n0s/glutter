// The shadow map of viewport3d (SPEC §28.5): the items seen from the light, as depth. The matrix of an instance takes the item's
// positions straight to the clip space of the light (an orthographic projection fitted to the scene), so the shader needs no
// frame data. The depth is written as a color of a float target (the depth formats cannot be sampled, SPEC §27.2) and read with
// textureLoad by pbr.wgsl. The skin and the morph targets of an item are applied as in the PBR vertex shader.

// The skins and the morph targets, as in pbr.wgsl (shadow_tex.wgsl keeps them in textures).
@group(0) @binding(0) var<storage, read> joint_matrices: array<mat4x4<f32>>;
@group(0) @binding(1) var<storage, read> morph_weights: array<f32>;
@group(1) @binding(0) var<storage, read> morph_deltas: array<vec4<f32>>;
//#include "skin_storage.wgsl.inc"

//#include "shadow_body.wgsl.inc"
