package viewport3d

import (
	"encoding/binary"
	"math"

	"github.com/rm4n0s/glutter/gpu"
	"github.com/rm4n0s/glutter/viewport3d/shaders"
)

// envTriangle is the triangle that covers a target, as the vertices of env_render.wgsl's vs_main.
var envTriangle = [6]float32{-1, -1, 3, -1, -1, 3}

// buildEnvironmentRender is buildEnvironment for a device without compute (WebGL 2; SPEC §27.13, step 67.8): the same cubes,
// levels, parameters and copies, but each level is drawn into its array texture by six render passes, one for each face (a
// layer view as the attachment), each a full-screen triangle whose fragment shader (env_render.wgsl) computes the color that
// the compute version writes. The uniform buffer has a record for each level and face, with the face in options.z. The
// source is read with the same sampler as in buildEnvironment.
func (r *Renderer) buildEnvironmentRender(enc *gpu.CommandEncoder, env *Environment) error {
	e := &r.pbr.env
	if r.mods.envRender == nil {
		var err error
		if r.mods.envRender, err = r.dev.NewShaderModule(shaders.EnvRender); err != nil {
			return err
		}
	}
	var err error
	if e.samp, err = r.dev.NewSampler(gpu.SamplerDesc{Label: "viewport3d environment", MagFilter: gpu.FilterModeLinear, MinFilter: gpu.FilterModeLinear,
		MipmapFilter: gpu.FilterModeLinear}); err != nil {
		return err
	}
	// The passes read the source as buildEnvironment's do: the nearest texel of two mip levels.
	csamp, err := r.dev.NewSampler(gpu.SamplerDesc{Label: "viewport3d environment passes", MagFilter: gpu.FilterModeNearest, MinFilter: gpu.FilterModeNearest,
		MipmapFilter: gpu.FilterModeLinear})
	if err != nil {
		return err
	}
	r.later(csamp)
	cube := func(label string, size, levels int) (*gpu.Texture, error) {
		return r.dev.NewTexture(gpu.TextureDesc{Label: label, Kind: gpu.TextureKindCube, Size: gpu.Extent3D{Width: size, Height: size, DepthOrArrayLayers: 6},
			MipLevelCount: levels, Format: gpu.TextureFormatRGBA16Float, Usage: gpu.TextureUsageTextureBinding | gpu.TextureUsageCopySrc})
	}
	if e.spec, err = cube("viewport3d specular environment", specularSize, specularLevels); err != nil {
		return err
	}
	if e.irr, err = cube("viewport3d irradiance", irradianceSize, 1); err != nil {
		return err
	}
	source := (*gpu.Texture)(nil)
	srcSize, srgb := float32(skySize), float32(0)
	var jobs []envDispatch
	var skyJobs []envDispatch
	if env != nil {
		source = env.cube
		srcSize = float32(source.Size().Width)
		if source.Format() == gpu.TextureFormatRGBA8Unorm {
			srgb = 1
		}
	} else {
		if e.sky, err = cube("viewport3d sky", skySize, skyLevels); err != nil {
			return err
		}
		source = e.sky
		for l := 0; l < skyLevels; l++ {
			skyJobs = append(skyJobs, envDispatch{entry: "fs_sky", size: skySize >> l, sky: 1})
		}
	}
	for l := 0; l < specularLevels; l++ {
		jobs = append(jobs, envDispatch{entry: "fs_specular", size: specularSize >> l, rough: float32(l) / float32(specularLevels-1), count: specularSamples, srcSize: srcSize, srgb: srgb})
	}
	jobs = append(jobs, envDispatch{entry: "fs_irradiance", size: irradianceSize, count: irradianceSteps, srcSize: srcSize, srgb: srgb})

	// One uniform buffer holds the parameters of every pass: the record of the face f of the level i is record 6i+f.
	all := append(append([]envDispatch(nil), skyJobs...), jobs...)
	params := make([]byte, len(all)*6*envParamsStride)
	for i, j := range all {
		for f := 0; f < 6; f++ {
			off := (i*6 + f) * envParamsStride
			putVec4(params, off, float32(j.size), j.rough, j.count, j.srcSize)
			putVec4(params, off+16, j.srgb, j.sky, float32(f), 0)
		}
	}
	pbuf, err := r.newBuffer("viewport3d environment parameters", params, gpu.BufferUsageUniform)
	if err != nil {
		return err
	}
	r.later(pbuf)
	var corners [len(envTriangle) * 4]byte
	for i, v := range envTriangle {
		binary.LittleEndian.PutUint32(corners[i*4:], math.Float32bits(v))
	}
	tri, err := r.newBuffer("viewport3d environment triangle", corners[:], gpu.BufferUsageVertex)
	if err != nil {
		return err
	}
	r.later(tri)

	pipes := map[string]*gpu.RenderPipeline{}
	pipeOf := func(entry string) (*gpu.RenderPipeline, error) {
		if p := pipes[entry]; p != nil {
			return p, nil
		}
		p, err := r.dev.NewRenderPipeline(gpu.RenderPipelineDesc{
			Label: "viewport3d " + entry,
			Vertex: gpu.VertexState{Module: r.mods.envRender, EntryPoint: "vs_main", Buffers: []gpu.VertexBufferLayout{
				{ArrayStride: 8, Attributes: []gpu.VertexAttribute{{ShaderLocation: 0, Format: gpu.VertexFormatFloat32x2}}}}},
			Fragment: gpu.FragmentState{Module: r.mods.envRender, EntryPoint: entry, Targets: []gpu.ColorTargetState{{Format: gpu.TextureFormatRGBA16Float}}},
		})
		if err != nil {
			return nil, err
		}
		pipes[entry] = p
		r.later(p)
		return p, nil
	}
	// The textures that the passes draw into: one array of six layers for each level, copied into the cubes afterwards.
	temps := make([]*gpu.Texture, len(all))
	for i, j := range all {
		if temps[i], err = r.dev.NewTexture(gpu.TextureDesc{Label: "viewport3d environment level", Kind: gpu.TextureKind2DArray,
			Size: gpu.Extent3D{Width: j.size, Height: j.size, DepthOrArrayLayers: 6}, Format: gpu.TextureFormatRGBA16Float,
			Usage: gpu.TextureUsageRenderAttachment | gpu.TextureUsageCopySrc}); err != nil {
			return err
		}
		r.later(temps[i])
	}

	run := func(from, to int, label string) error {
		for i := from; i < to; i++ {
			j := all[i]
			pipe, err := pipeOf(j.entry)
			if err != nil {
				return err
			}
			entries := []gpu.BindGroupEntry{{Binding: 0, Buffer: pbuf, Size: 32}}
			if j.entry != "fs_sky" {
				entries = append(entries, gpu.BindGroupEntry{Binding: 1, TextureView: source.View()}, gpu.BindGroupEntry{Binding: 2, Sampler: csamp})
			}
			group, err := r.dev.NewBindGroup(gpu.BindGroupDesc{Label: "viewport3d environment", Layout: pipe.BindGroupLayout(0), Entries: entries})
			if err != nil {
				return err
			}
			r.later(group)
			for f := 0; f < 6; f++ {
				pass := enc.BeginRenderPass(gpu.RenderPassDesc{Label: label,
					ColorAttachments: []gpu.RenderPassColorAttachment{{View: temps[i].LayerView(0, f)}}})
				pass.SetPipeline(pipe)
				pass.SetBindGroup(0, group, uint32((i*6+f)*envParamsStride))
				pass.SetVertexBuffer(0, tri, 0)
				pass.Draw(3, 1, 0, 0)
				pass.End()
			}
		}
		return nil
	}
	if len(skyJobs) > 0 {
		if err := run(0, len(skyJobs), "viewport3d sky"); err != nil {
			return err
		}
		for l := range skyJobs {
			enc.CopyTextureToTexture(gpu.TextureCopy{Texture: temps[l]}, gpu.TextureCopy{Texture: e.sky, MipLevel: l},
				gpu.Extent3D{Width: skySize >> l, Height: skySize >> l, DepthOrArrayLayers: 6})
		}
	}
	if err := run(len(skyJobs), len(all), "viewport3d prefilter"); err != nil {
		return err
	}
	for l := 0; l < specularLevels; l++ {
		i := len(skyJobs) + l
		enc.CopyTextureToTexture(gpu.TextureCopy{Texture: temps[i]}, gpu.TextureCopy{Texture: e.spec, MipLevel: l},
			gpu.Extent3D{Width: specularSize >> l, Height: specularSize >> l, DepthOrArrayLayers: 6})
	}
	enc.CopyTextureToTexture(gpu.TextureCopy{Texture: temps[len(all)-1]}, gpu.TextureCopy{Texture: e.irr},
		gpu.Extent3D{Width: irradianceSize, Height: irradianceSize, DepthOrArrayLayers: 6})
	return nil
}
