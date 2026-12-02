package webgpu

import "github.com/rm4n0s/glutter/internal/gpu/explicit"

// The cache of bind groups. explicit.Device makes a bind group for one frame (Vulkan resets its descriptor pool with
// the frame), so package gpu and the renderer make the groups they bind again in every frame. A GPUBindGroup is an
// object that lasts, and making one from wasm costs a call into the browser with a descriptor built property by
// property: in a game it was the biggest part of a frame (29% of the main thread, examples/game3d in Chromium). The
// device keeps the groups it made, by the pipeline, the group and the entries, and gives the same GPUBindGroup when
// they come again. A group that no frame asked for in keepFrames frames is forgotten.

// maxCachedBindings is the most entries of a group that is kept; a bigger group is made each time. A PBR material of
// viewport3d has 11.
const maxCachedBindings = 16

// sweepEvery is how many frames go by between two looks for groups that were not used, and keepFrames how many frames
// a group is kept without a use.
const (
	sweepEvery = 60
	keepFrames = 180
)

// cachedBinding is an entry of a group, as the key of the cache: its resource by identity (a texture keeps its view for
// its life, and the swapchain gives a new texture in each frame; a buffer, a texture and a sampler are of different
// types, so one field holds any of them).
type cachedBinding struct {
	res                   any
	binding, offset, size int
}

// groupCacheKey names a group: the pipeline (render or compute) whose layout it is made for, the group's number and
// its entries in order.
type groupCacheKey struct {
	owner    any
	group, n int
	b        [maxCachedBindings]cachedBinding
}

// makeGroupKey returns the key of a group; ok is false when the group has more entries than are kept.
func makeGroupKey(owner any, group int, entries []explicit.Binding) (k groupCacheKey, ok bool) {
	if len(entries) > maxCachedBindings {
		return k, false
	}
	k.owner, k.group, k.n = owner, group, len(entries)
	for i, e := range entries {
		c := cachedBinding{binding: e.Binding, offset: e.Offset, size: e.Size}
		switch {
		case e.Buffer != nil:
			c.res = e.Buffer
		case e.Texture != nil:
			c.res = e.Texture
		case e.Sampler != nil:
			c.res = e.Sampler
		}
		k.b[i] = c
	}
	return k, true
}

// groupCache keeps values by key, and forgets those not used for keepFrames frames.
type groupCache[V any] struct {
	m     map[groupCacheKey]*groupCacheEntry[V]
	frame uint64
}

type groupCacheEntry[V any] struct {
	v    V
	used uint64
}

// get returns the value of the key and marks it used in this frame.
func (c *groupCache[V]) get(k groupCacheKey) (V, bool) {
	if e, ok := c.m[k]; ok {
		e.used = c.frame
		return e.v, true
	}
	var zero V
	return zero, false
}

// put keeps the value of the key.
func (c *groupCache[V]) put(k groupCacheKey, v V) {
	if c.m == nil {
		c.m = map[groupCacheKey]*groupCacheEntry[V]{}
	}
	c.m[k] = &groupCacheEntry[V]{v: v, used: c.frame}
}

// nextFrame counts a frame, and every sweepEvery frames forgets the values not used for keepFrames frames.
func (c *groupCache[V]) nextFrame() {
	c.frame++
	if c.frame%sweepEvery != 0 {
		return
	}
	for k, e := range c.m {
		if c.frame-e.used > keepFrames {
			delete(c.m, k)
		}
	}
}

// forget drops every value: the device was lost or closed.
func (c *groupCache[V]) forget() { clear(c.m) }
