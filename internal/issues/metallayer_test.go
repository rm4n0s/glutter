package issues

import (
	"reflect"
	"strings"
	"testing"

	"github.com/rm4n0s/errors"
)

// goodMetalLayerStates are the states of a swap chain that follows its view: a phone that turns.
func goodMetalLayerStates(mask uint64) []MetalLayerState {
	return []MetalLayerState{
		{DrawableW: 1170, DrawableH: 2532, ViewW: 1170, ViewH: 2532, LayerW: 1170, LayerH: 2532, Mask: mask},
		{DrawableW: 2532, DrawableH: 1170, ViewW: 2532, ViewH: 1170, LayerW: 2532, LayerH: 1170, Mask: mask},
	}
}

func TestMetalLayerProblems(t *testing.T) {
	stale := goodMetalLayerStates(0)
	stale[1].LayerW, stale[1].LayerH = 1170, 2532
	small := goodMetalLayerStates(18)
	small[0].DrawableW = 100
	tests := []struct {
		name string
		rep  MetalLayerReport
		want []string // a part of each problem, in order; none for a good report
	}{
		{"iOS with the fix", MetalLayerReport{Platform: "ios", States: goodMetalLayerStates(0)}, nil},
		{"macOS, which autoresizes", MetalLayerReport{Platform: "macos", States: goodMetalLayerStates(18)}, nil},
		{"iOS with an autoresizing mask (the issue)", MetalLayerReport{Platform: "ios", States: goodMetalLayerStates(18)},
			[]string{"configure 0 the layer has the autoresizing mask 18", "configure 1 the layer has the autoresizing mask 18"}},
		{"a layer that keeps its first size", MetalLayerReport{Platform: "ios", States: stale},
			[]string{"after configure 1 the layer is 1170x2532, but its view is 2532x1170"}},
		{"drawables of another size", MetalLayerReport{Platform: "macos", States: small},
			[]string{"after configure 0 the drawables are 100x2532"}},
		{"a view that never changed", MetalLayerReport{Platform: "ios", States: goodMetalLayerStates(0)[:1]},
			[]string{"the view never changed its size"}},
		{"no configure", MetalLayerReport{Platform: "ios"}, []string{"the swap chain was not configured"}},
		{"another platform", MetalLayerReport{Platform: "linux", States: goodMetalLayerStates(0)},
			[]string{`the platform "linux" does not draw into a CAMetalLayer`}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := tt.rep.Problems()
			if len(got) != len(tt.want) {
				t.Fatalf("problems %q, want %d", got, len(tt.want))
			}
			for i, w := range tt.want {
				if !strings.Contains(got[i], w) {
					t.Errorf("problem %d is %q, want it to contain %q", i, got[i], w)
				}
			}
		})
	}
}

func TestMetalLayerReportIsReadBackFromItsLines(t *testing.T) {
	rep := MetalLayerReport{Platform: "ios", States: goodMetalLayerStates(0)}
	lines := append([]string{"ios: something else", "app: " + MetalLayerName + " starts"}, rep.Lines()...)
	got, err := ParseMetalLayer(lines)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, rep) {
		t.Errorf("read back %+v, want %+v", got, rep)
	}
	if empty, err := ParseMetalLayer(MetalLayerReport{}.Lines()); err != nil || len(empty.States) != 0 {
		t.Errorf("an empty report read back as %+v, %v", empty, err)
	}
}

func TestParseMetalLayerRejectsALineThatDoesNotRead(t *testing.T) {
	tests := []struct {
		name string
		line string
	}{
		{"cut short", "metal-layer: platform ios drawable 10x20"},
		{"a number that is not one", "metal-layer: platform ios drawable ten x20 view 10x20 layer 10x20 mask 0"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := ParseMetalLayer([]string{tt.line})
			appErr, ok := errors.FromError(err)
			if !ok {
				t.Fatalf("expected *errors.Error, got %T (%v)", err, err)
			}
			if !appErr.HasRoute("ParseMetalLayer." + TagIssueReportInvalid) {
				t.Errorf("unexpected failure path: %s", appErr.Route())
			}
			if appErr.Metadata["line"] != tt.line {
				t.Errorf("metadata: %v", appErr.Metadata)
			}
		})
	}
}
