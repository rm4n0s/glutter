package platform

// FontFile is a font that a page gives the program (step 83.2): on the web the fonts that Glutter bundles are files beside
// app.wasm, which the loader fetches, instead of bytes embedded in the program.
//
// Flutter: no counterpart (the fonts of FontManifest.json, which flutter build web writes as assets)
type FontFile struct {
	// Family is the family the font is registered under: "Roboto", "MaterialIcons",
	// "packages/cupertino_icons/CupertinoIcons".
	Family string
	// Data is the content of the TrueType or OpenType file.
	Data []byte
}

// FontDataHost is implemented by a host of the dispatcher that has the files of the bundled fonts at hand: the host of a test
// (renderhost), whose app on the web has no page to fetch them from. An icon font whose IconFont.Data is nil asks it before it
// fetches the file (step 83.2).
//
// Flutter: no counterpart
type FontDataHost interface {
	// BundledFontData returns the file of the family, or nil.
	BundledFontData(family string) []byte
}

// The tags of the errors of the fonts of a page.
const (
	// TagPageFontUnavailable is the tag of the error of a font that the page cannot give (the metadata "family", and "url" and
	// "statusCode" for an answer that was not 200): a page that names no file for the family, a program that is not on the
	// web, a server that does not have the file.
	//
	// Flutter: no counterpart
	TagPageFontUnavailable = "PageFontUnavailable"
)
