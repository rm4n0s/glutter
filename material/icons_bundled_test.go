//go:build js || !glutter_no_material_icons

package material_test

import (
	"testing"

	"github.com/rm4n0s/glutter/gluttertest"
)

func TestIconsRenderFromTheBundledFont(t *testing.T) {
	checkMaterialIconPixels(t, gluttertest.Opts{}, true)
}
