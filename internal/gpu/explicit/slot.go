package explicit

import (
	"encoding/binary"
	"math"
	"time"
)

// minDynamicBuffer is the size a frame's instance and uniform buffers start with.
const minDynamicBuffer = 64 << 10

// frameUniformSize is the size of the Frame uniform of the shaders: the size of the target and
// its origin, four floats. A Draw uniform is the clip mask's rectangle, four floats, and for
// the vertices pipeline also the paint, the clip and the blend, sixteen.
const (
	frameUniformSize = 16
	// paintUniformSize is the size of the Paint uniform of the shaders (paint.wgsl.inc), 55
	// float4s, and maxUniformWindow the most that a binding reads past the start of its entry.
	paintUniformSize = 55 * 16
	maxUniformWindow = 1024
)

// shrinkWindow is the number of frames over which the renderer watches the most that its buffers held: a buffer
// that is four times larger than that, and larger than minDynamicBuffer, is given back for one of twice the most,
// so that a quiet app does not keep the memory of its largest frame for good (step 72.6).
const shrinkWindow = 120

// shrunk returns the capacity that a buffer of capacity bytes that held at most peak bytes in the last window
// gets, which is capacity when the buffer is not too large.
func shrunk(capacity, peak int) int {
	target := max(2*peak, minDynamicBuffer)
	if capacity < 2*target {
		return capacity
	}
	return target
}

// frameSlot is the dynamic buffers of one frame in flight: the instance data of the frame's
// shapes, and the ring of uniforms addressed with dynamic offsets (SPEC §9.3 "Frames").
// The buffers grow when a frame needs more, and shrink when the frames of a window
// (shrinkWindow) needed much less.
type frameSlot struct {
	instances Buffer
	instCap   int

	uniforms Buffer
	uniCap   int
	// ring is the uniform data of the frame being built; each entry starts at a multiple of
	// the device's offset alignment.
	ring []byte
	// stage holds the bytes of the instances while they are written to the buffer.
	stage []byte

	// frames is the number of frames of the window so far, and peakInst and peakUni the most
	// bytes of instances and of uniforms that one of them needed.
	frames            int
	peakInst, peakUni int
	// wantInst and wantUni are the sizes of the buffers that replace those that shrink gave back,
	// for the next ensure.
	wantInst, wantUni int
}

// shrink gives back the memory of the slot that the frames of the last window did not need,
// at the end of the window. inst and uni are what the frame being uploaded needs.
func (s *frameSlot) shrink(inst, uni int) {
	s.frames++
	s.peakInst, s.peakUni = max(s.peakInst, inst), max(s.peakUni, uni)
	if s.frames < shrinkWindow {
		return
	}
	if n := shrunk(s.instCap, s.peakInst); n < s.instCap {
		s.instances.Destroy() // the GPU finishes the frames that use it first
		s.instances, s.instCap, s.wantInst = nil, 0, n
	}
	if n := shrunk(s.uniCap, s.peakUni); n < s.uniCap {
		s.uniforms.Destroy()
		s.uniforms, s.uniCap, s.wantUni = nil, 0, n
	}
	if n := shrunk(cap(s.stage), s.peakInst); n < cap(s.stage) {
		s.stage = nil
	}
	if n := shrunk(cap(s.ring), s.peakUni); n < cap(s.ring) {
		s.ring = append(make([]byte, 0, n), s.ring...)
	}
	s.frames, s.peakInst, s.peakUni = 0, 0, 0
}

// ensure makes the buffer big enough for need bytes, replacing it (the GPU finishes the
// frames that use the old one first).
func (r *Renderer) ensure(b *Buffer, capacity *int, need int, usage BufferUsage) error {
	if *b != nil && *capacity >= need {
		return nil
	}
	n := max(need, minDynamicBuffer, 2**capacity)
	if *b != nil {
		(*b).Destroy()
		*b, *capacity = nil, 0
	}
	nb, err := r.dev.NewBuffer(n, usage)
	if err != nil {
		return err
	}
	*b, *capacity = nb, n
	return nil
}

// push adds a uniform to the ring and returns its dynamic offset.
func (s *frameSlot) push(align int, data []byte) uint32 {
	for len(s.ring)%align != 0 {
		s.ring = append(s.ring, 0)
	}
	off := len(s.ring)
	s.ring = append(s.ring, data...)
	return uint32(off)
}

// frameUniform encodes the Frame uniform of a target of w x h pixels whose top left corner
// is the pixel (ox, oy) of the surface.
func frameUniform(w, h, ox, oy int) []byte {
	return floatBytes([]float32{float32(w), float32(h), float32(ox), float32(oy)})
}

