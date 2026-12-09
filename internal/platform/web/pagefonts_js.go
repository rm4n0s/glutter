package web

import (
	"context"
	"io"
	"strconv"
	"syscall/js"

	"github.com/rm4n0s/errors"

	"github.com/rm4n0s/glutter/internal/platform"
)

// PageFonts takes the fonts that the loader fetched before the program started (step 83.2): globalThis.glutterFonts, an array
// of {family, data} where data is a Uint8Array, in the order of glutterConfig.startFonts. The array is removed, so that the
// page's copies can be collected; a page without it gives none.
//
// Flutter: no counterpart (FontManifest.json, which the engine of Flutter's web loads)
func PageFonts() []platform.FontFile {
	list := global().Get("glutterFonts")
	if !isObject(list) {
		return nil
	}
	global().Set("glutterFonts", js.Undefined())
	var out []platform.FontFile
	for i := range list.Length() {
		item := list.Index(i)
		family, data := item.Get("family"), item.Get("data")
		if family.Type() != js.TypeString || !isObject(data) {
			continue
		}
		b := make([]byte, data.Get("length").Int())
		js.CopyBytesToGo(b, data)
		out = append(out, platform.FontFile{Family: family.String(), Data: b})
	}
	return out
}

// FetchPageFont fetches the file of a family that glutterConfig.fonts names (the Cupertino icons, which an Icon loads the first
// time it builds one), with the browser's fetch. It blocks, so it is never called on the UI goroutine. It fails with
// PageFontUnavailable for a family that the page names no file for, or an answer other than 200, and with HTTPRequestFailed
// when the request fails.
//
// Flutter: no counterpart
func FetchPageFont(ctx context.Context, family string) ([]byte, error) {
	fonts := global().Get("glutterConfig")
	if isObject(fonts) {
		fonts = fonts.Get("fonts")
	}
	if !isObject(fonts) || fonts.Get(family).Type() != js.TypeString {
		return nil, errors.New(platform.TagPageFontUnavailable, "the page names no file for the font family", "family", family)
	}
	url := fonts.Get(family).String()
	status, _, body, err := NewFetch().Get(ctx, url, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = body.Close() }() // a reader of bytes: closing it cannot fail
	if status != 200 {
		return nil, errors.New(platform.TagPageFontUnavailable, "the server answered "+strconv.Itoa(status)+" for the font",
			"family", family, "url", url, "statusCode", status)
	}
	data, err := io.ReadAll(body)
	if err != nil {
		return nil, errors.NewErr(platform.TagPageFontUnavailable, err).SetMetadata("family", family, "url", url)
	}
	return data, nil
}
