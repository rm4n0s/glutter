//go:build glutter_apple_fontapp_explicit

package main

import (
	"github.com/rm4n0s/glutter/material/fonts"
	"github.com/rm4n0s/glutter/ui"
)

func loadMaterialIcons(d *ui.PlatformDispatcher) error {
	return d.LoadFontFromList(fonts.MaterialIcons(), fonts.MaterialIconsFamily)
}
