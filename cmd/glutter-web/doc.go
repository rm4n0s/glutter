// Command glutter-web builds, serves and screenshots Glutter apps for the web (SPEC §23.1,
// §23.8):
//
//	go run ./cmd/glutter-web build [-o dir] [-debug] [-brotli] <package>
//	go run ./cmd/glutter-web serve [-addr :8080] [-debug] <package>
//	go run ./cmd/glutter-web shot -browser chromium|firefox [-renderer r] [-debug=false] [-events script] [-after d] -o file.png <package>
//	go run ./cmd/glutter-web perf -browser chromium|firefox [-renderer r] [-debug] [-query k=v] [-drag x,y] [-browser-up] <package>
//	go run ./cmd/glutter-web size [-top n] <package>
//
// build writes index.html and, under names with the hash of their contents, the program (app.<hash>.wasm), wasm_exec.js and
// the fonts that Glutter bundles (fonts/), each with its gzip copy, and with -brotli its brotli copy, which the brotli program
// makes (step 83.2). build, serve and perf make release builds unless -debug is given; shot makes a debug build, since
// the hooks of its events and queries (GLUTTER_DEV_*) are read only by debug builds. -symbols keeps the
// names of the functions in a release build (it is not stripped with -s -w), so that a CPU profile of
// the browser names Go's functions (docs/PERFORMANCE.md, "A game on the web").
//
// perf prints "key value" lines (sizes of times in milliseconds) that scripts/perf-web.sh reads. size prints the size of the
// release build's app.wasm (raw, gzip and, with the brotli program, brotli), its sections, the files its packages embed and its
// code by package (from a build that keeps the names of the functions).
//
// Flutter: no counterpart (flutter build web, flutter run -d web-server).
package main
