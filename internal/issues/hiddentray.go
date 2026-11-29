package issues

import (
	"fmt"
	"strings"

	"github.com/rm4n0s/errors"
)

// The issue "An app in the tray" of an app's list of Glutter issues, on 1.17.18, fixed in step 65.1
// (Glutter 1.17.19). An app that lives in the system tray hides its window when the user closes it
// (RegularWindowController.SetHidden) and goes on working: a connection that ends and comes back, a
// download that finishes. Its tray icon is a widget (desktop.SystemTray) whose tooltip and menu say
// what the app does, so they change when the state of the app changes. But while every window of the
// app was hidden, the platform gave no frame and the framework built nothing: a SetState changed the
// state and the tree stayed as it was, so the icon went on saying what was true when the window was
// hidden ("connected" while the connection was down), until the window was shown again. The fix runs
// a frame without the platform while the app hid its windows itself (scheduler.HandleHiddenFrame,
// SPEC §13): the tree is built, laid out and painted, and the tray gets its new values.
//
// The same app minimizes its window instead, on a desktop that shows no tray icons, and asks the
// controller whether the window is minimized. IsMinimized answered no right after SetMinimized(true)
// when the window had the focus, which a window has when its user just clicked its close button: the
// focus that it still had counted as the window being shown again.
//
// The reproduction does both in an app: it asks for the window to be minimized and reads IsMinimized
// at once, shows the window again, hides it, changes the state from a goroutine, as an event of the
// app does, and waits for the build of the tree with the new state.

// HiddenTrayName is the name of the issue: what an app of a device test is asked for, and the prefix
// of the lines of its report.
const HiddenTrayName = "hidden-tray"

// The words of a HiddenTrayReport.
const (
	// HiddenTrayYes says that something is so.
	HiddenTrayYes = "yes"
	// HiddenTrayNo says that it is not.
	HiddenTrayNo = "no"
)

// HiddenTrayReport is what came of the reproduction on one platform.
type HiddenTrayReport struct {
	// Platform names the platform, as the runner calls it ("linux-wayland", "windows", "android",
	// "web"); one word.
	Platform string
	// Hides is whether the platform takes a window off the screen when the app asks for it:
	// HiddenTrayYes on the desktops, HiddenTrayNo on Android, iOS and the web, which have no such
	// windows; empty when the runner expects nothing.
	Hides string
	// Focused is whether the window had the focus when it was asked to minimize.
	Focused string
	// Minimized is what IsMinimized answered right after SetMinimized(true).
	Minimized string
	// Hidden is whether the app was hidden after SetHidden(true): the lifecycle state of the app is
	// hidden, and the platform gives it no frame.
	Hidden string
	// Built is whether the tree was built with the state that changed while the window was hidden,
	// in the time the runner waited.
	Built string
}

// HiddenTrayWord is the word of a report for a fact.
func HiddenTrayWord(so bool) string {
	if so {
		return HiddenTrayYes
	}
	return HiddenTrayNo
}

// Problems checks the report and returns what is wrong, one line for each finding; none when the
// window counted as minimized right after the app asked for it, the platform hid the window where it
// hides windows (and only there), and the tree was built with the state that changed meanwhile.
func (r HiddenTrayReport) Problems() []string {
	if r == (HiddenTrayReport{}) {
		return []string{"no report: the reproduction did not run"}
	}
	var out []string
	if r.Minimized != HiddenTrayYes {
		out = append(out, fmt.Sprintf("IsMinimized answered %q right after SetMinimized(true) on %s (the window had the focus: %s)", r.Minimized, r.Platform, r.Focused))
	}
	switch {
	case r.Hides == HiddenTrayYes && r.Hidden != HiddenTrayYes:
		out = append(out, fmt.Sprintf("the app was not hidden after SetHidden(true) on %s, which hides windows", r.Platform))
	case r.Hides == HiddenTrayNo && r.Hidden != HiddenTrayNo:
		out = append(out, fmt.Sprintf("the app was hidden after SetHidden(true) on %s, which has no windows to hide", r.Platform))
	}
	if r.Built != HiddenTrayYes {
		out = append(out, fmt.Sprintf("a change of the state was not built while the window was hidden on %s (hidden: %s): the tray keeps what it said", r.Platform, r.Hidden))
	}
	return out
}

// hiddenTrayLine is the format of the line of the report: its prefix says what the line is, so that
// it is found in the output of an app among others.
const hiddenTrayLine = HiddenTrayName + ": platform %s hides %s focused %s minimized %s hidden %s built %s"

// Lines returns the report as text, one line, for an app on a device to write into its output.
func (r HiddenTrayReport) Lines() []string {
	word := func(s string) string {
		if s == "" {
			return "-"
		}
		return strings.ReplaceAll(s, " ", "_")
	}
	return []string{fmt.Sprintf(hiddenTrayLine, word(r.Platform), word(r.Hides), word(r.Focused), word(r.Minimized), word(r.Hidden), word(r.Built))}
}

// ParseHiddenTray reads a report from the lines of an app's output; lines that are not of the report
// are passed over, and the last line of the report counts. It fails with IssueReportInvalid for a
// line of the report that does not read.
func ParseHiddenTray(lines []string) (HiddenTrayReport, error) {
	var rep HiddenTrayReport
	text := func(s string) string {
		if s == "-" {
			return ""
		}
		return strings.ReplaceAll(s, "_", " ")
	}
	for _, line := range lines {
		at := strings.Index(line, HiddenTrayName+": platform ")
		if at < 0 {
			continue
		}
		var p, hides, focused, minimized, hidden, built string
		if _, err := fmt.Sscanf(line[at:], hiddenTrayLine, &p, &hides, &focused, &minimized, &hidden, &built); err != nil {
			return HiddenTrayReport{}, errors.NewErr(TagIssueReportInvalid, err).SetMetadata("line", line)
		}
		rep = HiddenTrayReport{Platform: text(p), Hides: text(hides), Focused: text(focused), Minimized: text(minimized), Hidden: text(hidden), Built: text(built)}
	}
	return rep, nil
}
