//go:build darwin && !ios && glutter_display

package examples

import (
	"context"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/rm4n0s/glutter/internal/goldens"
	"github.com/rm4n0s/glutter/internal/mactool"
)

func TestMacOSIconsRenderFromNativeBundles(t *testing.T) {
	url := appleFontAssets(t)
	for _, tc := range appleFontBuilds {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 8*time.Minute)
			defer cancel()
			dir := t.TempDir()
			res, err := mactool.Build(ctx, mactool.BuildOptions{Package: appleFontsApp, Dir: "..",
				Out: filepath.Join(dir, "FontApp.app"), Env: []string{"GOFLAGS=" + tc.goflags}})
			if err != nil {
				t.Fatalf("build: %+v", err)
			}
			checkAppleFontBytes(t, res.Layout.Executable, tc.wantPlus)
			shot := filepath.Join(dir, "frame.png")
			second := filepath.Join(dir, "second.png")
			cmd := exec.CommandContext(ctx, res.Layout.Executable)
			cmd.Env = append(cmd.Environ(), "GLUTTER_MACOS_ACCESSORY=1", "GLUTTER_RENDERER=metal", "GLUTTER_DISPLAYLINK=cv",
				"GLUTTER_SCREENSHOT="+shot, "GLUTTER_SCREENSHOT_AFTER=2s", "GLUTTER_FONTAPP_URL="+url)
			if tc.name == "explicit" {
				cmd.Env = append(cmd.Env, "GLUTTER_FONTAPP_SECOND_SHOT="+second)
			}
			cmd.WaitDelay = 10 * time.Second
			out, err := cmd.CombinedOutput()
			if err != nil {
				t.Fatalf("run: %v\n%s", err, out)
			}
			checkAppleFontFrame(t, shot, string(out), tc.wantPlus)
			if tc.name == "explicit" {
				if !strings.Contains(string(out), "fontapp secondary metrics match=true") {
					t.Errorf("the second window's Roboto fallback metrics differ:\n%s", out)
				}
				img, err := goldens.ReadPNG(second)
				if err != nil {
					t.Fatalf("read the second window's icon: %v\n%s", err, out)
				}
				if !drawsAppleHeart(img) {
					t.Error("the second window's Cupertino icon does not draw a heart")
				}
			}
		})
	}
}
