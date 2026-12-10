//go:build js && wasm

package webgpu

// helperScript is the small piece of JavaScript this package keeps: promises cannot be attached
// from Go without a js.Func for each one, and a process can have only so many of them, so the
// script attaches them and calls the callbacks that Go made once, with the number of the job,
// the device or the read (the way internal/platform/web does for the clipboard). It returns the
// object of its functions.
//
//   - request(codes, job): asks for an adapter, a device (with float32-filterable, timestamp-query
//     and indirect-first-instance when the adapter has them) and the compiled WGSL modules, and calls
//     acquired(job, result) or failed(job, tag, message); never waits for anyone. The first request
//     takes the adapter and the device that the page's loader asked for while the program downloaded,
//     when it did (globalThis.glutterGPU); discardEarly() destroys that device when no request will take it
//   - watch(device, id): calls lost(id, reason, message) when the device is lost and
//     uncaptured(id, message) for every error that no scope caught
//   - map(buffer, id): calls mapped(id) or mapFailed(id, message) when the buffer is mapped
//   - done(queue, id): calls workDone(id) or workFailed(id, message) when the queue has finished
//     everything submitted so far
//   - submit(queue, encoder): finishes the encoder, submits its command buffer and frees the handle of
//     the encoder, so that no value of the command buffer or of its array comes back to Go; drop(encoder)
//     frees the handle of an encoder that is not submitted
//   - preferredFormat(): the format of the canvas
//   - begin(device): makes a command encoder and returns its handle; obj(handle) returns the object of
//     a handle, for the few calls that Go makes on the encoder itself. A value that comes back to Go
//     gets a finalizer, which costs more than the call in a frame of few draws (step 73.5)
//   - beginPass(encoder, ...): begins a render pass whose descriptor is made here from numbers and
//     views (encoder.go's beginPassArgs says the order), so that Go builds no object for it: a map
//     that crosses into JavaScript is made property by property, each object with a finalizer.
//     WebGPU has no "don't care": an attachment that is not loaded is cleared. It returns the
//     handle of the pass. passDesc(...) makes the same descriptor, keeps it and returns its handle,
//     and beginPassD(encoder, descriptor) begins a pass with a kept one (the device keeps those of
//     the passes that come again)
//   - reg(object): puts the object in the table of handles and returns its handle; unreg(handle...)
//     frees handles (handles_js.go)
//   - commands(arrayBuffer): the buffer that the command streams of the passes are copied into
//   - end(pass, words): makes the calls of the command stream of a render pass (the op constants of
//     handles_js.go say what each word is), ends the pass and frees its handle
const helperScript = `
var cb = null;
var h = {};
// wantedFeatures are the optional features the device is asked for when the adapter has them; the
// page's loader asks for the same (glutterGPUFeatures of internal/webtool/loader.js).
var wantedFeatures = ['float32-filterable', 'timestamp-query', 'indirect-first-instance'];
h.init = function (callbacks) { cb = callbacks; };
h.preferredFormat = function () { return navigator.gpu.getPreferredCanvasFormat(); };
var objs = [null], free = [], u32 = null, i32 = null;
h.reg = function (v) {
	var id = free.length > 0 ? free.pop() : objs.length;
	objs[id] = v;
	return id;
};
h.unreg = function () {
	for (var k = 0; k < arguments.length; k++) {
		objs[arguments[k]] = undefined;
		free.push(arguments[k]);
	}
};
h.commands = function (buf) { u32 = new Uint32Array(buf); i32 = new Int32Array(buf); };
h.obj = function (id) { return objs[id]; };
h.begin = function (device) { return h.reg(device.createCommandEncoder()); };
h.drop = function (id) { h.unreg(id); };
h.end = function (id, n) {
	var c = u32, o = objs, i = 0, k, pass = objs[id];
	h.unreg(id);
	while (i < n) {
		switch (c[i++]) {
		case 1: pass.setPipeline(o[c[i++]]); break;
		case 2:
			var g = c[i++], bg = o[c[i++]];
			k = c[i++];
			if (k > 0) { pass.setBindGroup(g, bg, c, i, k); i += k; } else { pass.setBindGroup(g, bg); }
			break;
		case 3: pass.setVertexBuffer(c[i], o[c[i + 1]], c[i + 2]); i += 3; break;
		case 4: pass.setIndexBuffer(o[c[i]], c[i + 1] ? 'uint32' : 'uint16', c[i + 2]); i += 3; break;
		case 5: pass.setScissorRect(c[i], c[i + 1], c[i + 2], c[i + 3]); i += 4; break;
		case 6: pass.setStencilReference(c[i++]); break;
		case 7: pass.draw(c[i], c[i + 1], c[i + 2], c[i + 3]); i += 4; break;
		case 8: pass.drawIndexed(c[i], c[i + 1], c[i + 2], i32[i + 3], c[i + 4]); i += 5; break;
		case 9: pass.drawIndirect(o[c[i]], c[i + 1]); i += 2; break;
		case 10: pass.drawIndexedIndirect(o[c[i]], c[i + 1]); i += 2; break;
		default: throw new Error('glutter: unknown command ' + c[i - 1] + ' in the stream of a pass');
		}
	}
	pass.end();
};
h.beginPass = function (enc) { return h.reg(objs[enc].beginRenderPass(passDesc(arguments, 1))); };
h.passDesc = function () { return h.reg(passDesc(arguments, 0)); };
h.beginPassD = function (enc, desc) { return h.reg(objs[enc].beginRenderPass(objs[desc])); };
h.beginPassC = function (enc, desc, tex) {
	var d = objs[desc];
	d.colorAttachments[0].view = tex.createView();
	return h.reg(objs[enc].beginRenderPass(d));
};
function passDesc(a, i) {
	var n = a[i++], colors = new Array(n);
	for (var c = 0; c < n; c++) {
		var att = {view: a[i++]};
		var resolve = a[i++];
		if (resolve) { att.resolveTarget = resolve; }
		var load = a[i++];
		att.loadOp = load ? 'load' : 'clear';
		att.storeOp = a[i++] ? 'discard' : 'store';
		if (!load) { att.clearValue = {r: a[i], g: a[i + 1], b: a[i + 2], a: a[i + 3]}; }
		i += 4;
		colors[c] = att;
	}
	var desc = {colorAttachments: colors};
	var dv = a[i++];
	if (dv) {
		var dl = a[i++], ds = a[i++], cd = a[i++], st = a[i++], sl = a[i++], ss = a[i++], cs = a[i++];
		var depth = {view: dv, depthLoadOp: dl ? 'load' : 'clear', depthStoreOp: ds ? 'discard' : 'store'};
		if (!dl) { depth.depthClearValue = cd; }
		if (st) {
			depth.stencilLoadOp = sl ? 'load' : 'clear';
			depth.stencilStoreOp = ss ? 'discard' : 'store';
			if (!sl) { depth.stencilClearValue = cs; }
		}
		desc.depthStencilAttachment = depth;
	}
	var qs = a[i++];
	if (qs) {
		var tb = a[i++], te = a[i++], tw = {querySet: qs};
		if (tb >= 0) { tw.beginningOfPassWriteIndex = tb; }
		if (te >= 0) { tw.endOfPassWriteIndex = te; }
		desc.timestampWrites = tw;
	}
	return desc;
}
h.request = function (codes, job) {
	// The page's loader may have asked for the adapter and the device already, while the program
	// downloaded (globalThis.glutterGPU, step 83.3): the first request takes them, and asks again if
	// that request found none.
	var early = globalThis.glutterGPU;
	if (early !== undefined) { globalThis.glutterGPU = undefined; }
	(async function () {
		var gpu = (typeof navigator !== 'undefined') ? navigator.gpu : undefined;
		if (!gpu) {
			if (early) { Promise.resolve(early).then(function (g) { if (g && g.device) { g.device.destroy(); } }, function () {}); }
			throw {tag: 'unavailable', msg: 'navigator.gpu is not defined: this browser or this page has no WebGPU'};
		}
		var adapter, device;
		var got = early ? await Promise.resolve(early).catch(function () { return null; }) : null;
		if (got && got.adapter && got.device) {
			adapter = got.adapter;
			device = got.device;
		} else {
			try { adapter = await gpu.requestAdapter(); } catch (e) { throw {tag: 'unavailable', msg: 'requestAdapter() failed: ' + e}; }
			if (!adapter) { throw {tag: 'unavailable', msg: 'requestAdapter() answered null: the browser has no WebGPU adapter'}; }
			var features = wantedFeatures.filter(function (f) { return !!(adapter.features && adapter.features.has(f)); });
			try { device = await adapter.requestDevice(features.length > 0 ? {requiredFeatures: features} : {}); } catch (e) { throw {tag: 'device', msg: 'requestDevice() failed: ' + e}; }
		}
		var has = function (f) { return !!(device.features && device.features.has(f)); };
		// Every module is handed to the browser before the first answer is awaited, so that it can
		// compile them side by side.
		var names = Object.keys(codes), modules = {}, problems = [];
		for (var name of names) { modules[name] = device.createShaderModule({label: name, code: codes[name]}); }
		var infos = await Promise.all(names.map(function (n) { return modules[n].getCompilationInfo(); }));
		for (var k = 0; k < names.length; k++) {
			for (var msg of infos[k].messages) {
				if (msg.type === 'error') { problems.push(names[k] + ':' + msg.lineNum + ':' + msg.linePos + ': ' + msg.message); }
			}
		}
		if (problems.length > 0) {
			try { device.destroy(); } catch (e) {}
			throw {tag: 'shader', msg: problems.join('\n')};
		}
		var ai = adapter.info || {};
		var description = [ai.vendor, ai.architecture, ai.device, ai.description].filter(Boolean).join(' ');
		return {adapter: adapter, device: device, modules: modules, description: description, fallback: !!(ai.isFallbackAdapter || adapter.isFallbackAdapter), float32Filterable: has('float32-filterable'), timestampQuery: has('timestamp-query'), indirectFirstInstance: has('indirect-first-instance')};
	})().then(
		function (r) { cb.acquired(job, r); },
		function (e) { cb.failed(job, (e && e.tag) ? e.tag : 'device', (e && e.msg) ? e.msg : String(e)); }
	);
};
// discardEarly destroys the device that the page's loader asked for, when the renderer is not WebGPU.
h.discardEarly = function () {
	var early = globalThis.glutterGPU;
	if (early === undefined) { return; }
	globalThis.glutterGPU = undefined;
	Promise.resolve(early).then(function (g) { if (g && g.device) { g.device.destroy(); } }, function () {});
};
h.watch = function (device, id) {
	device.lost.then(function (info) { cb.lost(id, String(info.reason || ''), String(info.message || '')); });
	device.addEventListener('uncapturederror', function (ev) {
		var e = ev.error;
		cb.uncaptured(id, e ? ((e.constructor && e.constructor.name) || 'GPUError') + ': ' + e.message : 'unknown error');
	});
};
// The range is taken here, where a throw can be caught: when the device is destroyed between the map and this function,
// the buffer is no longer mapped and getMappedRange throws, which in Go would be a panic (step 84.4 saw it in the browser run).
h.map = function (buffer, id) {
	buffer.mapAsync(1).then(function () {
		var rng;
		try { rng = buffer.getMappedRange(); } catch (e) { cb.mapFailed(id, String(e)); return; }
		cb.mapped(id, rng);
	}, function (e) { cb.mapFailed(id, String(e)); });
};
h.submit = function (queue, id) {
	var enc = objs[id];
	h.unreg(id);
	queue.submit([enc.finish()]);
};
h.done = function (queue, id) {
	queue.onSubmittedWorkDone().then(function () { cb.workDone(id); }, function (e) { cb.workFailed(id, String(e)); });
};
return h;
`
