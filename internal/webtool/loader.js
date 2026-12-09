// The loader of a Glutter web app (SPEC §23.1). It copies the query parameters of the
// page's URL whose names start with GLUTTER_ into the Go program's environment, so that
// ?GLUTTER_RENDERER=webgl works as the environment variable does on Linux, then fetches
// the program (glutterConfig.wasm, a name with the hash of its contents, or app.wasm) with
// WebAssembly.instantiateStreaming and, at the same time, the fonts of glutterConfig.startFonts,
// which a web build keeps beside the program instead of in it (step 83.2), and runs it with
// the fonts in globalThis.glutterFonts. When the renderer can be WebGPU it also asks for the
// WebGPU adapter and device at once, into globalThis.glutterGPU (step 83.3).
//
// glutterEnvFromQuery follows platform/web.EnvFromQuery (Go); loader_test.go runs both on
// the same inputs.

function glutterEnvFromQuery(search) {
  const env = {};
  const query = search.charAt(0) === "?" ? search.slice(1) : search;
  if (query === "") return env;
  for (const pair of query.split("&")) {
    const eq = pair.indexOf("=");
    const rawName = eq < 0 ? pair : pair.slice(0, eq);
    const rawValue = eq < 0 ? "" : pair.slice(eq + 1);
    let name, value;
    try {
      name = decodeURIComponent(rawName.replace(/\+/g, " "));
      value = decodeURIComponent(rawValue.replace(/\+/g, " "));
    } catch (e) {
      continue; // a bad escape: leave the parameter out
    }
    if (!name.startsWith("GLUTTER_") || name.indexOf("=") >= 0 || name.indexOf("\0") >= 0 || value.indexOf("\0") >= 0) continue;
    env[name] = value;
  }
  return env;
}

// glutterShow puts a message into the page: for a browser that cannot run the app, and for a
// program that stopped with an error (a start-up failure such as WebGPUUnavailable for a renderer
// that was asked for by name), which the user would otherwise find only in the console. It
// replaces an earlier message, and sits over the page so that a canvas that was already made
// does not hide it.
function glutterShow(text) {
  let p = document.getElementById("glutter-message");
  if (!p) {
    p = document.createElement("pre");
    p.id = "glutter-message";
    p.setAttribute("role", "alert");
    p.style.cssText = "position:fixed;left:0;right:0;top:0;z-index:2147483647;margin:0;padding:1em 2em;" +
      "font:14px/1.4 system-ui,sans-serif;white-space:pre-wrap;word-break:break-word;color:#5c0011;" +
      "background:#fff1f0;border-bottom:2px solid #b3261e;max-height:50vh;overflow:auto";
    (document.body || document.documentElement).appendChild(p);
  }
  p.textContent = text;
}

// glutterFailureText is the message for a program that ended with a non-zero exit code: the last
// lines of what it wrote to standard error that are not Info, Debug or Warn log lines (a failed
// RunApp is logged as an error line that names the tag, then as the last line), or the last lines
// when there are none. A line is cut at 300 characters: an error line can carry a stack.
function glutterFailureText(code, log) {
  const lines = String(log || "").split("\n").map((l) => l.trim()).filter((l) => l !== "");
  const important = lines.filter((l) => !/ (INFO|DEBUG|WARN) /.test(l));
  const tail = (important.length ? important : lines).slice(-4)
    .map((l) => (l.length > 300 ? l.slice(0, 300) + "..." : l)).join("\n");
  return "The app stopped with an error (exit code " + code + ")." + (tail ? "\n\n" + tail : "");
}

// glutterReportURL is where to post how the program ended, when the page was opened with
// the parameter glutter_report (a path on the server); the browser tests use it.
function glutterReportURL(search) {
  const m = /(?:^|[?&])glutter_report=([^&]*)/.exec(search);
  return m ? decodeURIComponent(m[1]) : "";
}

