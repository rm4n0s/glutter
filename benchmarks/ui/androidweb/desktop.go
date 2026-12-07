package main

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/rm4n0s/glutter/internal/platform/web"
	"github.com/rm4n0s/glutter/internal/webtest"
)

// desktop runs the pages in Firefox and Chromium on this machine's display (a headless sway that run.sh-like scripts start,
// with an output the shape of the emulator's phone, 1080x2400), on its GPU, with no limit on the frames: the same page, a
// phone's size and pixel ratio, and a GPU, so that what one browser does slower than the other shows. DPR sets the pixel
// ratio (2.625, the emulator's 420 dpi).
func desktop(runs int, secs, site string) {
	srv := webtest.NewServer(site)
	defer srv.Close()
	dpr := os.Getenv("DPR")
	if dpr == "" {
		dpr = "2.625"
	}
	for range runs {
		for _, sc := range listOf("SCENES", "cells,scroll,static") {
			for _, b := range listOf("BROWSERS", "chromium,firefox") {
				for _, r := range listOf("RENDERERS", "webgl") {
					q := url.Values{"GLUTTER_BENCH_SCENE": {sc}, "GLUTTER_BENCH_SECS": {secs}, "GLUTTER_RENDERER": {r},
						"glutter_report": {web.ResultsPath}}
					fmt.Println(b+"-"+r, sc, desktopLoad(srv, b, dpr, srv.URL+"/index.html?"+q.Encode()))
				}
			}
		}
	}
}

// desktopLoad starts the browser on the page, in a profile of its own, and waits for the report of the program's exit.
func desktopLoad(srv *webtest.Server, b, dpr, page string) string {
	profile, err := os.MkdirTemp("", "androidweb-")
	if err != nil {
		return "FAILED: " + err.Error()
	}
	defer os.RemoveAll(profile) //nolint:errcheck // a temporary directory
	var cmd *exec.Cmd
	switch b {
	case "firefox":
		prefs := strings.Join([]string{
			`user_pref("layout.css.devPixelsPerPx", "` + dpr + `");`,
			`user_pref("layout.frame_rate", 0);`, // as many frames as it can
			`user_pref("browser.shell.checkDefaultBrowser", false);`,
			`user_pref("browser.startup.homepage_override.mstone", "ignore");`,
			`user_pref("datareporting.policy.dataSubmissionEnabled", false);`,
			`user_pref("toolkit.telemetry.reportingpolicy.firstRun", false);`,
			`user_pref("browser.aboutwelcome.enabled", false);`,
			`user_pref("dom.webgpu.enabled", false);`,
		}, "\n")
		if err := os.WriteFile(filepath.Join(profile, "user.js"), []byte(prefs+"\n"), 0o644); err != nil {
			return "FAILED: " + err.Error()
		}
		cmd = exec.Command("timeout", "-k", "5", "180", "firefox", "--no-remote", "--new-instance", "--profile", profile, "--kiosk", page)
		cmd.Env = append(os.Environ(), "MOZ_ENABLE_WAYLAND=1", "HOME="+profile)
	default:
		cmd = exec.Command("timeout", "-k", "5", "180", "chromium-browser", "--user-data-dir="+profile, "--no-first-run", "--no-default-browser-check",
			"--ozone-platform=wayland", "--force-device-scale-factor="+dpr, "--disable-frame-rate-limit", "--disable-gpu-vsync",
			"--kiosk", page)
		cmd.Env = append(os.Environ(), "HOME="+profile)
	}
	// timeout puts the browser into a process group of its own and passes an interrupt on to the whole group: stopping
	// timeout stops the browser and every process it started, and it ends them by itself after 3 minutes.
	cmd.Stdout, cmd.Stderr = nil, nil
	if err := cmd.Start(); err != nil {
		return "FAILED: " + err.Error()
	}
	defer func() {
		_ = cmd.Process.Signal(os.Interrupt) // the browser went away already: nothing to stop
		_ = cmd.Wait()                       // the interrupt is how it ends
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	for {
		res, err := srv.WaitResult(ctx)
		if err != nil {
			return "FAILED: " + oneLine(err.Error())
		}
		if res.Kind != "exit" {
			continue
		}
		if m := resultLine.FindString(res.Log); m != "" && res.ExitCode == 0 {
			return m
		}
		return "FAILED: exit code " + strconv.Itoa(res.ExitCode) + ": " + oneLine(res.Message+" "+res.Log)
	}
}
