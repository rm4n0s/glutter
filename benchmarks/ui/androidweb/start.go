package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/rm4n0s/glutter/internal/androidtest"
	"github.com/rm4n0s/glutter/internal/platform/web"
	"github.com/rm4n0s/glutter/internal/webtest"
)

// startLoads measures the start of a web build in each browser of the emulator (the mode START, step 83.1): the browser's
// data is cleared (pm clear, then its first run is passed again), and the page is loaded loads times, the browser stopped
// between two loads: the first load with an empty cache, the others with the files and the compiled module in the browser's
// caches. It prints a line for each load with the parts of its start (webtest.PerfStart), from the times that the loader
// posts (window.glutterTimings, with the engine's times of the first frame).
func startLoads(ctx context.Context, emu *androidtest.Emulator, shell func(...string) string, have []browser, site string, loads int) {
	srv := webtest.NewCachingServer(site)
	defer srv.Close()
	u, err := url.Parse(srv.URL)
	check("the address of the server", err)
	_, err = emu.ADB.Output(ctx, "reverse", "tcp:"+u.Port(), "tcp:"+u.Port())
	check("adb reverse", err)
	for _, b := range have {
		for _, r := range listOf("RENDERERS", "webgl") {
			_ = shell("pm", "clear", b.pkg)
			if b.name == "chrome" {
				_ = shell("am", "set-debug-app", "--persistent", "com.android.chrome")
			}
			firstRun(ctx, emu, shell, b)
			for i := range loads {
				q := url.Values{"GLUTTER_RENDERER": {r}, "GLUTTER_FRAME_STATS": {"1"}, "glutter_report": {web.ResultsPath},
					"glutter_log_every": {"250"}, "load": {fmt.Sprint(i)}}
				page := "http://localhost:" + u.Port() + "/index.html?" + q.Encode()
				kind := "warm"
				if i == 0 {
					kind = "cold"
				}
				fmt.Println(b.name+"-"+r, kind, startOf(ctx, srv, shell, b, page))
			}
		}
	}
}

// startOf opens the page and waits for the loader's times of its first frame.
func startOf(ctx context.Context, srv *webtest.Server, shell func(...string) string, b browser, page string) string {
	_ = shell("am", "force-stop", b.pkg)
	out := shell("am", "start", "-W", "-a", "android.intent.action.VIEW", "-d", "'"+page+"'", "-n", b.pkg+"/"+b.activity)
	if strings.Contains(out, "Error") {
		return "FAILED: am start: " + oneLine(out)
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Minute)
	defer cancel()
	defer func() { _ = shell("am", "force-stop", b.pkg) }()
	for {
		res, err := srv.WaitResult(ctx)
		if err != nil {
			return "FAILED: " + oneLine(err.Error())
		}
		if res.Kind == "exit" {
			return "FAILED: exit code " + fmt.Sprint(res.ExitCode) + ": " + oneLine(res.Message+" "+res.Log)
		}
		if res.Kind != "log" || len(res.Data) == 0 {
			continue
		}
		var t webtest.StartTimes
		if err := json.Unmarshal(res.Data, &t); err != nil {
			return "FAILED: the loader's times: " + err.Error()
		}
		s, ok := webtest.StartOf(t)
		if !ok {
			continue
		}
		ms := func(d time.Duration) string { return fmt.Sprintf("%.0f", float64(d)/float64(time.Millisecond)) }
		return fmt.Sprintf("START total_ms %s page_ms %s download_ms %s compile_ms %s init_ms %s setup_ms %s build_ms %s raster_ms %s bytes %d",
			ms(s.Total()), ms(s.Page), ms(s.Download), ms(s.Compile), ms(s.Init), ms(s.Setup), ms(s.Build), ms(s.Raster), s.Bytes)
	}
}
