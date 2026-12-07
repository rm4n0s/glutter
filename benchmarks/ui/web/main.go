// The driver of the 2D comparison on the web (../web.sh builds the sites and runs it): it loads the page of each site in
// headless Chromium, one at a time, each scene of each app in turn, and prints the RESULT line that the page reports after
// the app's name and the scene, as ../run.sh does, so that ../summary.py takes its output. Run it from the root of the
// repository:
//
//	go run ./benchmarks/ui/web <runs> <secs> <name>=<site>...
//
// A site is a folder with index.html: the build of the Glutter app (glutter-web build), whose page the driver loads once for
// each renderer of RENDERERS (webgpu,webgl by default) under the name <name>-<renderer>, or Flutter's web build of its app
// (a name that starts with "flutter"). SCENES chooses the scenes (cells,scroll,static by default). The page is 1280x800 CSS
// pixels at a device pixel ratio of 1. The browser draws as many frames as it can (--disable-frame-rate-limit,
// --disable-gpu-vsync), so fps is the frames a second without a limit; a page has no CPU time or memory of a process, so
// cpu_ms, rss_mb, anon_mb and file_mb are 0.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/rm4n0s/glutter/internal/webtest"
)

func main() {
	if len(os.Args) < 4 {
		fmt.Fprintln(os.Stderr, "usage: web <runs> <secs> <name>=<site>...")
		os.Exit(2)
	}
	runs, err := strconv.Atoi(os.Args[1])
	if err != nil {
		fmt.Fprintln(os.Stderr, "the number of runs:", err)
		os.Exit(2)
	}
	if os.Getenv(webtest.ExtraFlagsEnv) == "" {
		check(os.Setenv(webtest.ExtraFlagsEnv, "--disable-frame-rate-limit --disable-gpu-vsync"))
	}
	type site struct{ name, dir string }
	var sites []site
	for _, a := range os.Args[3:] {
		name, dir, ok := strings.Cut(a, "=")
		if !ok {
			fmt.Fprintln(os.Stderr, "not <name>=<site>:", a)
			os.Exit(2)
		}
		sites = append(sites, site{name, dir})
	}
	for range runs {
		for _, sc := range listOf("SCENES", "cells,scroll,static") {
			for _, s := range sites {
				if strings.HasPrefix(s.name, "flutter") {
					q := url.Values{"scene": {sc}, "SECS": {os.Args[2]}}
					fmt.Println(s.name, sc, load(s.dir, q, "cmp"))
					continue
				}
				for _, r := range listOf("RENDERERS", "webgpu,webgl") {
					q := url.Values{"GLUTTER_BENCH_SCENE": {sc}, "GLUTTER_BENCH_SECS": {os.Args[2]}, "GLUTTER_RENDERER": {r}}
					fmt.Println(s.name+"-"+r, sc, load(s.dir, q, "exit"))
				}
			}
		}
	}
}

// check ends the program when err is not nil: the driver is a tool, and a run that cannot go on has nothing to report.
func check(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func listOf(name, def string) []string {
	if v := os.Getenv(name); v != "" {
		return strings.Split(v, ",")
	}
	return strings.Split(def, ",")
}

var resultLine = regexp.MustCompile(`RESULT [^\n]*`)

// load runs the page of a site once and returns its RESULT line, or what went wrong. A Glutter page reports when its
// program exits (kind "exit", with what it wrote), Flutter's page posts the line itself (kind "cmp").
func load(dir string, q url.Values, kind string) string {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	res, err := webtest.Await(ctx, webtest.ShotOptions{Dir: dir, Browser: webtest.Chromium, Query: q, Width: 1280, Height: 800, Timeout: 100 * time.Second}, kind)
	if err != nil {
		return "FAILED: " + oneLine(err.Error())
	}
	text := res.Log
	if kind == "cmp" {
		var d struct{ Line string }
		if err := json.Unmarshal(res.Data, &d); err != nil {
			return "FAILED: the report: " + err.Error()
		}
		text = d.Line
	}
	if m := resultLine.FindString(text); m != "" && res.ExitCode == 0 {
		return m
	}
	return "FAILED: exit code " + strconv.Itoa(res.ExitCode) + ": " + oneLine(text)
}

func oneLine(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if len(s) > 300 {
		s = s[len(s)-300:]
	}
	return s
}
