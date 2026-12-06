package widgets

import (
	"testing"

	"github.com/rm4n0s/glutter/foundation"
	"github.com/rm4n0s/glutter/painting"
)

// ownerContext is a BuildContext that has only a build owner, which is all that
// mergedTextStyle asks of it.
type ownerContext struct {
	BuildContext
	o *BuildOwner
}

func (c ownerContext) Owner() *BuildOwner { return c.o }

// TestMergedTextStylesAreKeptForTwoFrames: a merge of two text styles is the same style when a
// Text of this frame or of the frame before asked for it, and is forgotten otherwise, with the
// engine styles it keeps (step 73.4: the merges of the pages that a leak test took down were
// kept until 256 had been made).
func TestMergedTextStylesAreKeptForTwoFrames(t *testing.T) {
	tests := []struct {
		name string
		// asked says, for each frame after the first merge, whether a Text asks for it then.
		asked []bool
		same  bool
	}{
		{"in the same frame", nil, true},
		{"in the next frame", []bool{true}, true},
		{"after a frame without it", []bool{false, true}, false},
		{"asked in every frame", []bool{true, true, true, true, true}, true},
		{"asked, then a frame without it", []bool{true, true, false, true}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			o := NewBuildOwner()
			bc := ownerContext{o: o}
			base := painting.NewTextStyle(painting.TextStyleOpts{FontSize: foundation.Some(14.0)})
			style := painting.NewTextStyle(painting.TextStyleOpts{Inherit: foundation.Some(true), FontSize: foundation.Some(20.0)})
			first := mergedTextStyle(bc, base, style)
			last := first
			for _, ask := range tt.asked {
				o.FinalizeTree()
				if ask {
					last = mergedTextStyle(bc, base, style)
				}
			}
			if len(tt.asked) == 0 {
				last = mergedTextStyle(bc, base, style)
			}
			if (last == first) != tt.same {
				t.Errorf("the last merge is the first: %v, want %v", last == first, tt.same)
			}
			if got := last.FontSize; got != foundation.Some(20.0) {
				t.Errorf("the merged font size is %v, want 20", got)
			}
		})
	}
}
