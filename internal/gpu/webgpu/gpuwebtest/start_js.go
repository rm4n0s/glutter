//go:build js && wasm

package main

import (
	"time"

	"github.com/rm4n0s/glutter/internal/gpu"
	"github.com/rm4n0s/glutter/internal/gpu/explicit"
	"github.com/rm4n0s/glutter/internal/gpu/webgpu"
)

// startResult is what the mode "start" found: webgpu.Start, which asks for the device without waiting (step 83.3).
type startResult struct {
	// Pending is what Open said before the device came: "pending" for GPUDevicePending, or the error's tag.
	Pending string `json:"pending"`
	// Ready is whether Options.OnDeviceReady was called with the handle that Open was given, and Opened the error
	// of the Open after it (no tag: the device).
	Ready  bool      `json:"ready"`
	Opened tagResult `json:"opened"`
	// Timeout is the error of Open when the browser does not answer within Options.Timeout, Software when the
	// adapter draws on the CPU and Options.AllowSoftware is false.
	Timeout  tagResult `json:"timeout"`
	Software tagResult `json:"software"`
	// AdapterCalls is how many times the browser was asked for an adapter when the page had asked for the adapter
	// and the device ahead (globalThis.glutterGPU, as the loader does): 1, the page's own. EarlyTaken is whether the
	// provider opened a device and cleared globalThis.glutterGPU.
	AdapterCalls int  `json:"adapterCalls"`
	EarlyTaken   bool `json:"earlyTaken"`
	// Discarded is the reason of the loss of the page's device after webgpu.DiscardPageDevice: "destroyed".
	Discarded string `json:"discarded"`
}

// started runs webgpu.Start in each way: a device that comes, one that does not come in time, a software adapter,
// a device that the page asked for ahead, and DiscardPageDevice.
func started() startResult {
	var res startResult
	applyPatches()
	h := handleOf(0)
	newCanvas(0, 16, 16)
	ready := make(chan gpu.SurfaceHandle, 8)
	opts := func(timeout time.Duration) webgpu.Options {
		return webgpu.Options{Timeout: timeout, OnDeviceReady: func(got gpu.SurfaceHandle) { ready <- got }}
	}
	// openWhenReady opens the device once the provider says it has come (or that its request failed).
	openWhenReady := func(p *webgpu.Provider) (explicit.Device, bool, error) {
		select {
		case got := <-ready:
			dev, err := p.Open(h)
			return dev, got == h, err
		case <-time.After(time.Minute):
			dev, err := p.Open(h)
			return dev, false, err
		}
	}

	p := webgpu.Start(opts(time.Minute))
	_, err := p.Open(h)
	res.Pending = pendingOr(err)
	dev, called, err := openWhenReady(p)
	res.Ready, res.Opened = called, tagOf(err)
	if err == nil {
		_ = dev.Close()
	}

	patch("hang")
	p = webgpu.Start(opts(300 * time.Millisecond))
	_, _ = p.Open(h) // pending: the request is out
	_, _, err = openWhenReady(p)
	res.Timeout = tagOf(err)
	patch("restoreAdapter")

	patch("softwareAdapter")
	p = webgpu.Start(opts(time.Minute))
	_, _ = p.Open(h)
	_, _, err = openWhenReady(p)
	res.Software = tagOf(err)
	patch("restoreAdapter")

	eval(`globalThis.__adapterCalls = 0;
		var g = navigator.gpu, real = Object.getPrototypeOf(g).requestAdapter;
		g.requestAdapter = function () { globalThis.__adapterCalls++; return real.apply(g, arguments); };
		globalThis.glutterGPU = g.requestAdapter().then(function (a) {
			return a.requestDevice().then(function (d) { return {adapter: a, device: d}; });
		});`)
	p = webgpu.Start(opts(time.Minute))
	_, _ = p.Open(h)
	dev, _, err = openWhenReady(p)
	res.AdapterCalls = eval(`return globalThis.__adapterCalls;`).Int()
	res.EarlyTaken = err == nil && eval(`return globalThis.glutterGPU === undefined;`).Bool()
	if err == nil {
		_ = dev.Close()
	}
	patch("restoreAdapter")

	eval(`globalThis.__discarded = '';
		globalThis.glutterGPU = navigator.gpu.requestAdapter().then(function (a) { return a.requestDevice(); }).then(function (d) {
			d.lost.then(function (i) { globalThis.__discarded = i.reason; });
			return {adapter: null, device: d};
		});`)
	webgpu.DiscardPageDevice()
	for deadline := time.Now().Add(30 * time.Second); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		if res.Discarded = eval(`return globalThis.__discarded;`).String(); res.Discarded != "" {
			break
		}
	}
	return res
}

// pendingOr is "pending" for GPUDevicePending, and the tag of any other error ("" for none).
func pendingOr(err error) string {
	if explicit.IsDevicePending(err) {
		return "pending"
	}
	return tagOf(err).Tag
}
