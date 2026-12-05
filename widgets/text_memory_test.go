package widgets_test

import (
	"os"
	"path/filepath"
	"runtime/pprof"
	"strconv"
	"testing"

	"github.com/rm4n0s/glutter/foundation"
	"github.com/rm4n0s/glutter/gluttertest"
	"github.com/rm4n0s/glutter/internal/leaktest"
	"github.com/rm4n0s/glutter/painting"
	"github.com/rm4n0s/glutter/ui"
	. "github.com/rm4n0s/glutter/widgets"
)

// shortTextBudget is the most bytes that a short Text on the screen may keep: its widgets,
// elements, render objects, painter, paragraph and its part of the picture. Step 72.6 brought it
// from 10,644 bytes (72 objects) to 5,929 (50): no semantics configuration for each render object
// when no semantics are asked for, the small sets of the dependencies without a map, and one copy
// of each text style for all the paragraphs (ui.TextStyleTable). The budget is that plus a tenth.
const shortTextBudget = 6520

// shortTexts is a grid of n Texts of one or two characters, a hundred to a row, as the
// benchmark's scene of 2,000 texts (benchmarks/ui, "static").
func shortTexts(n int) Widget {
	style := painting.NewTextStyle(painting.TextStyleOpts{FontSize: foundation.Some(14.0), Color: foundation.Some(ui.NewColor(0xFF202020))})
	var rows []Widget
	for r := 0; r*100 < n; r++ {
		var cells []Widget
		for c := 0; c < 100 && r*100+c < n; c++ {
			cells = append(cells, NewSizedBox(NewText(strconv.Itoa((r*100+c)%100), TextOpts{Style: style, MaxLines: foundation.Some(1)}),
				SizedBoxOpts{Width: foundation.Some(24.0), Height: foundation.Some(19.0)}))
		}
		rows = append(rows, NewRow(cells))
	}
	return NewDirectionality(ui.TextDirectionLTR, NewColumn(rows))
}

// shortTextBytes is the bytes that each of n short Texts keeps, from the live heap with the tree of
// n texts drawn against the same window with none. With TEXT_MEMORY_PROFILE set to a directory, it
// writes the heap profiles of the two (go tool pprof -sample_index=inuse_space -base none.pb.gz
// <test binary> texts.pb.gz).
func shortTextBytes(t *testing.T, n int) float64 {
	ts := gluttertest.New(t, gluttertest.Opts{Size: ui.Size{Width: 2400, Height: 1900}, DiscardScenes: true})
	profile := func(name string) {
		dir := os.Getenv("TEXT_MEMORY_PROFILE")
		if dir == "" {
			return
		}
		f, err := os.Create(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		if err := pprof.Lookup("heap").WriteTo(f, 0); err != nil {
			t.Fatal(err)
		}
		if err := f.Close(); err != nil {
			t.Fatal(err)
		}
	}
	measure := func(w Widget, name string) leaktest.Stats {
		ts.PumpWidget(w)
		ts.Pump()
		ts.ClearLogs()
		s := leaktest.Snapshot()
		profile(name)
		return s
	}
	none := measure(shortTexts(0), "none.pb.gz")
	texts := measure(shortTexts(n), "texts.pb.gz")
	per := (float64(texts.HeapAlloc) - float64(none.HeapAlloc)) / float64(n)
	t.Logf("%d short texts keep %.0f bytes each, %.1f objects each", n, per, (float64(texts.HeapObjects)-float64(none.HeapObjects))/float64(n))
	return per
}

// TestAShortTextKeepsLittle keeps the bytes that a short Text keeps within a budget (step 72.6).
func TestAShortTextKeepsLittle(t *testing.T) {
	if foundation.DebugMode {
		t.Skip("the budget is of a release build: a debug build keeps more for its checks")
	}
	if per := shortTextBytes(t, 10000); per > shortTextBudget {
		t.Errorf("a short text keeps %.0f bytes, over the budget of %d", per, shortTextBudget)
	}
}
