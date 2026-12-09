//go:build js && wasm

package webgpu

import "github.com/rm4n0s/glutter/internal/gpu/explicit"

// The descriptors of render passes that come again. A frame of a 3D view begins its pass with the same attachments as the
// frame before, and the descriptor of a pass crosses into JavaScript as some twenty arguments, each made a value of
// JavaScript (step 73.5): the device keeps the descriptor in the helper's table, by the attachments and what is done with
// them, and begins the pass with its handle. A descriptor that names the swapchain's texture (a new one at each frame) or
// timestamps is not kept; one that names a texture that is destroyed is forgotten, and all are when there are too many.
// A descriptor whose one attachment is the swapchain's texture is kept for the swapchain (step 83.4): the helper puts the
// view of the frame's texture into it as it begins the pass (beginPassC), so that the pass into the canvas of each frame
// crosses into JavaScript once, with the texture.

// maxPassDescs is the most descriptors a device keeps.
const maxPassDescs = 32

// maxKeptColors is the most color attachments of a kept descriptor.
const maxKeptColors = 4

// passColorKey is a color attachment of a kept descriptor.
type passColorKey struct {
	target, resolve *texture
	load, discard   bool
	clear           [4]float64
}

// passKey names a descriptor: its attachments and what is done with them.
type passKey struct {
	n      int
	colors [maxKeptColors]passColorKey
	depth  *texture
	// depthLoad, depthDiscard, stencilLoad and stencilDiscard are the operations of the depth attachment, clearDepth and
	// clearStencil its values.
	depthLoad, depthDiscard, stencilLoad, stencilDiscard bool
	clearDepth                                           float64
	clearStencil                                         uint32
	// canvas is the swapchain of a descriptor whose one color attachment is the swapchain's texture (colors[0].target is
	// then nil).
	canvas *swapchain
}

// makePassKey returns the key of the descriptor of a pass; ok is false when it is not kept.
func makePassKey(desc explicit.PassDesc) (k passKey, ok bool) {
	if len(desc.Color) > maxKeptColors || (desc.Timestamps != nil && (desc.Timestamps.Begin >= 0 || desc.Timestamps.End >= 0)) {
		return k, false
	}
	k.n = len(desc.Color)
	for i, c := range desc.Color {
		t, _ := c.Target.(*texture)
		r, _ := c.Resolve.(*texture)
		if t != nil && t.external && t.sc != nil && len(desc.Color) == 1 && r == nil && desc.Depth == nil {
			k.canvas = t.sc
			k.colors[i] = passColorKey{load: c.Load == explicit.LoadLoad, discard: c.Store == explicit.StoreDiscard, clear: c.Clear}
			return k, true
		}
		if t == nil || t.external || (r != nil && r.external) {
			return k, false
		}
		k.colors[i] = passColorKey{target: t, resolve: r, load: c.Load == explicit.LoadLoad, discard: c.Store == explicit.StoreDiscard, clear: c.Clear}
	}
	if dp := desc.Depth; dp != nil {
		t, _ := dp.Target.(*texture)
		if t == nil || t.external {
			return k, false
		}
		k.depth = t
		k.depthLoad, k.depthDiscard, k.clearDepth = dp.DepthLoad == explicit.LoadLoad, dp.DepthStore == explicit.StoreDiscard, dp.ClearDepth
		k.stencilLoad, k.stencilDiscard, k.clearStencil = dp.StencilLoad == explicit.LoadLoad, dp.StencilStore == explicit.StoreDiscard, dp.ClearStencil
	}
	return k, true
}

// uses says whether the descriptor names the texture.
func (k *passKey) uses(t *texture) bool {
	if k.depth == t {
		return true
	}
	for _, c := range k.colors[:k.n] {
		if c.target == t || c.resolve == t {
			return true
		}
	}
	return false
}

// keepPassDesc keeps the handle of a descriptor; past maxPassDescs the ones kept are freed first.
func (d *Device) keepPassDesc(k passKey, id uint32) {
	if d.passDescs == nil {
		d.passDescs = map[passKey]uint32{}
	}
	if len(d.passDescs) >= maxPassDescs {
		for key, h := range d.passDescs {
			d.p.fn.unreg.Invoke(h)
			delete(d.passDescs, key)
		}
	}
	d.passDescs[k] = id
}

// dropCanvasPassDescs forgets the descriptors of a swapchain that is destroyed.
func (d *Device) dropCanvasPassDescs(s *swapchain) {
	for key, h := range d.passDescs {
		if key.canvas == s {
			d.p.fn.unreg.Invoke(h)
			delete(d.passDescs, key)
		}
	}
}

// dropPassDescs forgets the descriptors that name a texture that is destroyed.
func (d *Device) dropPassDescs(t *texture) {
	for key, h := range d.passDescs {
		if key.uses(t) {
			d.p.fn.unreg.Invoke(h)
			delete(d.passDescs, key)
		}
	}
}
