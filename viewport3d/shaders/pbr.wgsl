// The PBR metallic-roughness material of viewport3d (SPEC §28.5): the BRDF of the glTF 2.0 specification (appendix B: GGX
// distribution, the height-correlated Smith visibility, Schlick's Fresnel and a Lambert diffuse), the scene's directional
// lights, image-based lighting from the prefiltered environment (split sum, with the analytic fit of the BRDF's table by
// Karis), one directional shadow map, normal, occlusion and emissive maps, skinning and morph targets in the vertex shader.
//
// A mesh of this material has one vertex buffer of a fixed layout (position, normal, tangent, two texture coordinates, color,
// joints and weights; what the mesh lacks is zero, and the item's flags say what it has), so there is one vertex function. The
// shader writes linear radiance, premultiplied by the alpha: the renderer draws the frame into a float target and tonemap.wgsl
// makes the colors of the display (SPEC §28.5, "Decided in step 31.9").
//
// The positions are float32 relative to the mesh's origin; the instance's matrix takes them to the view space, whose origin is
// the eye (D30). Skin matrices are in the mesh's space (the renderer makes them in float64 relative to the item).

// The joint matrices and the morph weights of the frame, and the morph deltas of the mesh: for each vertex and each target, the
// change of the position and of the normal (xyz of two vec4). The shader reads them through joint_matrix, morph_weight and
// morph_delta (pbr_tex.wgsl keeps them in textures, for a device without storage buffers).
@group(2) @binding(5) var<storage, read> joint_matrices: array<mat4x4<f32>>;
@group(2) @binding(6) var<storage, read> morph_weights: array<f32>;
@group(3) @binding(0) var<storage, read> morph_deltas: array<vec4<f32>>;
//#include "skin_storage.wgsl.inc"

//#include "pbr_body.wgsl.inc"
