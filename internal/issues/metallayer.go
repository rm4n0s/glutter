package issues

import (
	"fmt"
	"strings"

	"github.com/rm4n0s/errors"
)

// The issue "An app on a real iPhone or iPad" of Soft's list of Glutter issues, on 1.17.16 and
// 1.17.17, fixed in step 64.1 (Glutter 1.17.18): an app built for a real iPhone closed at once.
// The Metal swap chain (internal/gpu/metal, NewSwapchain) sent setAutoresizingMask: to its
// CAMetalLayer, which only AppKit's CALayer has: iOS 18 on an iPhone 12 raised
// NSInvalidArgumentException ("unrecognized selector") at the app's first window, before its
// first frame. The Simulator's CALayer answers the message, so no test saw it. iOS has no
// autoresizing of layers, so the layer must also take its view's bounds when the swap chain is
// configured, or it keeps the size it had when it was made after the view turns.
//
// The reproduction makes a swap chain on a view's layer, configures it at the view's size, has
// the view change its size (a phone that turns, a window that is resized) and configures it again;
// after each configure it reports the size of the drawables, of the view's layer and of the swap
// chain's layer, and the autoresizing mask that the swap chain gave its layer. Only the platforms
// that draw with Metal into a CAMetalLayer have it: macOS and iOS.

// MetalLayerName is the name of the issue: what an app of a device test is asked for, and the
// prefix of the lines of its report.
const MetalLayerName = "metal-layer"

// MetalLayerState is what a configure of the swap chain left: the size it was configured with
// (the drawables'), the size of the view's layer and of the swap chain's layer (their bounds
// times their scale, in pixels), and the autoresizing mask of the swap chain's layer (0 for none).
type MetalLayerState struct {
	DrawableW, DrawableH int
	ViewW, ViewH         int
	LayerW, LayerH       int
	Mask                 uint64
}

// MetalLayerReport is what came of the reproduction on one platform ("macos" or "ios"): the state
// after each configure, in order.
type MetalLayerReport struct {
	Platform string
	States   []MetalLayerState
}

// Problems checks the report and returns what is wrong, one line for each finding; none when the
// view changed its size between two configures, the swap chain's layer had the view's size and
// the drawables the configured size after each, and on iOS the layer has no autoresizing mask.
func (r MetalLayerReport) Problems() []string {
	var out []string
	if r.Platform != "macos" && r.Platform != "ios" {
		out = append(out, fmt.Sprintf("the platform %q does not draw into a CAMetalLayer: want macos or ios", r.Platform))
	}
	if len(r.States) == 0 {
		return append(out, "the swap chain was not configured")
	}
	changed := false
	for i, s := range r.States {
		if i > 0 && (s.ViewW != r.States[0].ViewW || s.ViewH != r.States[0].ViewH) {
			changed = true
		}
		if s.LayerW != s.ViewW || s.LayerH != s.ViewH {
			out = append(out, fmt.Sprintf("after configure %d the layer is %dx%d, but its view is %dx%d: the layer does not follow its view",
				i, s.LayerW, s.LayerH, s.ViewW, s.ViewH))
		}
		if s.DrawableW != s.ViewW || s.DrawableH != s.ViewH {
			out = append(out, fmt.Sprintf("after configure %d the drawables are %dx%d, but the view is %dx%d", i, s.DrawableW, s.DrawableH, s.ViewW, s.ViewH))
		}
		if r.Platform == "ios" && s.Mask != 0 {
			out = append(out, fmt.Sprintf("after configure %d the layer has the autoresizing mask %d: a CALayer of iOS has none, and a real iPhone or iPad raises NSInvalidArgumentException at setAutoresizingMask:", i, s.Mask))
		}
	}
	if !changed {
		out = append(out, "the view never changed its size, so the layer was not seen to follow it")
	}
	return out
}

// metalLayerLine is the format of a line of the report: its prefix says what the line is, so that
// the lines are found in the output of an app among others.
const metalLayerLine = MetalLayerName + ": platform %s drawable %dx%d view %dx%d layer %dx%d mask %d"

// Lines returns the report as text, one line for each configure, for an app on a device to write
// into its output. A report with no configure has no line.
func (r MetalLayerReport) Lines() []string {
	out := make([]string, 0, len(r.States))
	for _, s := range r.States {
		out = append(out, fmt.Sprintf(metalLayerLine, r.Platform, s.DrawableW, s.DrawableH, s.ViewW, s.ViewH, s.LayerW, s.LayerH, s.Mask))
	}
	return out
}

// ParseMetalLayer reads a report from the lines of an app's output; lines that are not of the
// report are passed over. It fails with IssueReportInvalid for a line of the report that does not
// read.
func ParseMetalLayer(lines []string) (MetalLayerReport, error) {
	var rep MetalLayerReport
	for _, line := range lines {
		at := strings.Index(line, MetalLayerName+": platform ")
		if at < 0 {
			continue
		}
		var s MetalLayerState
		var platform string
		if _, err := fmt.Sscanf(line[at:], metalLayerLine, &platform, &s.DrawableW, &s.DrawableH, &s.ViewW, &s.ViewH, &s.LayerW, &s.LayerH, &s.Mask); err != nil {
			return MetalLayerReport{}, errors.NewErr(TagIssueReportInvalid, err).SetMetadata("line", line)
		}
		rep.Platform = platform
		rep.States = append(rep.States, s)
	}
	return rep, nil
}