// glutterGoDurationMs reads a duration as Go writes it (time.Duration's String: "617ms", "1.2s", "980µs", "1m2.5s") in
// milliseconds, or -1 when it is not one.
function glutterGoDurationMs(text) {
  const units = { h: 3600000, m: 60000, s: 1000, ms: 1, "µs": 0.001, "μs": 0.001, us: 0.001, ns: 0.000001 };
  const re = /([0-9]+(?:\.[0-9]+)?)(h|ms|m|s|µs|μs|us|ns)/g;
  let total = 0, matched = "", m;
  while ((m = re.exec(text)) !== null) {
    total += parseFloat(m[1]) * units[m[2]];
    matched += m[0];
  }
  return matched !== "" && matched === text ? total : -1;
}

// glutterFirstFrameTimes reads the engine's times from its "first frame presented" line: since_run (from the start of Run),
// first_build and first_raster, in milliseconds (-1 for one the line does not have).
function glutterFirstFrameTimes(line) {
  const get = (key) => {
    const m = new RegExp("(?:^| )" + key + "=([^ \n]+)").exec(line);
    return m ? glutterGoDurationMs(m[1]) : -1;
  };
  return { sinceRun: get("since_run"), firstBuild: get("first_build"), firstRaster: get("first_raster") };
}

// glutterLogEvery is the interval in milliseconds at which to post the program's new output while
// it runs, from the parameter glutter_log_every (with glutter_report), or 0 for never. The
// measurements of scripts/perf-web.sh read the engine's frame statistics this way.
function glutterLogEvery(search) {
  const m = /(?:^|[?&])glutter_log_every=([0-9]+)(?:&|$)/.exec(search);
  return m ? parseInt(m[1], 10) : 0;
}

// glutterFontRequests are the fonts to fetch before the program starts: [family, url] for each
// family of config.startFonts that config.fonts names a file for, in the order of startFonts.
function glutterFontRequests(config) {
  const fonts = (config && config.fonts) || {};
  const start = (config && config.startFonts) || [];
  return start.filter((family) => typeof fonts[family] === "string").map((family) => [family, fonts[family]]);
}

// glutterFetchFonts fetches the fonts of glutterFontRequests at once and gives [{family, data}],
// data a Uint8Array, in their order. A font that cannot be fetched is left out with a warning in
// the console: the program then draws its text without it.
function glutterFetchFonts(config) {
  return Promise.all(glutterFontRequests(config).map(([family, url]) =>
    fetch(url).then((r) => {
      if (!r.ok) throw new Error("the server answered " + r.status);
      return r.arrayBuffer();
    }).then((b) => ({ family, data: new Uint8Array(b) }), (e) => {
      console.warn("Glutter: the font " + family + " (" + url + ") could not be fetched: " + e);
      return null;
    }))).then((list) => list.filter((f) => f !== null));
}

// glutterGPUFeatures are the optional features of the WebGPU device, asked for when the adapter has
// them: those of the renderer's request (wantedFeatures of internal/gpu/webgpu/script_js.go).
const glutterGPUFeatures = ["float32-filterable", "timestamp-query", "indirect-first-instance"];

// glutterWantsWebGPU says whether the program's renderer can be WebGPU, from the GLUTTER_RENDERER of
// its environment: none, auto or webgpu.
function glutterWantsWebGPU(env) {
  const r = env && env.GLUTTER_RENDERER;
  return r === undefined || r === "" || r === "auto" || r === "webgpu";
}

// glutterRequestGPU asks for the WebGPU adapter and device ahead of the program (step 83.3): a
// browser takes up to seconds for them the first time, which is then spent while the program
// downloads and compiles. It gives a promise of {adapter, device}, or of null when there is no
// adapter or no device (the renderer then asks again and reports why), or undefined without WebGPU
// or for a renderer that is not WebGPU. The renderer takes the device from globalThis.glutterGPU.
function glutterRequestGPU(env, gpu) {
  if (!gpu || typeof gpu.requestAdapter !== "function" || !glutterWantsWebGPU(env)) return undefined;
  return gpu.requestAdapter().then((adapter) => {
    if (!adapter) return null;
    const features = glutterGPUFeatures.filter((f) => !!(adapter.features && adapter.features.has(f)));
    return adapter.requestDevice(features.length > 0 ? { requiredFeatures: features } : {})
      .then((device) => (device ? { adapter, device } : null));
  }).catch(() => null);
}

