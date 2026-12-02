// Package resourcetest makes every kind of resource on the GPU device of package gles and reports
// what the GL context said: the check of step 67.3 (SPEC §27.13) that the browser test (through the
// page app glwebtest) and the display test on Mesa share. It does not import testing, because the
// page app links it.
package resourcetest

import (
	"fmt"

	"github.com/rm4n0s/glutter/internal/gpu/explicit"
	"github.com/rm4n0s/glutter/internal/gpu/gles"
)

// Result is what Run saw.
//
// Flutter: no counterpart
type Result struct {
	// Made is how many resources were made; Multisampled the formats that have 4 samples.
	Made         int      `json:"made"`
	Multisampled []string `json:"multisampled"`
	// Failed are the resources that could not be made, and GLErrors what getError said after a call.
	Failed   []string `json:"failed"`
	GLErrors []string `json:"glErrors"`
}

// Expected is how many resources Run makes on a device without failures, plus one for each format that
// has 4 samples: the 10 formats in four kinds but 3D depth (38), 8 buffers and a sampler.
//
// Flutter: no counterpart
const Expected = 38 + 8 + 1

// Run makes a texture of every format and kind (two levels where the format allows), writes every
// layer of level 0 and a layer of level 1, makes a multisampled texture of every format that is drawn
// into, a buffer of every usage that WebGL 2 has, writes into each, and a sampler; it destroys each,
// closes the device, and asks getError after every call.
//
// Flutter: no counterpart
func Run(d *gles.GPUDevice) Result {
	var res Result
	check := func(what string) {
		if e := d.GLError(); e != 0 {
			res.GLErrors = append(res.GLErrors, fmt.Sprintf("%s: GL error 0x%x", what, e))
		}
	}
	check("NewGPUDevice")
	formats := []struct {
		name string
		f    explicit.TextureFormat
	}{
		{"RGBA8Unorm", explicit.TextureFormatRGBA8Unorm}, {"BGRA8Unorm", explicit.TextureFormatBGRA8Unorm},
		{"R8Unorm", explicit.TextureFormatR8Unorm}, {"RGBA16Float", explicit.TextureFormatRGBA16Float},
		{"RGBA32Float", explicit.TextureFormatRGBA32Float}, {"R32Float", explicit.TextureFormatR32Float},
		{"R32Uint", explicit.TextureFormatR32Uint}, {"RG32Uint", explicit.TextureFormatRG32Uint},
		{"Depth32Float", explicit.TextureFormatDepth32Float}, {"Depth24PlusStencil8", explicit.TextureFormatDepth24PlusStencil8},
	}
	kinds := []struct {
		name   string
		k      explicit.TextureKind
		layers int
	}{
		{"2D", explicit.TextureKind2D, 1}, {"2D array", explicit.TextureKind2DArray, 3},
		{"cube", explicit.TextureKindCube, 6}, {"3D", explicit.TextureKind3D, 4},
	}
	for _, f := range formats {
		usage := f.f.AllowedUsage() &^ explicit.TextureStorage
		for _, k := range kinds {
			u := usage
			if k.k == explicit.TextureKind3D {
				if f.f.IsDepthStencil() {
					continue // a 3D texture has no depth format
				}
				u &^= explicit.TextureRenderTarget // nor is it drawn into
			}
			levels := 2
			if f.f.IsDepthStencil() {
				levels = 1
			}
			what := f.name + " " + k.name
			tex, err := d.NewTexture(explicit.TextureDesc{Width: 8, Height: 8, Kind: k.k, DepthOrLayers: k.layers, Format: f.f, MipLevels: levels, Usage: u})
			if err != nil {
				res.Failed = append(res.Failed, what+": "+err.Error())
				continue
			}
			res.Made++
			check("NewTexture " + what)
			if f.f.CanBeWritten() {
				bpp := f.f.BytesPerPixel()
				data := make([]byte, 8*8*k.layers*bpp)
				for i := range data {
					data[i] = byte(i)
				}
				d.WriteTextureRegion(tex, explicit.TextureRegion{Size: [3]int{8, 8, k.layers}}, data, 8*bpp, 8)
				check("WriteTextureRegion " + what)
				d.WriteTextureRegion(tex, explicit.TextureRegion{Level: 1, Size: [3]int{4, 4, 1}}, data, 4*bpp, 4)
				check("WriteTextureRegion level 1 of " + what)
				if k.k != explicit.TextureKind3D {
					d.WriteTextureRegion(tex.Layer(1, k.layers-1), explicit.TextureRegion{Size: [3]int{4, 4, 1}}, data, 4*bpp, 4)
					check("WriteTextureRegion of the last layer of level 1 of " + what)
				}
			}
			tex.Destroy()
			check("Destroy " + what)
		}
		if usage&explicit.TextureRenderTarget == 0 {
			continue
		}
		ms, err := d.NewTexture(explicit.TextureDesc{Width: 8, Height: 8, Format: f.f, SampleCount: 4, Usage: explicit.TextureRenderTarget})
		check("NewTexture " + f.name + " with 4 samples")
		if err == nil {
			res.Made++
			res.Multisampled = append(res.Multisampled, f.name)
			ms.Destroy()
		}
	}
	for _, u := range []struct {
		name  string
		usage explicit.BufferUsage
	}{
		{"vertex", explicit.BufferVertex}, {"index", explicit.BufferIndex}, {"uniform", explicit.BufferUniform},
		{"index and vertex", explicit.BufferIndex | explicit.BufferVertex},
		{"index and uniform", explicit.BufferIndex | explicit.BufferUniform},
		{"read-back", explicit.BufferCopySource | explicit.BufferCopyDestination},
		{"copy source", explicit.BufferCopySource}, {"vertex and copy destination", explicit.BufferVertex | explicit.BufferCopyDestination},
	} {
		b, err := d.NewBuffer(256, u.usage)
		if err != nil {
			res.Failed = append(res.Failed, "buffer "+u.name+": "+err.Error())
			continue
		}
		res.Made++
		check("NewBuffer " + u.name)
		d.WriteBuffer(b, 16, make([]byte, 64))
		check("WriteBuffer " + u.name)
		b.Destroy()
		check("Destroy buffer " + u.name)
	}
	s, err := d.NewSampler(explicit.SamplerDesc{
		MinFilter: explicit.FilterLinear, MagFilter: explicit.FilterLinear, MipmapFilter: explicit.FilterLinear,
		AddressU: explicit.AddressRepeat, AddressV: explicit.AddressMirror,
	})
	if err != nil {
		res.Failed = append(res.Failed, "sampler: "+err.Error())
	} else {
		res.Made++
		check("NewSampler")
		s.Destroy()
	}
	if err := d.Close(); err != nil {
		res.Failed = append(res.Failed, "Close: "+err.Error())
	}
	check("Close")
	return res
}
