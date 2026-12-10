//go:build js && wasm

package webgpu

import (
	"context"
	"log/slog"
	"sync"
	"syscall/js"
	"time"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/glutter/internal/gpu"
	"github.com/rm4n0s/glutter/internal/gpu/explicit"
)

// Provider hands out the devices of the browser's WebGPU to the renderer. Start makes it and asks
// for the first device without waiting (Acquire also waits for it); a device that is lost is replaced
// by one asked for without waiting.
//
// Flutter: no counterpart
type Provider struct {
	o      Options
	log    *slog.Logger
	helper js.Value
	// fn are the helper's functions that a frame calls, called with Invoke: Call decodes the name of the method at each call.
	fn    helperFuncs
	funcs []js.Func
	sup   *supply
	codes js.Value // the WGSL of every shader, by name
	// handles are the handles of the helper's table that wait to be freed (handles_js.go).
	handles handles

	mu      sync.Mutex
	devices map[int]*Device
	nextID  int
	reads   map[int]*readJob
	// completions are the OnComplete functions that wait for the queue.
	completions map[int]*completion
	handle      gpu.SurfaceHandle // the window the last device was opened for
	// delivered is closed over by Acquire to hear that the first request is answered.
	delivered func()
	job       int
	// expiry ends the first request when the browser takes too long (startFirst); answeredOnce is set
	// by the first answer, and opened by the first device that Open gives.
	expiry       *time.Timer
	answeredOnce bool
	opened       bool
	// validations are the errors the browser reported for calls that no error scope caught.
	validations []string
}

// defaultTimeout is how long the first request may take when Options.Timeout is zero.
const defaultTimeout = 20 * time.Second

// acquired is what a request for a device gives: the browser's objects.
type acquired struct {
	adapter, device, modules js.Value
	description              string
	fallback                 bool
	float32Filterable        bool
	// timestampQuery and indirectFirstInstance are the features of those names, when the adapter has them.
	timestampQuery, indirectFirstInstance bool
}

// Start makes the Provider and asks the browser for an adapter and a device, compiling every shader
// of the renderer on it, without waiting for them (step 83.3): the engine starts the framework and
// builds the first frame while the browser answers, and Open says GPUDevicePending until the device is
// there, when Options.OnDeviceReady is called. Why there is no device comes from Open: WebGPUUnavailable
// (no navigator.gpu, or no adapter), WebGPUDeviceFailed (the adapter gave no device, or the browser did
// not answer within Options.Timeout), ShaderModuleInvalid (the browser rejected a WGSL module, with its
// messages) and WebGPUSoftwareAdapter (the first device's adapter draws on the CPU and
// Options.AllowSoftware is false; the device is destroyed).
//
// Flutter: no counterpart
func Start(o Options) *Provider {
	p := newProvider(o)
	p.startFirst()
	return p
}

// Acquire is Start, and then waits for the browser's answer: it fails with the errors that Open would
// give, and with WebGPUDeviceFailed when the context ends first. It is for the tests and the apps of
// this package; the engine does not wait (Start), because once the platform has installed its event
// listeners the UI goroutine never waits for a promise (SPEC §23.3).
//
// Flutter: no counterpart
func Acquire(ctx context.Context, o Options) (*Provider, error) {
	p := newProvider(o)
	done := make(chan struct{}, 1)
	p.mu.Lock()
	p.delivered = func() {
		select {
		case done <- struct{}{}:
		default:
		}
	}
	p.mu.Unlock()
	p.startFirst()
	var waitErr error
	select {
	case <-done:
	case <-ctx.Done():
		waitErr = errors.New(TagDeviceFailed, "the WebGPU adapter did not give a device", "reason", "the wait for the adapter and the device ended: "+ctx.Err().Error())
	}
	p.mu.Lock()
	p.delivered = nil
	p.mu.Unlock()
	if waitErr != nil {
		p.Close() // the device that comes later is destroyed
		return nil, waitErr
	}
	state, f := p.sup.peek()
	if state == supplyFailed {
		// The error is made here, in the goroutine that reports it, so that its route starts at
		// the call of the owner.
		switch f.tag {
		case "unavailable":
			return nil, errors.New(TagUnavailable, "this browser has no usable WebGPU", "reason", f.message)
		case "shader":
			return nil, errors.New(TagShaderInvalid, "the browser rejected a WGSL module of Glutter", "messages", f.message)
		}
		return nil, errors.New(TagDeviceFailed, "the WebGPU adapter did not give a device", "reason", f.message)
	}
	if a, ok := p.sup.waiting().(*acquired); ok && !o.AllowSoftware && SoftwareAdapter(a.description, a.fallback) {
		// Before the renderer configures a canvas: auto then goes on to WebGL 2 on the same one.
		p.Close()
		return nil, errors.New(TagSoftwareAdapter, "the WebGPU adapter draws on the CPU (software), which auto does not keep", "adapter", a.description)
	}
	return p, nil
}

