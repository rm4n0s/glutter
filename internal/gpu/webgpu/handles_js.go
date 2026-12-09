//go:build js && wasm

package webgpu

import (
	"encoding/binary"
	"runtime"
	"sync"
	"syscall/js"
)

// The command stream of a render pass. A call from wasm into JavaScript costs more than the call it makes: syscall/js
// turns each argument into a JavaScript value and decodes the name of the method from UTF-8, and the call crosses
// between the two. A draw of the 3D view is five such calls (pipeline, bind groups, vertex and index buffers, draw), so a
// pass writes its commands as numbers into a byte slice instead, and End hands the slice to the helper's end, which
// makes the calls in JavaScript in one loop (script_js.go). The objects that the commands name are numbers too: their
// handles in the helper's table, given when an object is first named and freed when it is destroyed or when the
// garbage collector takes its Go value.

// The operations of the stream, as the helper's run reads them; each is followed by its words.
const (
	opSetPipeline         = 1  // pipeline
	opSetBindGroup        = 2  // group, bind group, count, offsets...
	opSetVertexBuffer     = 3  // slot, buffer, offset
	opSetIndexBuffer      = 4  // buffer, 1 for uint32, offset
	opSetScissor          = 5  // x, y, width, height
	opSetStencilReference = 6  // reference
	opDraw                = 7  // vertices, instances, first vertex, first instance
	opDrawIndexed         = 8  // indices, instances, first index, base vertex (signed), first instance
	opDrawIndirect        = 9  // buffer, offset
	opDrawIndexedIndirect = 10 // buffer, offset
)

// objHandle is the handle of an object in the helper's table: 0 until the object is first named.
type objHandle struct {
	id      uint32
	cleanup runtime.Cleanup
}

// handles is what the provider keeps of the table: the handles whose objects the garbage collector took, which the
// next frame frees (a cleanup runs on a goroutine of its own, and the stream of an open pass may still name them).
type handles struct {
	mu   sync.Mutex
	dead []any
}

// die is the cleanup of an object: its handle is freed at the next frame.
func (h *handles) die(id uint32) {
	h.mu.Lock()
	h.dead = append(h.dead, id)
	h.mu.Unlock()
}

// freeDead frees the handles of the objects that the garbage collector took. It is called when no pass is open.
func (p *Provider) freeDead() {
	p.handles.mu.Lock()
	dead := p.handles.dead
	p.handles.dead = nil
	p.handles.mu.Unlock()
	if len(dead) > 0 {
		p.fn.unreg.Invoke(dead...)
	}
}

// handleOf returns the handle of v, the JavaScript object of owner, and gives it one when it has none; the handle is
// freed when the garbage collector takes owner, unless release frees it first.
func handleOf[T any](p *Provider, owner *T, h *objHandle, v js.Value) uint32 {
	if h.id != 0 {
		return h.id
	}
	id := uint32(p.helper.Call("reg", v).Int())
	h.id = id
	dead := &p.handles
	h.cleanup = runtime.AddCleanup(owner, func(id uint32) { dead.die(id) }, id)
	return id
}

// release frees the handle of an object that was destroyed. It is called when no pass is open (Destroy goes through
// retire).
func (p *Provider) release(h *objHandle) {
	if h.id == 0 {
		return
	}
	h.cleanup.Stop()
	p.helper.Call("unreg", h.id)
	h.id = 0
}

// helperFuncs are the helper's functions that a frame calls (script_js.go).
type helperFuncs struct {
	obj, begin, drop, beginPass, passDesc, beginPassD, beginPassC, end, submit, done, unreg js.Value
}

func helperFuncsOf(h js.Value) helperFuncs {
	return helperFuncs{obj: h.Get("obj"), begin: h.Get("begin"), drop: h.Get("drop"), beginPass: h.Get("beginPass"), passDesc: h.Get("passDesc"),
		beginPassD: h.Get("beginPassD"), beginPassC: h.Get("beginPassC"), end: h.Get("end"), submit: h.Get("submit"), done: h.Get("done"), unreg: h.Get("unreg")}
}

// put adds words to the command stream of the pass being recorded.
func (d *Device) put(words ...uint32) {
	for _, w := range words {
		d.cmds = binary.LittleEndian.AppendUint32(d.cmds, w)
	}
}

// flushAndEnd hands the command stream to the helper, which makes the calls, ends the pass and frees its handle.
func (d *Device) flushAndEnd(pass uint32) {
	n := len(d.cmds)
	if n > d.cmdLen {
		size := max(n, 2*d.cmdLen, 16<<10)
		d.cmdBuf = js.Global().Get("Uint8Array").New(size)
		d.cmdLen = size
		d.p.helper.Call("commands", d.cmdBuf.Get("buffer"))
	}
	if n > 0 {
		js.CopyBytesToJS(d.cmdBuf, d.cmds)
	}
	d.p.fn.end.Invoke(pass, n/4)
	d.cmds = d.cmds[:0]
}
