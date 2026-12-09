// The driver of the 2D comparison in the browsers of the Android emulator: it starts the AVD glutter-37 of the device tests,
// serves the web build of the Glutter app (glutter-web build) and opens its page in each browser of BROWSERS that the
// emulator has, each scene and renderer in turn, and prints the RESULT line that the page reports after the browser, the
// renderer and the scene, as ../run.sh does, so that ../summary.py takes its output. Run it from the root of the repository:
//
//	go run ./benchmarks/ui/androidweb <runs> <secs> <site>
//
// The page is served on the host and reached from the emulator as http://localhost:<port> through adb reverse, so that it is a
// secure context, as an https site is. APKS names APK files to install first (a browser that the image does not have, such as
// Firefox for Android), separated by commas. With PROBE set, it only prints the browsers and the screen of the emulator. With
// START set, the site is the build of any app, and it measures its start in each browser, <runs> loads (the first with an empty
// cache), and prints a START line for each with the parts of the start (start.go, step 83.1).
//
// These are the emulator's numbers (its GPU is SwiftShader, a CPU rasterizer): for comparing browsers and builds, not a phone.
package main

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/rm4n0s/glutter/internal/androidtest"
	"github.com/rm4n0s/glutter/internal/platform/web"
	"github.com/rm4n0s/glutter/internal/webtest"
)

// browser is a browser app of Android: its package and the activity that opens a URL.
type browser struct{ name, pkg, activity string }

var browsers = []browser{
	{"chrome", "com.android.chrome", "com.google.android.apps.chrome.Main"},
	{"firefox", "org.mozilla.firefox", "org.mozilla.fenix.IntentReceiverActivity"},
}

func main() {
	if len(os.Args) < 4 && os.Getenv("PROBE") == "" {
		fmt.Fprintln(os.Stderr, "usage: androidweb <runs> <secs> <site>")
		os.Exit(2)
	}
	ctx := context.Background()
	if os.Getenv("DESKTOP") != "" {
		runs, err := strconv.Atoi(os.Args[1])
		check("the number of runs", err)
		desktop(runs, os.Args[2], os.Args[3])
		return
	}
	emu, err := androidtest.Start(ctx, androidtest.Options{Lifetime: 3 * time.Hour})
	check("starting the emulator", err)
	defer emu.Stop()
	shell := func(args ...string) string {
		out, err := emu.ADB.Output(ctx, append([]string{"shell"}, args...)...)
		if err != nil {
			return "ERROR: " + androidtest.Describe(err)
		}
		return strings.TrimSpace(out)
	}
	_ = shell("svc", "power", "stayon", "true")
	// Chrome reads its flags from this file when it is the debug app: no first-run screens.
	_ = shell("echo '_ --disable-fre --no-default-browser-check --no-first-run' > /data/local/tmp/chrome-command-line")
	_ = shell("am", "set-debug-app", "--persistent", "com.android.chrome")
	for _, apk := range listOf("APKS", "") {
		if apk != "" {
			check("installing "+apk, emu.Install(ctx, apk))
		}
	}
	packages := shell("pm", "list", "packages")
	var have []browser
	wanted := listOf("BROWSERS", "chrome,firefox")
	for _, b := range browsers {
		if !slices.Contains(wanted, b.name) {
			continue
		}
		if strings.Contains(packages, "package:"+b.pkg+"\n") || strings.HasSuffix(packages, "package:"+b.pkg) {
			have = append(have, b)
		}
	}
	if os.Getenv("PROBE") != "" {
		fmt.Println("screen:", shell("wm", "size"), "|", shell("wm", "density"))
		for _, b := range have {
			fmt.Println("browser:", b.name, shell("dumpsys", "package", b.pkg, "|", "grep", "-m1", "versionName"))
		}
		fmt.Println("packages with browser names:")
		for _, l := range strings.Split(packages, "\n") {
			if strings.Contains(l, "chrome") || strings.Contains(l, "browser") || strings.Contains(l, "mozilla") || strings.Contains(l, "webview") {
				fmt.Println(" ", l)
			}
		}
		return
	}
	for _, b := range have {
		firstRun(ctx, emu, shell, b)
	}
	if os.Getenv("FIRSTRUN") != "" {
		return
	}
	runs, err := strconv.Atoi(os.Args[1])
	check("the number of runs", err)
	if os.Getenv("START") != "" {
		startLoads(ctx, emu, shell, have, os.Args[3], runs)
		return
	}
	srv := webtest.NewServer(os.Args[3])
	defer srv.Close()
	u, err := url.Parse(srv.URL)
	check("the address of the server", err)
	_, err = emu.ADB.Output(ctx, "reverse", "tcp:"+u.Port(), "tcp:"+u.Port())
	check("adb reverse", err)
	for range runs {
		for _, sc := range listOf("SCENES", "cells,scroll,static") {
			for _, b := range have {
				for _, r := range listOf("RENDERERS", "webgpu,webgl") {
					q := url.Values{"GLUTTER_BENCH_SCENE": {sc}, "GLUTTER_BENCH_SECS": {os.Args[2]}, "GLUTTER_RENDERER": {r},
						"glutter_report": {web.ResultsPath}}
					page := "http://localhost:" + u.Port() + "/index.html?" + q.Encode()
					fmt.Println(b.name+"-"+r, sc, load(ctx, emu, srv, shell, b, page))
				}
			}
		}
	}
}

