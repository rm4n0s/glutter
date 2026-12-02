package issues

import (
	"strings"
	"testing"

	"github.com/rm4n0s/errors"
)

func TestSoftwareAdapterProblems(t *testing.T) {
	tests := []struct {
		name   string
		report SoftwareAdapterReport
		want   []string // a part of each problem, in order; none for a good report
	}{
		{"auto on SwiftShader goes on to WebGL 2", SoftwareAdapterReport{"webgl", "google swiftshader", true, false}, nil},
		{"WebGPU by name keeps SwiftShader", SoftwareAdapterReport{"webgpu", "google swiftshader", true, true}, nil},
		{"auto on a GPU keeps WebGPU", SoftwareAdapterReport{"webgpu", "amd rdna-3", false, false}, nil},
		{"auto without an adapter", SoftwareAdapterReport{Renderer: "webgl"}, nil},
		{"no report", SoftwareAdapterReport{}, []string{"no report"}},
		{"the issue: auto keeps SwiftShader", SoftwareAdapterReport{"webgpu", "google swiftshader", true, false},
			[]string{`auto kept the WebGPU adapter "google swiftshader", which draws on the CPU`}},
		{"WebGPU by name replaced", SoftwareAdapterReport{"webgl", "google swiftshader", true, true},
			[]string{"WebGPU was asked for by name, and the page ended with webgl"}},
		{"no canvas", SoftwareAdapterReport{Adapter: "google swiftshader", Software: true}, []string{"the page ended with no renderer"}},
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

func TestSoftwareAdapterReportIsReadBackFromItsLines(t *testing.T) {
	tests := []SoftwareAdapterReport{
		{"webgl", "google swiftshader", true, false},
		{"webgpu", `amd rdna-3 "quoted" name_with_underscores`, false, true},
		{"", "", false, false},
	}
	for _, rep := range tests {
		lines := append([]string{"level=INFO msg=\"renderer chosen\"", "page: " + SoftwareAdapterName + " starts"}, rep.Lines()...)
		got, err := ParseSoftwareAdapter(lines)
		if err != nil {
			t.Fatal(err)
		}
		if got != rep {
			t.Errorf("read back %+v from %q, want %+v", got, lines, rep)
		}
	}
	if none, err := ParseSoftwareAdapter([]string{"nothing of the report"}); err != nil || none != (SoftwareAdapterReport{}) {
		t.Errorf("no report read back as %+v, %v", none, err)
	}
}

func TestParseSoftwareAdapterRejectsALineThatDoesNotRead(t *testing.T) {
	tests := []struct {
		name string
		line string
	}{
		{"cut short", `software-adapter: renderer webgl adapter "google swiftshader"`},
		{"an adapter that is not quoted", "software-adapter: renderer webgl adapter google software true byname false"},
		{"not a bool", `software-adapter: renderer webgl adapter "x" software maybe byname false`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := ParseSoftwareAdapter([]string{tt.line})
			appErr, ok := errors.FromError(err)
			if !ok {
				t.Fatalf("expected *errors.Error, got %T (%v)", err, err)
			}
			if !appErr.HasRoute("ParseSoftwareAdapter." + TagIssueReportInvalid) {
				t.Errorf("unexpected failure path: %s", appErr.Route())
			}
			if appErr.Metadata["line"] != tt.line {
				t.Errorf("metadata: %v", appErr.Metadata)
			}
		})
	}
}
