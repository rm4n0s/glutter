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

// TestABuilderTakesTheStylesItInternedBefore: a paragraph style and a text style keep the styles
// that a builder resolved and interned with them, for the table of the builder and the parent
// they were resolved under: a builder of another table, or under another parent, resolves them
// again, and a style with paints of its own is resolved every time (step 73.4).
func TestABuilderTakesTheStylesItInternedBefore(t *testing.T) {
	tests := []struct {
		name      string
		pushed    func(s *TextStyle) *TextStyle // the style pushed under the one of the test, or nil
		paint     bool                          // the style of the test has a foreground
		otherTabl bool                          // the second paragraph is built by a factory of another table
		kept      bool                          // the second paragraph takes the styles of the first
	}{
		{"the same table", nil, false, false, true},
		{"another table", nil, false, true, false},
		{"a foreground", nil, true, false, false},
		{"under another parent", func(*TextStyle) *TextStyle { return NewTextStyle(TextStyleOpts{LetterSpacing: Ptr(2.0)}) }, false, false, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			o := TextStyleOpts{FontSize: Ptr(14.0)}
			if tt.paint {
				p := NewPaint()
				p.SetColor(NewColor(0xFF00FF00))
				o.Foreground = p
			} else {
				o.Color = Ptr(NewColor(0xFF202020))
			}
			style := NewTextStyle(o)
			para := NewParagraphStyle(ParagraphStyleOpts{FontSize: Ptr(12.0)})
			first := &tablingFactory{table: NewTextStyleTable()}
			build := func(f *tablingFactory, parent *TextStyle) (base, run *ResolvedTextStyle) {
				b := NewParagraphBuilder(f, para)
				if parent != nil {
					b.PushStyle(parent)
				}
				b.PushStyle(style)
				b.AddText("x")
				base = b.stack[0]
				b.Build()
				return base, f.got.Runs[0].Style
			}
			base1, run1 := build(first, nil)
			second := first
			if tt.otherTabl {
				second = &tablingFactory{table: NewTextStyleTable()}
			}
			var parent *TextStyle
			if tt.pushed != nil {
				parent = tt.pushed(style)
			}
			base2, run2 := build(second, parent)
			if tt.pushed == nil {
				if got := base1 == base2 && run1 == run2; got != tt.kept {
					t.Errorf("the second paragraph took the styles of the first: %v, want %v", got, tt.kept)
				}
			} else if run1 == run2 {
				t.Error("a style pushed under another parent took the style resolved under the first")
			}
			// What a builder takes is what it would resolve.
			want := style.Resolve(*second.table.Intern(ptrTo(para.BaseTextStyle())))
			if parent != nil {
				p := parent.Resolve(para.BaseTextStyle())
				want = style.Resolve(p)
			}
			if !tt.paint && !sameStyle(run2, &want) { // a foreground resolves to a copy of its paint each time
				t.Errorf("the style of the second paragraph is not the one resolved:\n%+v\n%+v", *run2, want)
			}
		})
	}
}

func ptrTo[T any](v T) *T { return &v }
