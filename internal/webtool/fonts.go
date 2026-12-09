package webtool

import (
	cfonts "github.com/rm4n0s/glutter/cupertino/fonts"
	"github.com/rm4n0s/glutter/material/fonts"
)

// BundledFont is a font that Glutter bundles, which a web build writes as a file beside the program instead of the
// program embedding it (step 83.2).
//
// Flutter: no counterpart (the fonts of FontManifest.json)
type BundledFont struct {
	// Family is the family the program registers the font under.
	Family string
	// File is the name of the file, before its hash: "Roboto.ttf".
	File string
	// Data returns the contents of the file.
	Data func() []byte
	// Start is whether the loader fetches the font before the program starts (a font of the first frame of most apps);
	// the others the program fetches the first time it needs them.
	Start bool
	// Package is the package that a program must link for the font to be written; empty for every program.
	Package string
}

// widgetsPackage is the package that registers the bundled fonts of an app (RunApp's text engine).
const widgetsPackage = "github.com/rm4n0s/glutter/widgets"

// BundledFonts are the fonts that Build writes: Roboto and the Material icons for a program that links package widgets,
// which the loader fetches while the program downloads, and the Cupertino icons for a program that links package
// cupertino, which an Icon fetches the first time it needs them.
//
// Flutter: no counterpart
func BundledFonts() []BundledFont {
	return []BundledFont{
		{Family: fonts.RobotoFamily, File: "Roboto.ttf", Data: fonts.Roboto, Start: true, Package: widgetsPackage},
		{Family: fonts.MaterialIconsFamily, File: "MaterialIcons.otf", Data: fonts.MaterialIcons, Start: true, Package: widgetsPackage},
		{Family: "packages/" + cfonts.CupertinoIconsPackage + "/" + cfonts.CupertinoIconsFamily, File: "CupertinoIcons.ttf",
			Data: cfonts.CupertinoIcons, Package: "github.com/rm4n0s/glutter/cupertino"},
	}
}
