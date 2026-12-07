// The driver of the 3D comparison of docs/BENCHMARKS.md: it builds the Glutter app
// (../app) for the web, copies the three.js page and library beside it, and loads each
// page in headless Chromium, one at a time, the runs interleaved. Run it from the root
// of the repository:
//
//	go run ./benchmarks/threejs/driver <out> <three.js build> <runs> <secs>
//
// <out> receives the site and a picture of each page's first run, to see that both
// draw the same; <three.js build> is the build folder of the three package
// (benchmarks/threejs/fetch.sh). SCENES (terrace, shared, separate, moving, onebox),
// KINDS (glutter, three, three-best) and APIS (webgl, webgpu) choose what runs, comma
// separated; PHASES=1 times the parts of a frame (the scene changed, drawn, submitted), with
// more readings of the clock in each; SYMBOLS=1 keeps the names of Go's functions in the app, for a CPU profile of the
// page; Q is how many frames may be in flight (5 by default, as docs/BENCHMARKS.md
// was measured; with 1 every frame waits for the one before it, and both pages are
// capped by that round trip). It prints a line
// for each run and then the median of the runs of each page.
package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/rm4n0s/glutter/internal/webtest"
	"github.com/rm4n0s/glutter/internal/webtool"
)

// result is what a page posts.
type result struct {
	FPS, CPUMs, P99Ms float64
	// UpdateMs, DrawMs and SubmitMs are the parts of the CPU time of a frame: the scene changed, the frame drawn (the whole
	// renderer.render of three.js) and submitted (Glutter's alone).
	UpdateMs, DrawMs, SubmitMs float64
	Frames, Draws              int
	Pose                       []float64
	PNG, Adapter               string
	Error                      string
}

func main() {
	if len(os.Args) != 5 {
		fmt.Fprintln(os.Stderr, "usage: driver <out> <three.js build> <runs> <secs>")
		os.Exit(2)
	}
	drive(os.Args[1], os.Args[2], os.Args[3], os.Args[4])
}

// check ends the program when err is not nil: the driver is a tool, and a run that
// cannot go on has nothing to report.
func check(what string, err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, what+":", err)
		os.Exit(1)
	}
}

func listOf(name, def string) []string {
	if v := os.Getenv(name); v != "" {
		return strings.Split(v, ",")
	}
	return strings.Split(def, ",")
}

func drive(out, three, runsArg, secs string) {
	runs, err := strconv.Atoi(runsArg)
	check("the number of runs", err)
	dir := filepath.Join(out, "site")
	// SYMBOLS=1 keeps the names of Go's functions in the app, for a CPU profile of the page.
	_, err = webtool.Build(context.Background(), webtool.BuildOptions{Package: "./benchmarks/threejs/app", OutDir: dir, Symbols: os.Getenv("SYMBOLS") == "1"})
	check("the build of the Glutter app", err)
	copies := map[string]string{"three.html": filepath.Join("benchmarks", "threejs", "page", "three.html")}
	for _, f := range []string{"three.module.js", "three.core.js", "three.webgpu.js", "three.tsl.js", "three.webgpu.nodes.js"} {
		copies[f] = filepath.Join(three, f)
	}
	for to, from := range copies {
		b, err := os.ReadFile(from)
		check("the files of the site", err)
		check("the files of the site", os.WriteFile(filepath.Join(dir, to), b, 0o644))
	}
	poses := map[string]string{}
	all := map[string][]result{}
	var keys []string
	for run := range runs {
		for _, api := range listOf("APIS", "webgl,webgpu") {
			for _, sc := range listOf("SCENES", "terrace,shared,separate,moving") {
				kinds := listOf("KINDS", "glutter,three,three-best")
				if sc == "terrace" || sc == "onebox" {
					kinds = slices.DeleteFunc(kinds, func(k string) bool { return k == "three-best" }) // one mesh has no fast path
				}
				for _, k := range kinds {
					key := strings.Join([]string{api, sc, k}, "/")
					if run == 0 {
						keys = append(keys, key)
					}
					r, problem := load(dir, api, sc, k, secs, poses[sc])
					if problem != "" {
						fmt.Println(key, "FAILED:", problem)
						continue
					}
					if k == "glutter" {
						b, err := json.Marshal(r.Pose)
						check("the pose", err)
						poses[sc] = string(b)
					}
					if run == 0 {
						b, err := base64.StdEncoding.DecodeString(r.PNG)
						if err == nil {
							err = os.WriteFile(filepath.Join(out, strings.ReplaceAll(key, "/", "-")+".png"), b, 0o644)
						}
						if err != nil {
							fmt.Println(key, "no picture:", err)
						}
					}
					r.PNG = ""
					all[key] = append(all[key], r)
					fmt.Printf("%d %-28s fps %7.1f  cpu %6.3f ms (update %.3f draw %.3f submit %.3f)  p99 %6.2f  draws %5d  %s\n", run, key, r.FPS, r.CPUMs,
						r.UpdateMs, r.DrawMs, r.SubmitMs, r.P99Ms, r.Draws, r.Adapter)
				}
			}
		}
	}
	fmt.Println("\nmedian (min-max)")
	for _, k := range keys {
		rs := all[k]
		if len(rs) == 0 {
			continue
		}
		spread := func(get func(result) float64) (float64, float64, float64) {
			v := make([]float64, 0, len(rs))
			for _, r := range rs {
				v = append(v, get(r))
			}
			slices.Sort(v)
			return v[len(v)/2], v[0], v[len(v)-1]
		}
		a, b, c := spread(func(r result) float64 { return r.FPS })
		d, e, g := spread(func(r result) float64 { return r.CPUMs })
		fmt.Printf("%-28s fps %7.1f (%.1f-%.1f)  cpu %6.2f (%.2f-%.2f)\n", k, a, b, c, d, e, g)
	}
}

// load runs one page: the Glutter app, or the three.js page at the pose that the Glutter
// app reported for the scene (so that both draw along the same camera path). It returns
// what went wrong, or "".
func load(dir, api, scene, kind, secs, pose string) (result, string) {
	frames := os.Getenv("Q")
	if frames == "" {
		frames = "5"
	}
	q := url.Values{"api": {api}, "scene": {scene}, "secs": {secs}, "q": {frames}}
	if os.Getenv("PHASES") == "1" {
		q.Set("phases", "1")
	}
	page := "/index.html"
	if kind != "glutter" {
		if pose == "" {
			return result{}, "no pose: the Glutter page of " + scene + " did not run first"
		}
		page = "/three.html"
		q.Set("pose", pose)
		if kind == "three-best" {
			q.Set("variant", "best")
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	res, err := webtest.Await(ctx, webtest.ShotOptions{Dir: dir, Browser: webtest.Chromium, Page: page, Query: q, Timeout: 100 * time.Second}, "cmp")
	if err != nil {
		return result{}, err.Error()
	}
	var r result
	if err := json.Unmarshal(res.Data, &r); err != nil {
		return result{}, "the report: " + err.Error()
	}
	if r.Error != "" {
		return result{}, "the page: " + r.Error
	}
	return r, ""
}
