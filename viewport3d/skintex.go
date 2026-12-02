package viewport3d

import (
	"encoding/binary"
	"log/slog"
	"math"

	"github.com/rm4n0s/glutter/gpu"
)

// The skins and the morph targets on a device without storage buffers (WebGL 2; SPEC §27.13, step 67.9): the joint matrices,
// the morph weights and a mesh's morph deltas are RGBA32Float textures of skinTexWidth texels a row, which pbr_tex.wgsl and
// shadow_tex.wgsl read with textureLoad (skin_texture.wgsl.inc). The element i of an array is the texel (i mod skinTexWidth,
// i / skinTexWidth); a joint matrix is four texels (its columns, the bytes of the storage buffer), a morph weight is one texel
// (the weight in x), a morph delta one texel (as in the storage buffer).

const (
	skinTexWidth = 1024
	// skinTexRow is the size of a row of a skin texture in bytes.
	skinTexRow = skinTexWidth * 16
)

// skinTextures says whether the renderer keeps the skins and the morph targets in textures: on a device without storage
// buffers, or when a test asks for it (forceSkinTextures).
func (r *Renderer) skinTextures() bool { return !r.storage || r.forceSkinTextures }

// skinRows is the number of rows of a skin texture that hold texels elements.
func skinRows(texels int) int { return max(1, (texels+skinTexWidth-1)/skinTexWidth) }

// texelRows writes the numbers as little-endian bytes into the scratch, padded with zeros to rows whole rows of a skin texture,
// growing the scratch only when it is too small, and returns them.
func texelRows(scratch *[]byte, src []float32, rows int) []byte {
	need := rows * skinTexRow
	if cap(*scratch) < need {
		*scratch = make([]byte, need, need*2)
	}
	b := (*scratch)[:need]
	for i, v := range src {
		binary.LittleEndian.PutUint32(b[4*i:], math.Float32bits(v))
	}
	clear(b[4*len(src):])
	return b
}

// newSkinTexture makes a skin texture of rows rows.
func (r *Renderer) newSkinTexture(label string, rows int) (*gpu.Texture, error) {
	return r.dev.NewTexture(gpu.TextureDesc{Label: label, Size: gpu.Extent3D{Width: skinTexWidth, Height: rows, DepthOrArrayLayers: 1},
		Format: gpu.TextureFormatRGBA32Float, Usage: gpu.TextureUsageTextureBinding})
}

// writeSkinTexture writes the first rows rows of a skin texture.
func (r *Renderer) writeSkinTexture(t *gpu.Texture, data []byte, rows int) {
	r.dev.Queue().WriteTexture(gpu.TextureCopy{Texture: t}, data, gpu.DataLayout{BytesPerRow: skinTexRow},
		gpu.Extent3D{Width: skinTexWidth, Height: rows, DepthOrArrayLayers: 1})
}

// uploadSkinTexture makes a skin texture of the bytes of the texels (16 for each) and writes them, padded to whole rows: the morph
// deltas of a mesh, once, and the zero deltas.
func (r *Renderer) uploadSkinTexture(label string, texels []byte) (*gpu.Texture, error) {
	rows := skinRows(len(texels) / 16)
	t, err := r.newSkinTexture(label, rows)
	if err != nil {
		return nil, err
	}
	data := make([]byte, rows*skinTexRow)
	copy(data, texels)
	r.writeSkinTexture(t, data, rows)
	return t, nil
}

// ensureSkinTexture makes the texture of the frame's joint matrices or morph weights big enough for the texels of src (4 numbers
// each), as ensureStorage makes the buffers: twice what is needed when it grows, which makes the frame's group again; and writes
// the rows that hold them. It returns false when the texture could not be made.
func (r *Renderer) ensureSkinTexture(t **gpu.Texture, have *int, src []float32, scratch *[]byte, label string) bool {
	rows := skinRows(len(src) / 4)
	if *t == nil || *have < rows {
		if *t != nil {
			r.later(*t)
			*t = nil
			r.dropPBRGroup()
		}
		c := min(2*rows, max(r.dev.Limits().MaxTextureDimension2D, rows))
		nt, err := r.newSkinTexture(label, c)
		if err != nil {
			slog.Error("viewport3d: a texture could not be made", "err", err, "what", label)
			return false
		}
		*t, *have = nt, c
	}
	if len(src) > 0 {
		r.writeSkinTexture(*t, texelRows(scratch, src, rows), rows)
	}
	return true
}

// ensureSkinTextures is ensureStorage for a device without storage buffers: the frame's joint matrices and morph weights in their
// textures. A weight takes a texel of its own, in x.
func (r *Renderer) ensureSkinTextures() bool {
	p := &r.pbr
	p.wt = p.wt[:0]
	for _, w := range p.wf {
		p.wt = append(p.wt, w, 0, 0, 0)
	}
	return r.ensureSkinTexture(&p.jointTex, &p.jointRows, p.jf, &p.jb, "viewport3d joint matrices") &&
		r.ensureSkinTexture(&p.weightTex, &p.weightRows, p.wt, &p.wb, "viewport3d morph weights")
}

// skinEntry is the entry of a group for the frame's joint matrices or morph weights, or a mesh's morph deltas: the texture when
// the renderer keeps them in textures, the buffer otherwise.
func skinEntry(binding int, b *gpu.Buffer, t *gpu.Texture) gpu.BindGroupEntry {
	if t != nil {
		return gpu.BindGroupEntry{Binding: binding, TextureView: t.View()}
	}
	return gpu.BindGroupEntry{Binding: binding, Buffer: b}
}
