package ui

import "testing"

// tablingFactory is a recordingFactory with a TextStyleTable.
type tablingFactory struct {
	recordingFactory
	table *TextStyleTable
}

func (f *tablingFactory) TextStyles() *TextStyleTable { return f.table }

// TestParagraphsOfOneStyleShareIt: the paragraphs that a factory with a TextStyleTable builds keep
// one copy of each style, and a style that differs in any field is a style of its own (step 72.6).
func TestParagraphsOfOneStyleShareIt(t *testing.T) {
	base := TextStyleOpts{FontSize: Ptr(14.0), Color: Ptr(NewColor(0xFF202020))}
	with := func(f func(o *TextStyleOpts)) *TextStyle {
		o := base
		f(&o)
		return NewTextStyle(o)
	}
	tests := []struct {
		name  string
		a, b  *TextStyle
		share bool
	}{
		{"the same style", NewTextStyle(base), NewTextStyle(base), true},
		{"another color", NewTextStyle(base), with(func(o *TextStyleOpts) { o.Color = Ptr(NewColor(0xFF202021)) }), false},
		{"another size", NewTextStyle(base), with(func(o *TextStyleOpts) { o.FontSize = Ptr(14.5) }), false},
		{"another family", NewTextStyle(base), with(func(o *TextStyleOpts) { o.FontFamily = "Serif" }), false},
		{"other shadows", NewTextStyle(base), with(func(o *TextStyleOpts) { o.Shadows = []Shadow{{BlurRadius: 2}} }), false},
		{"other features", NewTextStyle(base), with(func(o *TextStyleOpts) { o.FontFeatures = []FontFeature{{Feature: "smcp", Value: 1}} }), false},
		{"a word spacing", NewTextStyle(base), with(func(o *TextStyleOpts) { o.WordSpacing = Ptr(2.0) }), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := &tablingFactory{table: NewTextStyleTable()}
			style := func(s *TextStyle) *ResolvedTextStyle {
				b := NewParagraphBuilder(f, NewParagraphStyle(ParagraphStyleOpts{}))
				b.PushStyle(s)
				b.AddText("x")
				b.Build()
				return f.got.Runs[0].Style
			}
			a, b := style(tt.a), style(tt.b)
			if shared := a == b; shared != tt.share {
				t.Errorf("the two paragraphs share their style: %v, want %v", shared, tt.share)
			}
			if a.FontSize != 14 {
				t.Errorf("the style kept is not the one pushed: size %v", a.FontSize)
			}
		})
	}
}

// TestATextStyleTableStartsAgainWhenFull: a table of styles that keep changing does not grow for
// ever, and the styles it gave out stay as they were.
func TestATextStyleTableStartsAgainWhenFull(t *testing.T) {
	table := NewTextStyleTable()
	first := table.Intern(&ResolvedTextStyle{FontSize: 1})
	for i := range 3 * maxTableStyles {
		table.Intern(&ResolvedTextStyle{FontSize: float64(i + 2)})
	}
	if table.n > maxTableStyles {
		t.Errorf("the table holds %d styles, more than %d", table.n, maxTableStyles)
	}
	if first.FontSize != 1 {
		t.Errorf("a style given out changed: size %v", first.FontSize)
	}
	if again := table.Intern(&ResolvedTextStyle{FontSize: 1}); again.FontSize != 1 {
		t.Errorf("the style made again has size %v", again.FontSize)
	}
}
