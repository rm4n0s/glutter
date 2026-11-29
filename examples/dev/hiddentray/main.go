// Command hiddentray runs the reproduction of the issue "An app in the tray" (step 65.1,
// internal/issues HiddenTrayName) in a real app: it asks for its window to be minimized and reads
// IsMinimized, hides the window, changes the state that the tooltip of its SystemTray shows from a
// goroutine, waits for the tree to be built with it, prints the report's line and issues.DoneLine,
// and exits. The Linux display test (examples, TestDisplayAnAppInTheTrayBuildsWhileItsWindowIsHidden),
// the Wine test (TestWineAnAppInTheTrayBuildsWhileItsWindowIsHidden) and the emulator test
// (internal/androidtest, TestAndroidAnAppInTheTrayBuildsWhileItsWindowIsHidden) run it and read the
// line from its output and its log. It is a development example: it uses internal/issues.
//
// Run it with: go run ./examples/dev/hiddentray
//
// The report names the platform (the target platform, and on Linux the backend of GLUTTER_BACKEND)
// and whether it hides windows: yes on Linux, Windows and macOS, no on Android and iOS.
package main

import (
	"context"
	"log"
	"os"
	"time"

	"github.com/rm4n0s/glutter/foundation"
	"github.com/rm4n0s/glutter/internal/issues"
	"github.com/rm4n0s/glutter/internal/issues/hiddenrun"
	m "github.com/rm4n0s/glutter/material"
)

func main() {
	r := hiddenrun.New()
	platform, hides := expected()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		rep := r.Run(ctx, platform, hides, 5*time.Second)
		for _, line := range rep.Lines() {
			log.Print(line)
		}
		for _, p := range rep.Problems() {
			log.Print(issues.HiddenTrayName + ": problem: " + p)
		}
		log.Print(issues.DoneLine)
		os.Exit(0)
	}()
	err := m.RunApp(page(r), m.RunAppOpts{
		AppID:  "dev.glutter.hiddentray",
		Window: m.WindowConfig{Title: "An app in the tray", Size: m.Size{Width: 360, Height: 200}},
	})
	if err != nil {
		log.Print(issues.FailedLine)
		log.Fatal(err)
	}
}

// expected names the platform and whether it hides windows.
func expected() (platform, hides string) {
	switch foundation.DefaultTargetPlatform() {
	case foundation.TargetPlatformWindows:
		return "windows", issues.HiddenTrayYes
	case foundation.TargetPlatformMacOS:
		return "macos", issues.HiddenTrayYes
	case foundation.TargetPlatformAndroid:
		return "android", issues.HiddenTrayNo
	case foundation.TargetPlatformIOS:
		return "ios", issues.HiddenTrayNo
	default:
		if backend := os.Getenv("GLUTTER_BACKEND"); backend != "" {
			return "linux-" + backend, issues.HiddenTrayYes
		}
		return "linux", issues.HiddenTrayYes
	}
}

func page(r *hiddenrun.Runner) m.Widget {
	return m.NewMaterialApp(m.MaterialAppOpts{
		DebugShowCheckedModeBanner: m.Some(false),
		Home: m.NewScaffold(m.ScaffoldOpts{
			Body: r.Wrap(m.NewCenter(m.NewText("An app whose window is hidden still builds its tree."))),
		}),
	})
}
