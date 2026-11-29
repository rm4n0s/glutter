package issues

import (
	"reflect"
	"strings"
	"testing"

	"github.com/rm4n0s/errors"
)

func TestHiddenTrayProblems(t *testing.T) {
	good := HiddenTrayReport{Platform: "linux-wayland", Hides: HiddenTrayYes, Focused: HiddenTrayYes, Minimized: HiddenTrayYes, Hidden: HiddenTrayYes, Built: HiddenTrayYes}
	with := func(change func(r *HiddenTrayReport)) HiddenTrayReport {
		r := good
		change(&r)
		return r
	}
	tests := []struct {
		name string
		rep  HiddenTrayReport
		// want are words of the problems, one for each; none for a report that is right.
		want []string
	}{
		{"a desktop: hidden, built, minimized", good, nil},
		{"a window without the focus", with(func(r *HiddenTrayReport) { r.Focused = HiddenTrayNo }), nil},
		{"a phone: nothing to hide, built by its own frames", with(func(r *HiddenTrayReport) {
			r.Platform, r.Hides, r.Hidden = "android", HiddenTrayNo, HiddenTrayNo
		}), nil},
		{"a runner that expects nothing of the platform", with(func(r *HiddenTrayReport) { r.Hides, r.Hidden = "", HiddenTrayNo }), nil},
		{"the issue: not built while hidden", with(func(r *HiddenTrayReport) { r.Built = HiddenTrayNo }), []string{"was not built while the window was hidden"}},
		{"the issue: not minimized right after the request", with(func(r *HiddenTrayReport) { r.Minimized = HiddenTrayNo }), []string{"IsMinimized answered"}},
		{"both", with(func(r *HiddenTrayReport) { r.Built, r.Minimized = HiddenTrayNo, HiddenTrayNo }),
			[]string{"IsMinimized answered", "was not built while the window was hidden"}},
		{"a desktop that did not hide the window", with(func(r *HiddenTrayReport) { r.Hidden = HiddenTrayNo }), []string{"was not hidden after SetHidden(true)"}},
		{"a phone that hid the app", with(func(r *HiddenTrayReport) { r.Platform, r.Hides = "android", HiddenTrayNo }), []string{"which has no windows to hide"}},
		{"a run that stopped after the first step", HiddenTrayReport{Platform: "windows", Hides: HiddenTrayYes, Focused: HiddenTrayYes, Minimized: HiddenTrayYes},
			[]string{"was not hidden after SetHidden(true)", "was not built while the window was hidden"}},
		{"a run that did nothing", HiddenTrayReport{Platform: "windows", Hides: HiddenTrayYes},
			[]string{"IsMinimized answered", "was not hidden after SetHidden(true)", "was not built while the window was hidden"}},
		{"no report", HiddenTrayReport{}, []string{"no report"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := tt.rep.Problems()
			if len(got) != len(tt.want) {
				t.Fatalf("problems %q, want %d of them", got, len(tt.want))
			}
			for i, want := range tt.want {
				if !strings.Contains(got[i], want) {
					t.Errorf("problem %d is %q, want it to say %q", i, got[i], want)
				}
			}
		})
	}
}

func TestHiddenTrayWord(t *testing.T) {
	if HiddenTrayWord(true) != HiddenTrayYes || HiddenTrayWord(false) != HiddenTrayNo {
		t.Errorf("the words are %q and %q", HiddenTrayWord(true), HiddenTrayWord(false))
	}
}

func TestHiddenTrayReportIsReadBackFromItsLines(t *testing.T) {
	tests := []struct {
		name string
		rep  HiddenTrayReport
	}{
		{"a desktop", HiddenTrayReport{Platform: "linux-x11", Hides: HiddenTrayYes, Focused: HiddenTrayNo, Minimized: HiddenTrayYes, Hidden: HiddenTrayYes, Built: HiddenTrayYes}},
		{"a phone", HiddenTrayReport{Platform: "android", Hides: HiddenTrayNo, Focused: HiddenTrayYes, Minimized: HiddenTrayYes, Hidden: HiddenTrayNo, Built: HiddenTrayYes}},
		{"a run that stopped early", HiddenTrayReport{Platform: "web", Hides: HiddenTrayNo}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// The lines of an app's output have a time and other lines around them.
			lines := []string{"2026/11/29 12:00:00 starting"}
			for _, l := range tt.rep.Lines() {
				lines = append(lines, "2026/11/29 12:00:01 "+l)
			}
			lines = append(lines, DoneLine)
			got, err := ParseHiddenTray(lines)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, tt.rep) {
				t.Errorf("read back %+v, want %+v", got, tt.rep)
			}
		})
	}
	t.Run("the last line of the report counts", func(t *testing.T) {
		first := HiddenTrayReport{Platform: "windows", Hides: HiddenTrayYes, Built: HiddenTrayNo}
		last := HiddenTrayReport{Platform: "windows", Hides: HiddenTrayYes, Built: HiddenTrayYes}
		got, err := ParseHiddenTray(append(first.Lines(), last.Lines()...))
		if err != nil || got != last {
			t.Errorf("read back %+v, %v; want the last report", got, err)
		}
	})
	t.Run("no line of the report", func(t *testing.T) {
		got, err := ParseHiddenTray([]string{"nothing", DoneLine})
		if err != nil || got != (HiddenTrayReport{}) {
			t.Errorf("read %+v, %v from lines without a report", got, err)
		}
	})
}

func TestParseHiddenTrayRejectsALineThatDoesNotRead(t *testing.T) {
	tests := []struct {
		name string
		line string
	}{
		{"cut short", "hidden-tray: platform windows hides yes focused yes"},
		{"another word", "hidden-tray: platform windows hides yes focus yes minimized yes hidden yes built yes"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := ParseHiddenTray([]string{tt.line})
			appErr, ok := errors.FromError(err)
			if !ok {
				t.Fatalf("expected *errors.Error, got %T (%v)", err, err)
			}
			if !appErr.HasRoute("ParseHiddenTray." + TagIssueReportInvalid) {
				t.Errorf("unexpected failure path: %s", appErr.Route())
			}
			if appErr.Metadata["line"] != tt.line {
				t.Errorf("metadata: %v", appErr.Metadata)
			}
		})
	}
}
