package issues

import (
	"fmt"
	"strings"

	"github.com/rm4n0s/errors"
)

// The issue "viewport3d.View stops drawing when Children goes from none to one (or back)" of an app's
// list of Glutter issues, on 1.18.0, fixed in step 68.1 (Glutter 1.18.1). A view of a 3D scene builds
// its gpu.View alone, or inside a layer when it has overlays (ViewOpts.Children, Axes, ViewCube). When
// the first overlay came or the last one went, the gpu.View was made again in the other place of the
// tree, and the old one was disposed after the new one had started. Both gave the device to one
// renderer, so the old one took it away from the new one: the last picture stayed on the screen, and
// every pick was answered with PickUnavailable. A change of ViewOpts.NoNavigation did the same. The
// fix moves the gpu.View in the tree, with its state.
//
// The reproduction changes the overlays and the navigation of a view in an app, one after the other
// (ViewChildrenSteps), and after each change picks the middle of a plate in the scene. A pick is drawn
// by the view in its next frame, so its answer says that the view still draws. The view is not
// continuous: it draws when its controller asks for it.

// ViewChildrenName is the name of the issue: what an app of a device test is asked for, and the prefix
// of the lines of its report.
const ViewChildrenName = "view-children"

// The answers of a pick in a ViewChildrenReport; a pick that failed has the tag of its error.
const (
	// ViewChildrenHit says that the pick found the plate.
	ViewChildrenHit = "hit"
	// ViewChildrenMiss says that the pick was answered and found nothing: what a device that draws
	// nothing (the recording device of the tests) answers.
	ViewChildrenMiss = "miss"
	// ViewChildrenSilent says that the pick was not answered in the time the runner waited.
	ViewChildrenSilent = "silent"
)

// ViewChildrenConfig is what a view of the reproduction has.
type ViewChildrenConfig struct {
	// Name names the step; one word.
	Name string
	// Children is the number of the view's children.
	Children int
	// Axes, Cube and NoNavigation are the options of the view with the same names.
	Axes, Cube, NoNavigation bool
}

// ViewChildrenSteps returns what the view has, one after the other, the first being what it starts with.
func ViewChildrenSteps() []ViewChildrenConfig {
	return []ViewChildrenConfig{
		{Name: "start"},
		{Name: "one-child", Children: 1},
		{Name: "two-children", Children: 2},
		{Name: "no-children"},
		{Name: "axes", Axes: true},
		{Name: "no-axes"},
		{Name: "view-cube", Cube: true},
		{Name: "no-view-cube"},
		{Name: "no-navigation", NoNavigation: true},
		{Name: "navigation"},
	}
}

// ViewChildrenStep is what came of one step.
type ViewChildrenStep struct {
	// Name is the name of the step.
	Name string
	// Pick is the answer of the pick after it.
	Pick string
}

// ViewChildrenReport is what came of the reproduction on one platform.
type ViewChildrenReport struct {
	// Platform names the platform, as the runner calls it ("linux-wayland", "windows", "android",
	// "web"); one word.
	Platform string
	// Device describes the GPU device that the view drew on; empty when there was none.
	Device string
	// Steps are the steps that ran, in order.
	Steps []ViewChildrenStep
}

// Problems checks the report and returns what is wrong, one line for each finding; none when every step
// ran and the pick after each found the plate.
func (r ViewChildrenReport) Problems() []string {
	if len(r.Steps) == 0 {
		return []string{"no report: the reproduction did not run"}
	}
	var out []string
	for i, want := range ViewChildrenSteps() {
		if i >= len(r.Steps) {
			out = append(out, fmt.Sprintf("the step %s did not run on %s", want.Name, r.Platform))
			continue
		}
		got := r.Steps[i]
		if got.Name != want.Name {
			out = append(out, fmt.Sprintf("step %d is %q, want %q", i, got.Name, want.Name))
		}
		if got.Pick != ViewChildrenHit {
			out = append(out, fmt.Sprintf("after the step %s the pick was answered with %q on %s, want %q: the view does not draw", got.Name, got.Pick, r.Platform, ViewChildrenHit))
		}
	}
	return out
}

// The formats of the lines of the report: the prefix says what a line is, so that it is found in the
// output of an app among others.
const (
	viewChildrenDeviceLine = ViewChildrenName + ": platform %s device %s"
	viewChildrenStepLine   = ViewChildrenName + ": step %s pick %s"
)

// Lines returns the report as text, one line for the platform and one for each step, for an app on a
// device to write into its output.
func (r ViewChildrenReport) Lines() []string {
	word := func(s string) string {
		if s == "" {
			return "-"
		}
		return strings.ReplaceAll(s, " ", "_")
	}
	out := []string{fmt.Sprintf(viewChildrenDeviceLine, word(r.Platform), word(r.Device))}
	for _, s := range r.Steps {
		out = append(out, fmt.Sprintf(viewChildrenStepLine, word(s.Name), word(s.Pick)))
	}
	return out
}

// ParseViewChildren reads a report from the lines of an app's output; lines that are not of the report
// are passed over. It fails with IssueReportInvalid for a line of the report that does not read.
func ParseViewChildren(lines []string) (ViewChildrenReport, error) {
	var rep ViewChildrenReport
	text := func(s string) string {
		if s == "-" {
			return ""
		}
		return strings.ReplaceAll(s, "_", " ")
	}
	for _, line := range lines {
		if at := strings.Index(line, ViewChildrenName+": platform "); at >= 0 {
			var platform, device string
			if _, err := fmt.Sscanf(line[at:], viewChildrenDeviceLine, &platform, &device); err != nil {
				return ViewChildrenReport{}, errors.NewErr(TagIssueReportInvalid, err).SetMetadata("line", line)
			}
			rep.Platform, rep.Device = text(platform), text(device)
		}
		if at := strings.Index(line, ViewChildrenName+": step "); at >= 0 {
			var name, pick string
			if _, err := fmt.Sscanf(line[at:], viewChildrenStepLine, &name, &pick); err != nil {
				return ViewChildrenReport{}, errors.NewErr(TagIssueReportInvalid, err).SetMetadata("line", line)
			}
			rep.Steps = append(rep.Steps, ViewChildrenStep{Name: text(name), Pick: text(pick)})
		}
	}
	return rep, nil
}