async function glutterBoot() {
  if (typeof WebAssembly !== "object" || typeof WebAssembly.instantiate !== "function") {
    glutterShow("This browser does not support WebAssembly, which this app needs.");
    return;
  }
  const report = glutterReportURL(location.search);
  const go = new Go();
  go.env = Object.assign({}, go.env, glutterEnvFromQuery(location.search));
  globalThis.glutterGPU = glutterRequestGPU(go.env, typeof navigator !== "undefined" ? navigator.gpu : undefined);
  const logEvery = report ? glutterLogEvery(location.search) : 0;
  // pending is the output not yet posted, for glutter_log_every; timings are when, in milliseconds
  // since the page began to load, app.wasm was requested and downloaded (the browser's resource timing;
  // bytes is what came over the network, 0 from the cache), the program was instantiated, the fonts of
  // its first frame had arrived and it drew its first frame.
  let pending = "";
  const timings = { requested: 0, downloaded: 0, bytes: -1, instantiated: 0, fonts: 0, firstFrame: 0, sinceRun: -1, firstBuild: -1, firstRaster: -1 };
  let log = "";
  if (globalThis.fs && globalThis.fs.writeSync) {
    // Keep what the program writes to standard output and error (the last 64 KiB), to show why it
    // failed and, when the page was opened with glutter_report, to report it.
    const write = globalThis.fs.writeSync.bind(globalThis.fs);
    const decoder = new TextDecoder("utf-8");
    globalThis.fs.writeSync = (fd, buf) => {
      const text = decoder.decode(buf, { stream: true });
      log += text;
      if (log.length > 65536) log = log.slice(-65536);
      if (logEvery > 0) {
        pending += text;
        if (!timings.firstFrame && text.indexOf("first frame presented") >= 0) {
          timings.firstFrame = performance.now();
          const line = text.slice(text.indexOf("first frame presented")).split("\n")[0];
          Object.assign(timings, glutterFirstFrameTimes(line));
          globalThis.glutterTimings = timings;
        }
      }
      return write(fd, buf);
    };
  }
  const finish = (code, message) => {
    if (!report) return;
    const shown = document.getElementById("glutter-message");
    fetch(report, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ kind: "exit", exitCode: code, message: message || "", log, shown: shown ? shown.textContent : "" }),
      keepalive: true,
    }).catch(() => {});
  };
  if (logEvery > 0) {
    setInterval(() => {
      if (pending === "") return;
      const text = pending;
      pending = "";
      fetch(report, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ kind: "log", log: text, data: timings }),
      }).catch(() => {});
    }, logEvery);
  }
  const exit = go.exit;
  go.exit = (code) => {
    if (code !== 0) glutterShow(glutterFailureText(code, log));
    finish(code, "");
    exit(code);
  };
  const config = globalThis.glutterConfig || {};
  const wasmURL = typeof config.wasm === "string" ? config.wasm : "app.wasm";
  try {
    // The program and the fonts of its first frame download at the same time.
    const wasm = fetch(wasmURL);
    const fonts = glutterFetchFonts(config);
    let result;
    if (WebAssembly.instantiateStreaming) {
      result = await WebAssembly.instantiateStreaming(wasm, go.importObject);
    } else {
      const response = await wasm;
      result = await WebAssembly.instantiate(await response.arrayBuffer(), go.importObject);
    }
    timings.instantiated = performance.now();
    globalThis.glutterFonts = await fonts;
    timings.fonts = performance.now();
    const entry = performance.getEntriesByName(new URL(wasmURL, document.baseURI).href)[0];
    if (entry) {
      timings.requested = entry.startTime;
      timings.downloaded = entry.responseEnd;
      timings.bytes = entry.transferSize || 0;
    }
    await go.run(result.instance);
  } catch (e) {
    glutterShow("The app could not start: " + e);
    finish(-1, String(e));
  }
}

if (typeof document !== "undefined" && typeof Go === "function") {
  glutterBoot();
}
