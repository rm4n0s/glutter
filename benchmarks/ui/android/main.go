// The driver of the 2D comparison on the Android emulator (../android.sh builds the APKs and runs it): it starts the
// emulator of the device tests (internal/androidtest: the AVD glutter-37 in .android-test, ANGLE over SwiftShader), and
// runs each scene of each APK in turn, once for each renderer of RENDERERS (vulkan,gles by default), and prints the RESULT
// line that the app logs after the app's name with the renderer and the scene, as ../run.sh does, so that ../summary.py
// takes its output. Run it from the root of the repository:
//
//	go run ./benchmarks/ui/android <runs> <secs> <name>=<apk>...
//
// Every APK is the Glutter app of the comparison, whose application ID is org.glutter.glutter (APPID changes it); one is
// installed over the other when the next runs. SCENES chooses the scenes (cells,scroll,static by default), EXTRAS more
// variables of the app (GLUTTER_FRAME_STATS=1,...), and LOGDIR a folder for the app's log of each run. The CPU time and
// the memory are those of the app's process, from /proc, as on Linux. The emulator is stopped at the end.
package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/rm4n0s/glutter/internal/androidtest"
)

func main() {
	if len(os.Args) < 4 {
		fmt.Fprintln(os.Stderr, "usage: android <runs> <secs> <name>=<apk>...")
		os.Exit(2)
	}
	runs, err := strconv.Atoi(os.Args[1])
	check("the number of runs", err)
	secs, err := strconv.Atoi(os.Args[2])
	check("the seconds", err)
	appID := os.Getenv("APPID")
	if appID == "" {
		appID = "org.glutter.glutter"
	}
	type app struct{ name, apk string }
	var apps []app
	for _, a := range os.Args[3:] {
		name, apk, ok := strings.Cut(a, "=")
		if !ok {
			fmt.Fprintln(os.Stderr, "not <name>=<apk>:", a)
			os.Exit(2)
		}
		apps = append(apps, app{name, apk})
	}
	ctx := context.Background()
	emu, err := androidtest.Start(ctx, androidtest.Options{Lifetime: 3 * time.Hour})
	check("the emulator", err)
	defer emu.Stop()
	// The screen stays on: when it turns off, the app loses its surface and draws no more frames, and a run on the slow
	// emulator lasts longer than its timeout.
	for _, cmd := range [][]string{{"shell", "svc", "power", "stayon", "true"}, {"shell", "settings", "put", "system", "screen_off_timeout", "2147483647"}} {
		if _, err := emu.ADB.Output(ctx, cmd...); err != nil {
			fmt.Fprintln(os.Stderr, "keeping the screen on:", androidtest.Describe(err))
		}
	}
	installed := ""
	for range runs {
		for _, sc := range listOf("SCENES", "cells,scroll,static") {
			for _, a := range apps {
				if installed != a.apk {
					if err := emu.Install(ctx, a.apk); err != nil {
						fmt.Println(a.name, sc, "FAILED: the install:", oneLine(err.Error()))
						continue
					}
					installed = a.apk
				}
				installedName = a.name
				for _, r := range listOf("RENDERERS", "vulkan,gles") {
					fmt.Println(a.name+"-"+r, sc, runOne(ctx, emu, appID, sc, r, secs))
				}
			}
		}
	}
}

var resultLine = regexp.MustCompile(`RESULT [^\n]*`)

// installedName is the name of the app that runs, for the names of the logs of LOGDIR.
var installedName string

// runOne starts the app for one scene with one renderer and waits for its RESULT line; it returns the line or what went
// wrong. The app exits after the line; it is stopped anyway by the next Launch.
func runOne(ctx context.Context, emu *androidtest.Emulator, appID, scene, renderer string, secs int) string {
	extras := map[string]string{"GLUTTER_BENCH_SCENE": scene, "GLUTTER_BENCH_SECS": strconv.Itoa(secs), "GLUTTER_RENDERER": renderer}
	// EXTRAS adds variables of the app, comma separated: GLUTTER_FRAME_STATS=1 to see its frames in the log.
	for _, kv := range strings.Split(os.Getenv("EXTRAS"), ",") {
		if k, v, ok := strings.Cut(kv, "="); ok {
			extras[k] = v
		}
	}
	for _, cmd := range [][]string{{"shell", "input", "keyevent", "KEYCODE_WAKEUP"}, {"shell", "wm", "dismiss-keyguard"}} {
		if _, err := emu.ADB.Output(ctx, cmd...); err != nil {
			return "FAILED: waking the screen: " + oneLine(err.Error())
		}
	}
	if err := emu.Launch(ctx, appID, extras); err != nil {
		return "FAILED: the launch: " + oneLine(err.Error())
	}
	log, err := emu.WaitLog(ctx, appID, "RESULT", time.Duration(secs+180)*time.Second)
	if dir := os.Getenv("LOGDIR"); dir != "" {
		// The app's log of each run, for a look at its frames (EXTRAS=GLUTTER_FRAME_STATS=1).
		name := filepath.Join(dir, fmt.Sprintf("%s-%s-%s-%d.txt", strings.ReplaceAll(installedName, "/", "-"), scene, renderer, time.Now().UnixNano()))
		if werr := os.WriteFile(name, []byte(log), 0o644); werr != nil {
			fmt.Fprintln(os.Stderr, "the log:", werr)
		}
	}
	if m := resultLine.FindString(log); m != "" {
		if err := emu.WaitExit(ctx, appID, 10*time.Second); err != nil {
			return "FAILED: the app did not exit: " + oneLine(err.Error())
		}
		return m
	}
	if err != nil {
		return "FAILED: " + oneLine(err.Error()) + ": " + oneLine(log)
	}
	return "FAILED: no RESULT: " + oneLine(log)
}

// check ends the program when err is not nil: the driver is a tool, and a run that cannot go on has nothing to report.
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
	if len(s) > 1500 {
		s = s[len(s)-1500:]
	}
	return s
}
