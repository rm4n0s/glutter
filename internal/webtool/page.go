package webtool

import (
	"bytes"
	_ "embed" // the loader
	"encoding/json"
	"html"
	"strings"

	"github.com/rm4n0s/errors"
)

//go:embed loader.js
var loaderJS string

//go:embed audio_worklet.js
var audioWorkletJS string

// AudioWorkletJS is the JavaScript of the audio worklet (SPEC §28.3): Build writes it as glutter-audio-worklet.js next to index.html,
// and the page loads it with audioWorklet.addModule when the app opens its first audio device.
//
// Flutter: no counterpart
func AudioWorkletJS() string { return audioWorkletJS }

// LoaderJS is the JavaScript of the loader that index.html contains.
//
// Flutter: no counterpart (flutter_bootstrap.js)
func LoaderJS() string { return loaderJS }

// Page describes the index.html of an app.
//
// Flutter: no counterpart
type Page struct {
	// Title is the title of the page until the app sets its own.
	Title string
	// HostElement is the CSS selector for globalThis.glutterConfig.hostElement; empty
	// leaves the view to fill the page (SPEC §23.2).
	HostElement string
	// Body is HTML put into the body before the loader: the host element of a page that
	// embeds the app in an element of its own (SPEC §23.2).
	Body string
	// Wasm is the path of the program, glutterConfig.wasm; "app.wasm" when empty. Build names it
	// with the hash of its contents (step 83.2).
	Wasm string
	// WasmExec is the path of Go's wasm_exec.js; "wasm_exec.js" when empty.
	WasmExec string
	// Fonts are the paths of the font files by family, glutterConfig.fonts (step 83.2): the
	// fonts that Glutter bundles, which a web build keeps beside the program.
	Fonts map[string]string
	// StartFonts are the families of Fonts that the loader fetches while the program
	// downloads, glutterConfig.startFonts; the program fetches the others when it needs them.
	StartFonts []string
}

// IndexHTML makes the index.html of the app: the viewport meta tag, the preloads of the program
// and of the start fonts, globalThis.glutterConfig, wasm_exec.js and the loader (SPEC §23.1). A
// message inside <noscript> is for a browser without JavaScript.
//
// Flutter: no counterpart (flutter build web's index.html)
func IndexHTML(p Page) ([]byte, error) {
	cfg := map[string]any{}
	if p.HostElement != "" {
		cfg["hostElement"] = p.HostElement
	}
	if p.Wasm != "" {
		cfg["wasm"] = p.Wasm
	}
	if len(p.Fonts) > 0 {
		cfg["fonts"] = p.Fonts
	}
	if len(p.StartFonts) > 0 {
		cfg["startFonts"] = p.StartFonts
	}
	execJS := p.WasmExec
	if execJS == "" {
		execJS = "wasm_exec.js"
	}
	cfgJSON, err := json.Marshal(cfg)
	if err != nil {
		return nil, errors.NewErr(tagWebPageFailed, err)
	}
	// The JSON sits inside a script element: nothing in it may end the element.
	safe := strings.NewReplacer("<", "\\u003c", ">", "\\u003e", "&", "\\u0026").Replace(string(cfgJSON))
	title := p.Title
	if title == "" {
		title = "Glutter"
	}
	var b bytes.Buffer
	b.WriteString("<!doctype html>\n<html lang=\"en\">\n<head>\n<meta charset=\"utf-8\">\n")
	b.WriteString("<meta name=\"viewport\" content=\"width=device-width, initial-scale=1.0, maximum-scale=1.0, user-scalable=no\">\n")
	b.WriteString("<title>" + html.EscapeString(title) + "</title>\n")
	// The program and the fonts of the first frame start to download with the page, before the
	// loader at the end of the body asks for them (step 83.3). As "fetch" with crossorigin, so that
	// the loader's fetch, which is a CORS request with the credentials of the same origin, takes
	// these responses.
	wasm := p.Wasm
	if wasm == "" {
		wasm = "app.wasm"
	}
	b.WriteString("<link rel=\"preload\" href=\"" + html.EscapeString(wasm) + "\" as=\"fetch\" type=\"application/wasm\" crossorigin>\n")
	for _, family := range p.StartFonts {
		if file, ok := p.Fonts[family]; ok {
			b.WriteString("<link rel=\"preload\" href=\"" + html.EscapeString(file) + "\" as=\"fetch\" crossorigin>\n")
		}
	}
	b.WriteString("<script>globalThis.glutterConfig = " + safe + ";</script>\n")
	b.WriteString("<script src=\"" + html.EscapeString(execJS) + "\"></script>\n")
	b.WriteString("</head>\n<body>\n<noscript>This app needs JavaScript.</noscript>\n")
	b.WriteString(p.Body)
	b.WriteString("<script>\n" + strings.ReplaceAll(loaderJS, "</script", `<\/script`) + "</script>\n")
	b.WriteString("</body>\n</html>\n")
	return b.Bytes(), nil
}

// The tags of the errors that this file makes (rm4n0s/errors, R5).
const (
	tagWebPageFailed = "WebPageFailed"
)
