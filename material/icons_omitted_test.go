//go:build glutter_no_material_icons && !js

package material_test

import (
	"testing"

	"github.com/rm4n0s/glutter/gluttertest"
	"github.com/rm4n0s/glutter/material/fonts"
)

func TestIconsRenderFromAnExplicitFont(t *testing.T) {
	t.Run("without font data", func(t *testing.T) {
		checkMaterialIconPixels(t, gluttertest.Opts{}, false)
	})
	t.Run("with font data", func(t *testing.T) {
		checkMaterialIconPixels(t, gluttertest.Opts{
			Fonts: []gluttertest.Font{{Family: fonts.MaterialIconsFamily, Data: fonts.MaterialIcons()}},
		}, true)
	})
}
