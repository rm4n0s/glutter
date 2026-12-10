package videotest

import (
	"fmt"
	"strings"
	"testing"
)

// goodLines are the lines of a run that passes: frames that follow the position and the clock, the seek, the end and the loop.
func goodLines(end int) []string {
	var lines []string
	for n := range 30 {
		ms := n * 1000 / FPS
		lines = append(lines, fmt.Sprintf("FRAME %d %d %d", ms, ms, n))
	}
	return append(lines, "SEEK 45 45", fmt.Sprintf("ENDED %d", end), "LOOPED 2")
}

// TestProblems checks what Problems finds in the lines of a Script: nothing in a good run, the end that is short of the last
// frame unless the tolerance allows it (Wine's), a seek that lands elsewhere, and a loop that did not start again.
func TestProblems(t *testing.T) {
	tol := Tolerance{LagMin: -1.5, LagMax: 5, EarlyMs: 150, LateMs: 400, MinDistinct: 15}
	wine := tol
	wine.EndShort = 1
	tests := []struct {
		name  string
		lines []string
		tol   Tolerance
		want  string // a part of the one problem; "" for none
	}{
		{"good", goodLines(Frames - 1), tol, ""},
		{"end short of the last frame", goodLines(Frames - 2), tol, "at the end the window shows 58"},
		{"end short of the last frame under Wine", goodLines(Frames - 2), wine, ""},
		{"end two short under Wine", goodLines(Frames - 3), wine, "at the end the window shows 57"},
		{"seek elsewhere", append(goodLines(Frames - 1)[:30], "SEEK 45 47", "ENDED 59", "LOOPED 1"), tol, "after the seek to frame 45 the window shows 47"},
		{"no loop", goodLines(Frames - 1)[:32], tol, "did not start again"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := Problems(tt.lines, tt.tol)
			switch {
			case tt.want == "" && len(got) != 0:
				t.Errorf("problems %q, want none", got)
			case tt.want != "" && (len(got) != 1 || !strings.Contains(got[0], tt.want)):
				t.Errorf("problems %q, want one with %q", got, tt.want)
			}
		})
	}
}
