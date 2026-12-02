package issues

import (
	"fmt"
	"strings"

	"github.com/rm4n0s/errors"
)

// The owner's report of 2026-12-01, on 1.17: "I enabled the webgpu on chrome and run CAD example and it was really
// slow". Chrome on Linux with only its "Unsafe WebGPU" switch on gives a WebGPU adapter that draws on the CPU
// (SwiftShader: examples/cad took 930% of a CPU while idle, examples/gpu-triangle drew 2 frames in 6 seconds), and
// the renderer auto kept it: it had no rule against a software WebGPU adapter, and the page asked
// adapter.isFallbackAdapter, which Chromium had moved to adapter.info.isFallbackAdapter. Fixed in step 67.10
// (Glutter 1.18): auto does not keep such an adapter and goes on to WebGL 2; WebGPU asked for by name still uses
// it, with a warning in the log.
//
// The issue exists only where there is a WebGPU adapter: the web. The reproduction is the page app of the
// WebGPU browser tests running an app through the engine, in a Chromium told to give its software adapter
// (--use-webgpu-adapter=swiftshader) or not. The report says what the page ended with.

// SoftwareAdapterName is the name of the issue: what the page app of a browser test is asked for, and the
// prefix of the lines of its report.
const SoftwareAdapterName = "software-adapter"

// SoftwareAdapterReport is what came of the reproduction in one browser.
type SoftwareAdapterReport struct {
	// Renderer is the renderer that the page ended with, by the kind of context of its canvas: "webgpu",
	// "webgl" or "soft"; "" when the page has no canvas.
	Renderer string
	// Adapter is the description of the browser's WebGPU adapter (its vendor, architecture, device and
	// description); "" when the browser gives none.
	Adapter string
	// Software is whether the adapter draws on the CPU (webgpu.SoftwareAdapter).
	Software bool
	// ByName is whether the page asked for WebGPU by name (GLUTTER_RENDERER=webgpu) rather than auto.
	ByName bool
}

// Problems checks the report and returns what is wrong, one line for each finding; none when the page ended
// with a renderer, auto did not keep an adapter that draws on the CPU, and WebGPU asked for by name was kept.
func (r SoftwareAdapterReport) Problems() []string {
	if r == (SoftwareAdapterReport{}) {
		return []string{"no report: the reproduction did not run"}
	}
	var out []string
	switch {
	case r.Renderer == "":
		out = append(out, "the page ended with no renderer")
	case !r.ByName && r.Software && r.Renderer == "webgpu":
		out = append(out, fmt.Sprintf("auto kept the WebGPU adapter %q, which draws on the CPU", r.Adapter))
	case r.ByName && r.Renderer != "webgpu":
		out = append(out, fmt.Sprintf("WebGPU was asked for by name, and the page ended with %s", r.Renderer))
	}
	return out
}

// softwareAdapterLine is the format of the line of the report: its prefix says what the line is, so that it is
// found in the output of a page among others. The adapter is quoted: its description has blanks.
const softwareAdapterLine = SoftwareAdapterName + ": renderer %s adapter %q software %t byname %t"

// Lines returns the report as text, one line.
func (r SoftwareAdapterReport) Lines() []string {
	renderer := r.Renderer
	if renderer == "" {
		renderer = "-"
	}
	return []string{fmt.Sprintf(softwareAdapterLine, renderer, r.Adapter, r.Software, r.ByName)}
}

// ParseSoftwareAdapter reads a report from the lines of a page's output; lines that are not of the report are
// passed over, and the last line of the report counts. It fails with IssueReportInvalid for a line of the report
// that does not read.
func ParseSoftwareAdapter(lines []string) (SoftwareAdapterReport, error) {
	var rep SoftwareAdapterReport
	for _, line := range lines {
		at := strings.Index(line, SoftwareAdapterName+": renderer ")
		if at < 0 {
			continue
		}
		var got SoftwareAdapterReport
		if _, err := fmt.Sscanf(line[at:], softwareAdapterLine, &got.Renderer, &got.Adapter, &got.Software, &got.ByName); err != nil {
			return SoftwareAdapterReport{}, errors.NewErr(TagIssueReportInvalid, err).SetMetadata("line", line)
		}
		if got.Renderer == "-" {
			got.Renderer = ""
		}
		rep = got
	}
	return rep, nil
}
