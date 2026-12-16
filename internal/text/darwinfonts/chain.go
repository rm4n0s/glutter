package darwinfonts

import "strings"

// SystemUIFamily is the name that the system UI font (San Francisco) has in the matcher and in the Material
// typography of macOS: the name Core Text gives its family. The matcher makes the family from the file that
// Core Text names (Options.SystemUI), because the font is not in the list of the installed fonts.
//
// Flutter: no counterpart
const SystemUIFamily = ".AppleSystemUIFont"

// The tables of this file are the choices of macOS that SPEC §29.8 lists: what the generic families stand
// for, the fallback chain by script and language, and the names that stand for another family.

// generics are the families a generic family name stands for, the first installed one first. The first of
// each is the font of macOS (SPEC §29.8): San Francisco for the interface, Times for serif, Menlo for
// monospace.
var generics = map[string][]string{
	"sans-serif": {SystemUIFamily, "Helvetica Neue", "Helvetica", "Arial"},
	"serif":      {"Times", "Times New Roman", "Georgia", "Palatino"},
	"monospace":  {"SF Mono", "Menlo", "Monaco", "Courier New", "Courier"},
	"cursive":    {"Apple Chancery", "Snell Roundhand", "Zapfino"},
	"fantasy":    {"Papyrus", "Chalkduster", SystemUIFamily},
	"system-ui":  {SystemUIFamily, "Helvetica Neue", "Helvetica"},
	"math":       {"STIX Two Math", "Apple Symbols", SystemUIFamily},
	"emoji":      {"Apple Color Emoji"},
}

// chainEntry is a family of the fallback chain. Lang is the language the family is written for (a BCP 47 tag
// with the script for Chinese): a request for that language puts the family first.
type chainEntry struct {
	Family string
	Lang   string
}

// fallbackChain is the order in which the matcher tries the fonts of macOS for a character that the font of
// the request and Core Text's own choice lack: the interface font, the color emoji, the symbols, the East
// Asian fonts, then the fonts of the scripts that macOS has a font for. Core Text's cascade list is asked
// before this chain for a per-character fallback. Generic family matching also uses this chain.
var fallbackChain = []chainEntry{
	{SystemUIFamily, ""},
	{"Apple Color Emoji", ""},
	{"Apple Symbols", ""},
	{".PingFang UI SC", "zh-Hans"},
	{"PingFang SC", "zh-Hans"},
	{".PingFang UI TC", "zh-Hant"},
	{"PingFang TC", "zh-Hant"},
	{".PingFang UI HK", "zh-Hant-HK"},
	{"PingFang HK", "zh-Hant-HK"},
	{".PingFang UI MO", "zh-Hant-MO"},
	{"PingFang MO", "zh-Hant-MO"},
	{"Hiragino Sans GB", "zh-Hans"},
	{"Heiti SC", "zh-Hans"},
	{"Songti SC", "zh-Hans"},
	{"Heiti TC", "zh-Hant"},
	{"Songti TC", "zh-Hant"},
	{"Hiragino Sans", "ja"},
	{"Hiragino Kaku Gothic ProN", "ja"},
	{"Apple SD Gothic Neo", "ko"},
	{"Helvetica Neue", ""},
	{"Lucida Grande", ""},
	{"Geeza Pro", ""},
	{"Arial Hebrew", ""},
	{"Kohinoor Devanagari", ""},
	{"Thonburi", ""},
	{"Arial Unicode MS", ""},
	{"Arial", ""},
}

// aliases are the names that stand for another family on macOS: the names of the system font that the web
// and the other platforms use, and the names of the fonts of Windows that a Mac replaces.
var aliases = map[string][]string{
	"system-ui":          {SystemUIFamily, "Helvetica Neue"},
	"-apple-system":      {SystemUIFamily},
	"blinkmacsystemfont": {SystemUIFamily},
	"san francisco":      {SystemUIFamily},
	"sf pro":             {SystemUIFamily},
	"sf pro text":        {SystemUIFamily},
	"sf pro display":     {SystemUIFamily},
	"sf ui text":         {SystemUIFamily},
	// The families of the Cupertino text styles (SPEC §31.2): Flutter's iOS engine maps them to San
	// Francisco Text and Display; the system UI font is both here, at the optical size that its file
	// has by default.
	"cupertinosystemtext":    {SystemUIFamily},
	"cupertinosystemdisplay": {SystemUIFamily},
	"segoe ui":               {SystemUIFamily, "Helvetica Neue"},
	"ms shell dlg":           {"Helvetica Neue", "Helvetica"},
	"ms shell dlg 2":         {"Helvetica Neue", "Helvetica"},
	"consolas":               {"Menlo", "Monaco"},
	"times":                  {"Times New Roman"},
	"courier":                {"Courier New"},
}

// langKey reduces a BCP 47 tag to a fallback-chain language. Chinese has a
// Simplified and a Traditional chain, with local variants for Hong Kong and Macao.
func langKey(tag string) string {
	tag = strings.ToLower(strings.ReplaceAll(strings.TrimSpace(tag), "_", "-"))
	if tag == "" {
		return ""
	}
	parts := strings.Split(tag, "-")
	if parts[0] != "zh" {
		return parts[0]
	}
	if len(parts) > 1 && parts[1] == "hans" {
		return "zh-Hans"
	}
	region := ""
	if len(parts) > 2 && parts[1] == "hant" {
		region = parts[2]
	} else if len(parts) > 1 {
		region = parts[1]
	}
	switch region {
	case "hk":
		return "zh-Hant-HK"
	case "mo":
		return "zh-Hant-MO"
	case "tw", "hant":
		return "zh-Hant"
	}
	if len(parts) > 1 && parts[1] == "hant" {
		return "zh-Hant"
	}
	return "zh-Hans"
}
