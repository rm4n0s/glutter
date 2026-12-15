package material_test

import (
	"testing"

	"github.com/rm4n0s/glutter/foundation"
	"github.com/rm4n0s/glutter/gluttertest"
	. "github.com/rm4n0s/glutter/material"
	"github.com/rm4n0s/glutter/ui"
	"github.com/rm4n0s/glutter/widgets"
)

func TestIcons(t *testing.T) {
	tests := []struct {
		name   string
		icon   widgets.IconData
		code   int
		mirror bool
	}{
		{"add", Icons.Add(), 0xe047, false},
		{"menu", Icons.Menu(), 0xe3dc, false},
		{"arrow back mirrors", Icons.ArrowBack(), 0xe092, true},
		{"arrow forward mirrors", Icons.ArrowForward(), 0xe09b, true},
		{"home outlined", Icons.HomeOutlined(), 0xf107, false},
		{"astral code point", Icons.Onetwothree(), 0xf04b5, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.icon.CodePoint != tt.code || tt.icon.MatchTextDirection != tt.mirror || tt.icon.FontFamily != MaterialIconsFamily {
				t.Errorf("icon = %+v, want code %#x, mirror %v", tt.icon, tt.code, tt.mirror)
			}
		})
	}
}

func checkMaterialIconPixels(t *testing.T, opts gluttertest.Opts, wantPlus bool) {
	t.Helper()
	for _, tc := range []struct {
		name string
		data widgets.IconData
	}{
		{name: "named", data: Icons.Add()},
		{name: "runtime code point", data: widgets.NewIconData(0xe047, widgets.IconDataOpts{FontFamily: MaterialIconsFamily})},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ts := gluttertest.New(t, opts)
			icon := widgets.NewIcon(tc.data, widgets.IconOpts{
				Size: foundation.Some(48.0), Color: foundation.Some(ui.NewColor(0xFF000000)),
			})
			ts.PumpWidget(materialApp(nil, widgets.NewColoredBox(white, widgets.NewCenter(icon))))
			// Flutter's add glyph has a dark center and dark arms with light pixels
			// between them. The same code point in Google's repository is a square.
			dark := func(x, y int) bool { return pixel(ts, x, y).R < 128 }
			plus := dark(400, 300) && dark(400, 289) && dark(400, 311) && dark(389, 300) && dark(411, 300) && !dark(391, 291)
			if plus != wantPlus {
				t.Errorf("the add icon draws a plus = %v, want %v", plus, wantPlus)
			}
		})
	}
}
