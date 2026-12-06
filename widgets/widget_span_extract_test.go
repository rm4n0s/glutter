package widgets_test

import (
	"testing"

	"github.com/rm4n0s/glutter/foundation"
	"github.com/rm4n0s/glutter/painting"
	. "github.com/rm4n0s/glutter/widgets"
)

// TestExtractWidgetsFromInlineSpanFindsTheWidgetSpans: the span of a Text, which has no children,
// gives no widget and allocates nothing for the walk (step 73.4); widget spans among children,
// at any depth, are found in order.
func TestExtractWidgetsFromInlineSpanFindsTheWidgetSpans(t *testing.T) {
	widget := func() InlineSpanWidget { return NewWidgetSpan(NewSizedBox(nil)) }
	tests := []struct {
		name string
		span painting.InlineSpan
		want int
	}{
		{"a text alone", painting.NewTextSpan(painting.TextSpanOpts{Text: foundation.Some("a text")}), 0},
		{"no text and no children", painting.NewTextSpan(), 0},
		{"children without widgets", painting.NewTextSpan(painting.TextSpanOpts{Children: []painting.InlineSpan{
			painting.NewTextSpan(painting.TextSpanOpts{Text: foundation.Some("a")}),
			painting.NewTextSpan(painting.TextSpanOpts{Text: foundation.Some("b")}),
		}}), 0},
		{"a widget among the children", painting.NewTextSpan(painting.TextSpanOpts{Children: []painting.InlineSpan{
			painting.NewTextSpan(painting.TextSpanOpts{Text: foundation.Some("a")}), widget(),
		}}), 1},
		{"widgets deeper down", painting.NewTextSpan(painting.TextSpanOpts{Children: []painting.InlineSpan{
			widget(), painting.NewTextSpan(painting.TextSpanOpts{Children: []painting.InlineSpan{widget(), widget()}}),
		}}), 3},
		{"a widget span alone", widget(), 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := len(ExtractWidgetsFromInlineSpan(tt.span, painting.TextScalerNoScaling)); got != tt.want {
				t.Errorf("%d widgets, want %d", got, tt.want)
			}
			if tt.want == 0 && len(tt.span.(*painting.TextSpan).Children) == 0 {
				if n := testing.AllocsPerRun(100, func() { ExtractWidgetsFromInlineSpan(tt.span, painting.TextScalerNoScaling) }); n != 0 {
					t.Errorf("the span of a text made %.0f allocations", n)
				}
			}
		})
	}
}

// InlineSpanWidget is what NewWidgetSpan returns, for the table above.
type InlineSpanWidget = *WidgetSpan
