// Package webtool packages a Glutter app for the web (SPEC §23.1): it builds the program for
// js/wasm, writes the directory that a static web server can serve (index.html, and under names
// with the hash of their contents wasm_exec.js, the program and the bundled fonts, with their gzip
// copies; step 83.2), and serves such a directory with the right types, the compressed copy for a
// browser that accepts it, and Cache-Control immutable for the hashed files. cmd/glutter-web is its command line, and
// internal/webtest uses it to run apps in browsers.
//
// Flutter: no counterpart (flutter build web, flutter run -d web-server).
package webtool
