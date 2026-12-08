// Command viewchildren runs the reproduction of the issue "viewport3d.View stops drawing when Children
// goes from none to one (or back)" (step 68.1, internal/issues ViewChildrenName) in a real app: the
// overlays and the navigation of a 3D view change one after the other, and after each change the app
// picks a plate of the scene, which the view answers only when it still draws. It prints the report's
// lines and issues.DoneLine, and exits. The Linux display test (examples,
// TestDisplayAViewKeepsDrawingWhenItsOverlaysComeAndGo), the Wine test (TestWineAViewKeeps...), the
// emulator test (internal/androidtest, TestAndroidAViewKeeps...), and on the Mac TestMacOSAViewKeeps... and the
// Simulator's TestIOSAViewKeeps... (step 69.1), run it and read the lines from its
// output and its log. It is a development example: it uses internal/issues.
//
// Run it with: go run ./examples/dev/viewchildren
//
// It needs a renderer with a GPU device (Vulkan, Metal, Direct3D 12).
package main

import (
	"context"
	"log"
	"os"
	"time"

	"github.com/rm4n0s/glutter/foundation"
	"github.com/rm4n0s/glutter/internal/issues"
	"github.com/rm4n0s/glutter/internal/issues/viewrun"
	m "github.com/rm4n0s/glutter/material"
)

func main() {
	r, err := viewrun.New()
	if err != nil {
		log.Print(issues.FailedLine)
		log.Fatal(err)
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 4*time.Minute)
		defer cancel()
		rep := r.Run(ctx, platform(), 20*time.Second)
		for _, line := range rep.Lines() {
			log.Print(line)
		}
		for _, p := range rep.Problems() {
			log.Print(issues.ViewChildrenName + ": problem: " + p)
		}
		log.Print(issues.DoneLine)
		os.Exit(0)
	}()
	err = m.RunApp(m.NewMaterialApp(m.MaterialAppOpts{
		DebugShowCheckedModeBanner: m.Some(false),
		Home:                       m.NewScaffold(m.ScaffoldOpts{Body: r.Widget()}),
	}), m.RunAppOpts{
		AppID:  "dev.glutter.viewchildren",
		Window: m.WindowConfig{Title: "A view whose overlays come and go", Size: m.Size{Width: 360, Height: 240}},
	})
	if err != nil {
		log.Print(issues.FailedLine)
		log.Fatal(err)
	}
}

// platform names the platform for the report.
func platform() string {
	switch foundation.DefaultTargetPlatform() {
	case foundation.TargetPlatformWindows:
		return "windows"
	case foundation.TargetPlatformMacOS:
		return "macos"
	case foundation.TargetPlatformAndroid:
		return "android"
	case foundation.TargetPlatformIOS:
		return "ios"
	default:
		if backend := os.Getenv("GLUTTER_BACKEND"); backend != "" {
			return "linux-" + backend
		}
		return "linux"
	}
}
