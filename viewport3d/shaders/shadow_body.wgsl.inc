struct VOut {
	@builtin(position) clip: vec4<f32>,
	@location(0) depth: f32,
}

const SKINNED: u32 = 32u;

// light_view takes what the matrices of vs_shadow_simple give to the clip space of the light: the identity for those that give it
// already, and the light for the retained items, which are relative to an anchor (viewport3d/retained.go).
@group(0) @binding(2) var<uniform> light_view: mat4x4<f32>;

// vs_shadow_simple is for the meshes of the other materials, and for the retained items: positions only.
@vertex
fn vs_shadow_simple(@location(0) p: vec3<f32>,
	@location(8) m0: vec4<f32>, @location(9) m1: vec4<f32>, @location(10) m2: vec4<f32>, @location(11) m3: vec4<f32>) -> VOut {
	var o: VOut;
	o.clip = light_view * (mat4x4<f32>(m0, m1, m2, m3) * vec4<f32>(p, 1.0));
	o.depth = o.clip.z;
	return o;
}

// vs_shadow_full is for the meshes of the PBR material, with the vertex layout of pbr.wgsl.
@vertex
fn vs_shadow_full(@builtin(vertex_index) vertex: u32, @location(0) p: vec3<f32>, @location(6) joints: vec4<u32>, @location(7) weights: vec4<f32>,
	@location(8) m0: vec4<f32>, @location(9) m1: vec4<f32>, @location(10) m2: vec4<f32>, @location(11) m3: vec4<f32>,
	@location(13) extra: vec4<f32>) -> VOut {
	var pos = p;
	let targets = u32(extra.z);
	if (targets > 0u) {
		let wbase = u32(extra.y);
		for (var k = 0u; k < targets; k = k + 1u) {
			let w = morph_weight(wbase + k);
			if (w != 0.0) {
				pos = pos + w * morph_delta((vertex * targets + k) * 2u).xyz;
			}
		}
	}
	if ((u32(extra.w) & SKINNED) != 0u) {
		let jb = u32(extra.x);
		let skin = joint_matrix(jb + joints.x) * weights.x + joint_matrix(jb + joints.y) * weights.y +
			joint_matrix(jb + joints.z) * weights.z + joint_matrix(jb + joints.w) * weights.w;
		pos = (skin * vec4<f32>(pos, 1.0)).xyz;
	}
	var o: VOut;
	o.clip = mat4x4<f32>(m0, m1, m2, m3) * vec4<f32>(pos, 1.0);
	o.depth = o.clip.z;
	return o;
}

@fragment
fn fs_shadow(in: VOut) -> @location(0) f32 {
	return in.depth;
}