var resultLine = regexp.MustCompile(`RESULT [^\n]*`)

// load opens the page in the browser and waits for the report of the program's exit.
func load(ctx context.Context, emu *androidtest.Emulator, srv *webtest.Server, shell func(...string) string, b browser, page string) string {
	_ = shell("am", "force-stop", b.pkg)
	out := shell("am", "start", "-W", "-a", "android.intent.action.VIEW", "-d", "'"+page+"'", "-n", b.pkg+"/"+b.activity)
	if strings.Contains(out, "Error") {
		return "FAILED: am start: " + oneLine(out)
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Minute)
	defer cancel()
	if at, err := strconv.Atoi(os.Getenv("SHOTAT")); err == nil && os.Getenv("SHOTS") != "" {
		// A screenshot at a time into the run, to see what the browser shows while the page measures.
		go func() {
			time.Sleep(time.Duration(at) * time.Second)
			if png, err := emu.ADB.Screencap(context.Background()); err == nil {
				_ = os.WriteFile(filepath.Join(os.Getenv("SHOTS"), b.name+"-at"+strconv.Itoa(at)+"s.png"), png, 0o644)
			}
		}()
	}
	for {
		res, err := srv.WaitResult(ctx)
		if err != nil {
			if dir := os.Getenv("SHOTS"); dir != "" {
				if png, err := emu.ADB.Screencap(context.Background()); err == nil {
					_ = os.WriteFile(filepath.Join(dir, b.name+"-"+time.Now().Format("150405")+".png"), png, 0o644)
				}
			}
			return "FAILED: " + oneLine(err.Error())
		}
		if res.Kind != "exit" {
			continue
		}
		_ = shell("am", "force-stop", b.pkg)
		if m := resultLine.FindString(res.Log); m != "" && res.ExitCode == 0 {
			return m
		}
		return "FAILED: exit code " + strconv.Itoa(res.ExitCode) + ": " + oneLine(res.Message+" "+res.Log)
	}
}

func check(what string, err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, what+":", androidtest.Describe(err))
		os.Exit(1)
	}
}

func listOf(name, def string) []string {
	if v := os.Getenv(name); v != "" {
		return strings.Split(v, ",")
	}
	return strings.Split(def, ",")
}

func oneLine(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if len(s) > 300 {
		s = s[len(s)-300:]
	}
	return s
}