// newProvider makes the Provider: the helper script, the callbacks that the browser calls and the WGSL of
// every shader.
func newProvider(o Options) *Provider {
	log := o.Logger
	if log == nil {
		log = slog.Default()
	}
	p := &Provider{o: o, log: log, devices: map[int]*Device{}, reads: map[int]*readJob{}, completions: map[int]*completion{}}
	p.sup = &supply{request: p.request}
	p.helper = js.Global().Get("Function").New(helperScript).Invoke()
	callbacks := js.Global().Get("Object").New()
	callbacks.Set("acquired", p.keep(func(args []js.Value) { p.onAcquired(args[0].Int(), args[1]) }))
	callbacks.Set("failed", p.keep(func(args []js.Value) { p.onFailed(args[0].Int(), args[1].String(), args[2].String()) }))
	callbacks.Set("lost", p.keep(func(args []js.Value) { p.onLost(args[0].Int(), args[1].String(), args[2].String()) }))
	callbacks.Set("uncaptured", p.keep(func(args []js.Value) { p.onUncaptured(args[0].Int(), args[1].String()) }))
	callbacks.Set("mapped", p.keep(func(args []js.Value) { p.onMapped(args[0].Int(), args[1]) }))
	callbacks.Set("mapFailed", p.keep(func(args []js.Value) { p.onMapFailed(args[0].Int(), args[1].String()) }))
	callbacks.Set("workDone", p.keep(func(args []js.Value) { p.onWorkDone(args[0].Int(), "") }))
	callbacks.Set("workFailed", p.keep(func(args []js.Value) { p.onWorkDone(args[0].Int(), args[1].String()) }))
	p.helper.Call("init", callbacks)
	p.fn = helperFuncsOf(p.helper)
	p.codes = js.Global().Get("Object").New()
	for _, s := range explicit.Shaders() {
		p.codes.Set(s.Name, s.WGSL)
	}
	return p
}

// startFirst asks for the first device, and ends the request with a failure when the browser has not
// answered it within Options.Timeout (expire); the answer that comes later is destroyed.
func (p *Provider) startFirst() {
	timeout := p.o.Timeout
	if timeout <= 0 {
		timeout = defaultTimeout
	}
	p.mu.Lock()
	p.expiry = time.AfterFunc(timeout, func() {
		if p.sup.expire(&failure{tag: "device", message: "the browser gave no adapter and device in " + timeout.String()}) {
			p.answered()
		}
	})
	p.mu.Unlock()
	p.sup.start()
}

// DiscardPageDevice destroys the WebGPU device that the page's loader asked for while the program
// downloaded (globalThis.glutterGPU, step 83.3), for a program whose renderer will not be WebGPU (a
// renderer that the app names in its code; the loader asks for none when the page's query names one).
// Start and Acquire take that device instead.
//
// Flutter: no counterpart
func DiscardPageDevice() {
	js.Global().Get("Function").New(helperScript).Invoke().Call("discardEarly")
}

// keep makes a callback for the browser. They are made once, here, and kept for the life of the
// program (SPEC §23.3); each calls fn with the arguments and returns nothing.
func (p *Provider) keep(fn func(args []js.Value)) js.Func {
	f := js.FuncOf(func(_ js.Value, args []js.Value) any {
		fn(args)
		return nil
	})
	p.funcs = append(p.funcs, f)
	return f
}

// post runs fn on the UI goroutine.
func (p *Provider) post(fn func()) {
	if p.o.Post != nil {
		p.o.Post(fn)
		return
	}
	fn()
}

// request asks the browser for a device: the supply calls it. The answer arrives in onAcquired or
// onFailed.
func (p *Provider) request() {
	p.mu.Lock()
	p.job++
	job := p.job
	p.mu.Unlock()
	p.helper.Call("request", p.codes, job)
}

func (p *Provider) onAcquired(_ int, r js.Value) {
	a := &acquired{
		adapter: r.Get("adapter"), device: r.Get("device"), modules: r.Get("modules"),
		description: r.Get("description").String(), fallback: r.Get("fallback").Truthy(),
		float32Filterable: r.Get("float32Filterable").Truthy(),
		timestampQuery:    r.Get("timestampQuery").Truthy(), indirectFirstInstance: r.Get("indirectFirstInstance").Truthy(),
	}
	if !p.sup.deliver(a, nil) {
		// The request had expired, or the provider was closed: nobody will open this device.
		_, _ = tryCall("destroy", func() js.Value { return a.device.Call("destroy") })
		return
	}
	p.answered()
}

func (p *Provider) onFailed(_ int, tag, message string) {
	if p.sup.deliver(nil, &failure{tag: tag, message: message}) {
		p.answered()
	}
}

