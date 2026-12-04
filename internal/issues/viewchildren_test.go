package issues

import (
	"reflect"
	"strings"
	"testing"

	"github.com/rm4n0s/errors"
)

// viewChildrenReport is a report whose steps all have the answer, but for those of other.
func viewChildrenReport(pick string, other map[string]string) ViewChildrenReport {
	rep := ViewChildrenReport{Platform: "linux-wayland", Device: "llvmpipe (LLVM 21, 256 bits)"}
	for _, s := range ViewChildrenSteps() {
		p := pick
		if o, ok := other[s.Name]; ok {
			p = o
		}
		rep.Steps = append(rep.Steps, ViewChildrenStep{Name: s.Name, Pick: p})
	}
	return rep
}

func TestViewChildrenProblems(t *testing.T) {
	short := viewChildrenReport(ViewChildrenHit, nil)
	short.Steps = short.Steps[:len(short.Steps)-1]
	swapped := viewChildrenReport(ViewChildrenHit, nil)
	swapped.Steps[1].Name = "other"
	tests := []struct {
		name   string
		report ViewChildrenReport
		want   []string // a part of each problem, in order; none for a good report
	}{
		{"the fixed view", viewChildrenReport(ViewChildrenHit, nil), nil},
		{"no report", ViewChildrenReport{}, []string{"no report"}},
		{"the issue", viewChildrenReport(ViewChildrenHit, map[string]string{"one-child": "PickUnavailable", "two-children": "PickUnavailable"}),
			[]string{`after the step one-child the pick was answered with "PickUnavailable"`, "after the step two-children"}},
		{"a view that does not draw", viewChildrenReport(ViewChildrenHit, map[string]string{"axes": ViewChildrenSilent}), []string{"after the step axes"}},
		{"a step that did not run", short, []string{"the step navigation did not run"}},
		{"another step", swapped, []string{`step 1 is "other", want "one-child"`}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := tt.report.Problems()
			if len(got) != len(tt.want) {
				t.Fatalf("problems = %q, want %d like %q", got, len(tt.want), tt.want)
			}
			for i := range got {
				if !strings.Contains(got[i], tt.want[i]) {
					t.Errorf("problem %d = %q, want a part %q", i, got[i], tt.want[i])
				}
			}
		})
	}
}

func TestViewChildrenReportIsReadBackFromItsLines(t *testing.T) {
	for _, rep := range []ViewChildrenReport{
		viewChildrenReport(ViewChildrenHit, map[string]string{"axes": "PickUnavailable"}),
		{Platform: "web"},
	} {
		lines := append([]string{"I/Glutter: something else", "app: " + ViewChildrenName + " starts"}, rep.Lines()...)
		got, err := ParseViewChildren(lines)
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(got, rep) {
			t.Errorf("read back %+v, want %+v", got, rep)
		}
	}
}

func TestParseViewChildrenRejectsALineThatDoesNotRead(t *testing.T) {
	for _, line := range []string{"view-children: platform web", "view-children: step axes pick"} {
		t.Run(line, func(t *testing.T) {
			_, err := ParseViewChildren([]string{line})
			appErr, ok := errors.FromError(err)
			if !ok {
				t.Fatalf("expected *errors.Error, got %T (%v)", err, err)
			}
			if !appErr.HasRoute("ParseViewChildren." + TagIssueReportInvalid) {
				t.Errorf("unexpected failure path: %s", appErr.Route())
			}
			if appErr.Metadata["line"] != line {
				t.Errorf("metadata: %v", appErr.Metadata)
			}
		})
	}
}
