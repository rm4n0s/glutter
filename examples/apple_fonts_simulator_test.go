//go:build darwin && glutter_ios

package examples

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/rm4n0s/glutter/internal/iostest"
	"github.com/rm4n0s/glutter/internal/iostool"
)

func TestIOSIconsRenderFromNativeBundles(t *testing.T) {
	url := appleFontAssets(t)
	h := iostest.New(t)
	for _, tc := range appleFontBuilds {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 8*time.Minute)
			defer cancel()
			res, err := iostool.Build(ctx, iostool.BuildOptions{Package: appleFontsApp, Dir: "..", Simulator: true,
				Out: filepath.Join(t.TempDir(), "FontApp.app"), Env: []string{"GOFLAGS=" + tc.goflags}})
			if err != nil {
				t.Fatalf("build: %+v", err)
			}
			checkAppleFontBytes(t, res.Layout.Executable, tc.wantPlus)
			dev, err := h.Device(ctx, "iphone")
			if err != nil {
				t.Fatal(err)
			}
			if err := h.Simctl.Install(ctx, dev.UDID, res.Layout.App); err != nil {
				t.Fatal(err)
			}
			container, err := h.Simctl.Container(ctx, dev.UDID, res.Info.ID)
			if err != nil {
				t.Fatal(err)
			}
			shot := filepath.Join(container, "Documents", "apple-font-frame.png")
			if err := os.Remove(shot); err != nil && !os.IsNotExist(err) {
				t.Fatal(err)
			}
			app, err := h.Launch(ctx, dev.UDID, res.Info.ID, "GLUTTER_RENDERER=metal", "GLUTTER_SCREENSHOT="+shot,
				"GLUTTER_SCREENSHOT_AFTER=2s", "GLUTTER_FONTAPP_URL="+url)
			if err != nil {
				t.Fatal(err)
			}
			defer app.Stop()
			if _, err := app.WaitFor("screenshot saved", time.Minute); err != nil {
				t.Fatalf("capture: %v\n%s", err, strings.Join(app.Output(), "\n"))
			}
			checkAppleFontFrame(t, shot, strings.Join(app.Output(), "\n"), tc.wantPlus)
		})
	}
}
