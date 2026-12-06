package painting

import (
	"reflect"
	"sync"
	"testing"

	"github.com/rm4n0s/glutter/foundation"
	"github.com/rm4n0s/glutter/ui"
)

// TestATextStyleKeepsItsEngineStyles: GetTextStyle and GetParagraphStyle give the style they
// gave the last time when they are asked again with the same, and a style equal to a new one
// when they are asked with something else (step 73.4).
func TestATextStyleKeepsItsEngineStyles(t *testing.T) {
	newStyle := func() *TextStyle {
		return NewTextStyle(TextStyleOpts{FontSize: foundation.Some(14.0), Color: foundation.Some(ui.NewColor(0xFF202020)), Height: foundation.Some(1.2)})
	}
	textTests := []struct {
		name   string
		first  TextScaler
		second TextScaler
		same   bool
	}{
		{"no scaler twice", nil, nil, true},
		{"no scaler and no scaling", nil, TextScalerNoScaling, true},
		{"two scalers of one factor", NewTextScalerLinear(1.5), NewTextScalerLinear(1.5), true},
		{"another factor", NewTextScalerLinear(1.5), NewTextScalerLinear(2), false},
	}
	for _, tt := range textTests {
		t.Run("text style, "+tt.name, func(t *testing.T) {
			s := newStyle()
			a := s.GetTextStyle(GetTextStyleOpts{TextScaler: tt.first})
			b := s.GetTextStyle(GetTextStyleOpts{TextScaler: tt.second})
			if (a == b) != tt.same {
				t.Errorf("the second style is the first: %v, want %v", a == b, tt.same)
			}
			fresh := newStyle().GetTextStyle(GetTextStyleOpts{TextScaler: tt.second})
			if !reflect.DeepEqual(b.Options(), fresh.Options()) {
				t.Errorf("the kept style differs from a new one:\n%+v\n%+v", b.Options(), fresh.Options())
			}
		})
	}
	paraTests := []struct {
		name   string
		second GetParagraphStyleOpts
		same   bool
	}{
		{"the same options", GetParagraphStyleOpts{TextAlign: ui.TextAlignStart, TextDirection: ui.TextDirectionLTR, MaxLines: foundation.Some(1)}, true},
		{"another alignment", GetParagraphStyleOpts{TextAlign: ui.TextAlignLeft, TextDirection: ui.TextDirectionLTR, MaxLines: foundation.Some(1)}, false},
		{"another direction", GetParagraphStyleOpts{TextAlign: ui.TextAlignStart, TextDirection: ui.TextDirectionRTL, MaxLines: foundation.Some(1)}, false},
		{"no limit of lines", GetParagraphStyleOpts{TextAlign: ui.TextAlignStart, TextDirection: ui.TextDirectionLTR}, false},
		{"an ellipsis", GetParagraphStyleOpts{TextAlign: ui.TextAlignStart, TextDirection: ui.TextDirectionLTR, MaxLines: foundation.Some(1), Ellipsis: "…"}, false},
		{"a scaler", GetParagraphStyleOpts{TextAlign: ui.TextAlignStart, TextDirection: ui.TextDirectionLTR, MaxLines: foundation.Some(1), TextScaler: NewTextScalerLinear(2)}, false},
		{"another font size", GetParagraphStyleOpts{TextAlign: ui.TextAlignStart, TextDirection: ui.TextDirectionLTR, MaxLines: foundation.Some(1), FontSize: foundation.Some(20.0)}, false},
		{"a strut, never kept", GetParagraphStyleOpts{TextAlign: ui.TextAlignStart, TextDirection: ui.TextDirectionLTR, MaxLines: foundation.Some(1), StrutStyle: NewStrutStyle(StrutStyleOpts{FontSize: foundation.Some(10.0)})}, false},
	}
	for _, tt := range paraTests {
		t.Run("paragraph style, "+tt.name, func(t *testing.T) {
			s := newStyle()
			a := s.GetParagraphStyle(GetParagraphStyleOpts{TextAlign: ui.TextAlignStart, TextDirection: ui.TextDirectionLTR, MaxLines: foundation.Some(1)})
			b := s.GetParagraphStyle(tt.second)
			if (a == b) != tt.same {
				t.Errorf("the second style is the first: %v, want %v", a == b, tt.same)
			}
			fresh := newStyle().GetParagraphStyle(tt.second)
			if !reflect.DeepEqual(b.Options(), fresh.Options()) {
				t.Errorf("the kept style differs from a new one:\n%+v\n%+v", b.Options(), fresh.Options())
			}
		})
	}
}

// TestACopyOfATextStyleDoesNotTakeItsEngineStyles: a struct copied from a style, then changed,
// makes engine styles of its own, though it copied the kept ones.
func TestACopyOfATextStyleDoesNotTakeItsEngineStyles(t *testing.T) {
	tests := []struct {
		name   string
		change func(s *TextStyle)
	}{
		{"another color", func(s *TextStyle) { s.Color = foundation.Some(ui.NewColor(0xFFFF0000)) }},
		{"another size", func(s *TextStyle) { s.FontSize = foundation.Some(30.0) }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := NewTextStyle(TextStyleOpts{FontSize: foundation.Some(14.0), Color: foundation.Some(ui.NewColor(0xFF202020))})
			ts := s.GetTextStyle()
			ps := s.GetParagraphStyle(GetParagraphStyleOpts{TextDirection: ui.TextDirectionLTR})
			c := new(TextStyle)
			copyTextStyleForTest(c, s)
			tt.change(c)
			if c.GetTextStyle() == ts {
				t.Error("the copy took the text style of the style it was copied from")
			}
			if c.GetParagraphStyle(GetParagraphStyleOpts{TextDirection: ui.TextDirectionLTR}) == ps {
				t.Error("the copy took the paragraph style of the style it was copied from")
			}
		})
	}
}

// copyTextStyleForTest copies a style field by field, the kept engine styles included, as a
// struct copy would (which vet does not allow, for the atomic pointers).
func copyTextStyleForTest(dst, src *TextStyle) {
	dst.Inherit, dst.Color, dst.FontSize, dst.FontFamily = src.Inherit, src.Color, src.FontSize, src.FontFamily
	dst.engineText.Store(src.engineText.Load())
	dst.engineParagraph.Store(src.engineParagraph.Load())
}

// TestTextStylesSharedByGoroutines: the bindings of several goroutines may share a style; each
// gets the engine styles of what it asks for (run with -race).
func TestTextStylesSharedByGoroutines(t *testing.T) {
	tests := []struct {
		name    string
		factors []float64
	}{
		{"one scaler", []float64{1, 1, 1, 1}},
		{"a scaler each", []float64{1, 1.5, 2, 3}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := NewTextStyle(TextStyleOpts{FontSize: foundation.Some(10.0)})
			var wg sync.WaitGroup
			bad := make([]bool, len(tt.factors))
			for i, f := range tt.factors {
				wg.Add(1)
				go func() {
					defer wg.Done()
					scaler := NewTextScalerLinear(f)
					for range 2000 {
						size := s.GetTextStyle(GetTextStyleOpts{TextScaler: scaler}).Options().FontSize
						para := s.GetParagraphStyle(GetParagraphStyleOpts{TextScaler: scaler}).Options().FontSize
						if size == nil || *size != 10*f || para == nil || *para != 10*f {
							bad[i] = true
						}
					}
				}()
			}
			wg.Wait()
			for i, b := range bad {
				if b {
					t.Errorf("goroutine %d got the size of another scaler", i)
				}
			}
		})
	}
}