// upload writes the frame's primitive data into the slot's instance buffer, one pipeline's
// data after the other, and the ring into its uniform buffer. It returns where the data of each
// pipeline starts in the buffer, in bytes.
func (r *Renderer) upload(s *frameSlot, data *[numPipes][]float32) (base [numPipes]int, err error) {
	total := 0
	for p := range data {
		base[p] = total
		total += 4 * len(data[p])
	}
	uni := 0
	if len(s.ring) > 0 {
		uni = len(s.ring) + maxUniformWindow
	}
	s.shrink(total, uni)
	// The bytes are staged in a buffer the slot keeps, so that a frame allocates none for them;
	// the device copies what WriteBuffer is given.
	if cap(s.stage) < total {
		s.stage = make([]byte, total, total+total/4)
	}
	all := s.stage[:total]
	for p := range data {
		putFloats(all[base[p]:], data[p])
	}
	if len(all) > 0 {
		if err := r.ensure(&s.instances, &s.instCap, max(len(all), s.wantInst), BufferVertex); err != nil {
			return base, err
		}
		s.wantInst = 0
		r.dev.WriteBuffer(s.instances, 0, all)
	}
	if len(s.ring) > 0 {
		// The last window of the ring must fit the buffer: a binding is at most
		// maxUniformWindow bytes at the dynamic offset.
		if err := r.ensure(&s.uniforms, &s.uniCap, max(uni, s.wantUni), BufferUniform); err != nil {
			return base, err
		}
		s.wantUni = 0
		r.dev.WriteBuffer(s.uniforms, 0, s.ring)
	}
	return base, nil
}

// destroy releases the slot's buffers.
func (s *frameSlot) destroy() {
	if s.instances != nil {
		s.instances.Destroy()
	}
	if s.uniforms != nil {
		s.uniforms.Destroy()
	}
	*s = frameSlot{}
}

// putFloats encodes floats as the little-endian bytes the shaders read, into b, which holds
// 4*len(f) bytes at least.
func putFloats(b []byte, f []float32) {
	for i, v := range f {
		binary.LittleEndian.PutUint32(b[4*i:], math.Float32bits(v))
	}
}

// floatBytes encodes floats as the little-endian bytes the shaders read.
func floatBytes(f []float32) []byte {
	b := make([]byte, 4*len(f))
	putFloats(b, f)
	return b
}

// IdleGiveBack is how long after its last frame a renderer gives back the memory that its frames needed
// (Renderer.GiveBackIfIdle, step 73.6).
//
// Flutter: no counterpart
const IdleGiveBack = 3 * time.Second

// GiveBackIfIdle gives back what the frames of a renderer that has stopped drawing needed, when its last frame is
// IdleGiveBack old or older, and returns 0; before that it gives back nothing and returns how long is left, so that
// the caller asks again then. It gives back the buffers of the frames in flight with their staging bytes and uniform
// rings, the frame builder's arrays, the windows' scroll textures and the free textures of layers, and has the device
// release what it kept for the GPU (Reclaimer); the next frame takes them again. It keeps what the next frame needs
// as it is, or has limits of its own: the pipelines, the windows' swapchains and their textures of the last frame
// (a frame that changes little draws only that part), the atlases of masks and images (gpu.IdleFrames) and the
// texture of the shader's blends. A renderer that has drawn no frame, or has given back since its last frame,
// does nothing and returns 0. Only the goroutine that draws calls it.
//
// Flutter: no counterpart
func (r *Renderer) GiveBackIfIdle() time.Duration {
	if r.closed || r.dev == nil || r.lastDraw.IsZero() || r.givenBack {
		return 0
	}
	if left := IdleGiveBack - r.now().Sub(r.lastDraw); left > 0 {
		return left
	}
	r.givenBack = true
	for i := range r.slots {
		r.slots[i].destroy() // the device keeps a buffer until the GPU is done with the frames that use it
	}
	r.builder.giveBack()
	for _, w := range r.windows {
		if w.scratch != nil {
			w.scratch.Destroy()
			w.scratch = nil
		}
		w.sinceScroll = 0
	}
	for _, p := range r.layerPool {
		p.tex.Destroy()
	}
	r.layerPool = nil
	if rc, ok := r.dev.(Reclaimer); ok {
		if err := rc.Reclaim(); err != nil {
			r.logInfo("releasing what the GPU kept after the frames failed", "err", err)
		}
	}
	return 0
}

// Reclaimer is implemented by a Device that keeps what was destroyed until the GPU is done with the frames that may
// use it, and releases it when a later frame starts (Vulkan's and Direct3D 12's): Reclaim releases what the frames
// that the GPU has finished held, with no frame. A renderer that gave back its buffers calls it (GiveBackIfIdle),
// seconds after its last frame, when the GPU is done.
//
// Flutter: no counterpart
type Reclaimer interface {
	// Reclaim releases what was destroyed while frames that are now finished were in flight. It waits for the
	// frames in flight to finish, and does nothing while a frame is being recorded.
	Reclaim() error
}
