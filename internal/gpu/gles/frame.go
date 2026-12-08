package gles

import (
	"image"

	"github.com/rm4n0s/glutter/ui"
)

// The frame is what a draw list becomes before any GL call is made: the data of
// each pipeline's instances or vertices, and the draw calls that use them, in
// order. Building it first lets the renderer fail on an unsupported feature
// before it draws anything, and upload each pipeline's data once.

// pipeline is one of the shader programs that draw a kind of primitive.
type pipeline int

const (
	pipeShape    pipeline = iota // analytic shapes: instanced quads (shaders/shape.*)
	pipeMask                     // coverage atlas tiles: instanced quads (shaders/mask.*)
	pipeImage                    // image rectangles: instanced quads (shaders/image.*)
	pipeVertices                 // triangles from vertices (shaders/vertices.*)
	pipeLayer                    // a layer composited into its parent (shaders/layer.*)
	numPipelines
)

// The size of an item of each pipeline in floats: an instance, or for the vertices
// pipeline one vertex (x, y, then r, g, b, a not premultiplied, then s, t).
var itemFloats = [numPipelines]int{pipeShape: 48, pipeMask: 16, pipeImage: 32, pipeVertices: 8, pipeLayer: 12}

// program is the name of the shader program of each pipeline.
var programNames = [numPipelines]string{pipeShape: "shape", pipeMask: "mask", pipeImage: "image", pipeVertices: "vertices", pipeLayer: "layer"}

// callOp is what a draw call does.
type callOp int

const (
	opDraw       callOp = iota // draws items of its pipeline
	opBeginLayer               // starts drawing into a new layer, see drawCall.rect
	opComposite                // ends the innermost layer and draws it into its parent, as one item of pipeLayer
	opDrawCached               // draws the pixels of a retained layer that the raster cache holds, as one item of pipeLayer
)

// callKey is everything that two draws must share to be one draw call: the
// pipeline and its fixed-function and texture state.
type callKey struct {
	pipe    pipeline
	blend   blendFunc
	scissor [4]int // x, y, width, height from the top left of the surface
	// tex is the texture on unit 0: an atlas page or an image; nil when the
	// pipeline needs none.
	tex *Texture
	// clip is the coverage mask on unit 1, or nil.
	clip *clipMask
	// spec is the paint's shader, color filter and blend; never nil for a draw.
	spec *paintSpec
	// eff is what a layer does besides compositing, for opBeginLayer and opComposite.
	eff *effect
	// cache is the entry of the raster cache that opDrawCached draws, and keep says that
	// the layer that opComposite draws is kept in the cache.
	cache *layerEntry
	keep  *layerKeep
	// seq is not 0 for a call that must not be merged with any other.
	seq int
	op  callOp
	// The vertices pipeline's uniforms.
	paint     [4]float32 // premultiplied
	mode      int32      // blend index of the paint with the vertex colors
	hasColors bool
	atTexture bool // the shader is evaluated at the texture coordinates
	clipRect  [4]float32
}

// drawCall is a run of items drawn with one state.
type drawCall struct {
	callKey
	first, count int // the items, in the pipeline's data
	// rect is the pixels of the surface that a layer covers, for opBeginLayer and
	// opComposite, and that the items of an opDraw cover (frame.add).
	rect image.Rectangle
}

// frame is the instances, vertices and draw calls of one frame. keepOrder is RendererOpts.KeepOrder.
type frame struct {
	data      [numPipelines][]float32
	calls     []drawCall
	keepOrder bool
}

// items returns the number of items of the pipeline.
func (f *frame) items(p pipeline) int { return len(f.data[p]) / itemFloats[p] }

// maxLookBack is how many draw calls an item may pass to join one of the same state.
const maxLookBack = 6

// add appends count items, whose floats are given, which cover the pixels covers. They join the last draw call of the same
// state that they can: an item may be drawn before the calls after it, as long as it overlaps none of them, so that a list whose
// rows have a picture and a text is two draw calls, not two for each row. A call costs gles the pointers of its attributes
// (there is no base instance in GLES 3.0 or WebGL 2), which in WebAssembly are calls into JavaScript. This is the explicit
// renderer's addItems (step 77.2).
func (f *frame) add(key callKey, floats []float32, count int, covers image.Rectangle) {
	first := f.items(key.pipe)
	f.data[key.pipe] = append(f.data[key.pipe], floats...)
	sc := image.Rect(key.scissor[0], key.scissor[1], key.scissor[0]+key.scissor[2], key.scissor[1]+key.scissor[3])
	covers = covers.Inset(-1).Intersect(sc)
	if key.seq == 0 && key.op == opDraw {
		far := maxLookBack
		if f.keepOrder {
			far = 1
		}
		for i := len(f.calls) - 1; i >= 0 && i >= len(f.calls)-far; i-- {
			c := &f.calls[i]
			if c.op != opDraw || c.seq != 0 {
				break
			}
			// The items of a call are side by side in the data of its pipeline.
			if c.pipe == key.pipe && c.first+c.count == first && c.callKey == key {
				c.count += count
				c.rect = c.rect.Union(covers)
				return
			}
			if c.rect.Overlaps(covers) {
				break
			}
		}
	}
	f.calls = append(f.calls, drawCall{callKey: key, first: first, count: count, rect: covers})
}

// callsOf counts the draw calls of a pipeline.
func (f *frame) callsOf(p pipeline) int {
	n := 0
	for _, c := range f.calls {
		if c.pipe == p && c.op != opBeginLayer {
			n++
		}
	}
	return n
}

// beginLayer adds the start of a layer covering the pixels of rect.
func (f *frame) beginLayer(rect image.Rectangle, eff *effect) {
	f.calls = append(f.calls, drawCall{callKey: callKey{op: opBeginLayer, eff: eff}, rect: rect})
}

// layerKeep says that a layer's pixels are kept in the raster cache for the layer
// under the key.
type layerKeep struct {
	layer ui.Layer
	key   layerKey
}

// drawCached adds the drawing of a cached layer's pixels as one instance of the layer
// pipeline.
func (f *frame) drawCached(key callKey, floats []float32) {
	key.pipe, key.op = pipeLayer, opDrawCached
	first := f.items(pipeLayer)
	f.calls = append(f.calls, drawCall{callKey: key, first: first, count: 1, rect: key.cache.Rect})
	f.data[pipeLayer] = append(f.data[pipeLayer], floats...)
}

// composite adds the end of the innermost layer, which covered rect, and its
// drawing into the parent as one instance of the layer pipeline.
func (f *frame) composite(key callKey, floats []float32, rect image.Rectangle) {
	key.pipe, key.op = pipeLayer, opComposite
	first := f.items(pipeLayer)
	f.calls = append(f.calls, drawCall{callKey: key, first: first, count: 1, rect: rect})
	f.data[pipeLayer] = append(f.data[pipeLayer], floats...)
}