// answered tells Acquire that its request was answered, or else tells the owner on the UI goroutine
// (Options.OnDeviceReady): the first device that Start asked for, or one asked for after a loss.
func (p *Provider) answered() {
	p.mu.Lock()
	delivered, h, first := p.delivered, p.handle, !p.answeredOnce
	p.answeredOnce = true
	if first && p.expiry != nil {
		p.expiry.Stop()
	}
	p.mu.Unlock()
	if delivered != nil {
		delivered()
		return
	}
	state, f := p.sup.peek()
	if state == supplyFailed && !first {
		// The first request's failure is the renderer's error (Open), which the engine logs.
		p.log.Warn("the WebGPU device asked for after a loss did not come", "tag", f.tag, "message", f.message)
	}
	p.post(func() {
		if p.o.OnDeviceReady != nil {
			p.o.OnDeviceReady(h)
		}
	})
}

// Open is the open function of the explicit renderer: it makes the Device from the device that
// Start or Acquire asked for, or from the one that was asked for after a loss. It returns the error of
// a request that failed (WebGPUUnavailable, WebGPUDeviceFailed, ShaderModuleInvalid; and
// WebGPUSoftwareAdapter for a first device whose adapter draws on the CPU, unless
// Options.AllowSoftware), and explicit.GPUDevicePending while a device is still coming. A nil
// Provider fails with WebGPUUnavailable.
//
// Flutter: no counterpart
func (p *Provider) Open(h gpu.SurfaceHandle) (explicit.Device, error) {
	if p == nil {
		return nil, errors.New(TagUnavailable, "this browser has no usable WebGPU", "reason", "the engine did not start WebGPU")
	}
	p.mu.Lock()
	p.handle = h
	p.mu.Unlock()
	got, state, f := p.sup.take()
	switch state {
	case supplyReady:
		a := got.(*acquired)
		p.mu.Lock()
		first := !p.opened
		p.opened = true
		p.mu.Unlock()
		if first && !p.o.AllowSoftware && SoftwareAdapter(a.description, a.fallback) {
			// Before the renderer configures the canvas: auto then goes on to WebGL 2.
			_, _ = tryCall("destroy", func() js.Value { return a.device.Call("destroy") })
			return nil, errors.New(TagSoftwareAdapter, "the WebGPU adapter draws on the CPU (software), which auto does not keep", "adapter", a.description)
		}
		return p.newDevice(a), nil
	case supplyFailed:
		switch f.tag {
		case "unavailable":
			return nil, errors.New(TagUnavailable, "this browser has no usable WebGPU", "reason", f.message)
		case "shader":
			return nil, errors.New(TagShaderInvalid, "the browser rejected a WGSL module of Glutter", "messages", f.message)
		}
		return nil, errors.New(TagDeviceFailed, "the WebGPU adapter did not give a device", "reason", f.message)
	}
	return nil, errors.New(explicit.GPUDevicePending, "the browser has not given the new WebGPU device yet")
}

// Close destroys the device that Start or Acquire got when nobody opened it (the platform failed to
// start), or the one still coming when it arrives;
// the devices it gave are the renderer's, which closes them.
//
// Flutter: no counterpart
func (p *Provider) Close() {
	if p == nil {
		return
	}
	if a, ok := p.sup.release().(*acquired); ok {
		_, _ = tryCall("destroy", func() js.Value { return a.device.Call("destroy") })
	}
}

// register gives a device its number, which the browser's callbacks name it by.
func (p *Provider) register(d *Device) int {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.nextID++
	p.devices[p.nextID] = d
	return p.nextID
}

func (p *Provider) forget(id int) {
	p.mu.Lock()
	delete(p.devices, id)
	p.mu.Unlock()
}

func (p *Provider) device(id int) *Device {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.devices[id]
}

// onLost is the browser telling that a device was lost. A device that its owner destroyed reports
// the reason "destroyed" too, and is not news. A real loss makes the device fail every call with
// GPUDeviceLost and starts the request for the device that replaces it.
func (p *Provider) onLost(id int, reason, message string) {
	d := p.device(id)
	if d == nil || !d.loss.markLost(reason, message) {
		return
	}
	p.log.Info("the WebGPU device was lost", "reason", reason, "message", message)
	p.sup.start()
}

func (p *Provider) onUncaptured(id int, message string) {
	d := p.device(id)
	if d == nil {
		return
	}
	d.noteValidation(message)
}

// noteValidation records an error of the browser and logs the first few.
func (p *Provider) noteValidation(message string) {
	p.mu.Lock()
	p.validations = append(p.validations, message)
	n := len(p.validations)
	p.mu.Unlock()
	if n <= 20 {
		p.log.Warn("WebGPU validation error", "message", message)
	}
}

// ValidationErrors returns the errors that the browser reported so far for calls that no error
// scope caught: a call that breaks a WebGPU rule is reported to the page in a later task and does
// not stop the frame. The browser tests fail on any.
//
// Flutter: no counterpart
func (p *Provider) ValidationErrors() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]string(nil), p.validations...)
}
