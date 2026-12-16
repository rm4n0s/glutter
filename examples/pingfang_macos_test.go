//go:build darwin && !ios && glutter_display

package examples

import (
	"context"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/rm4n0s/glutter/internal/appletest/pingfang"
	"github.com/rm4n0s/glutter/internal/mactool"
)

func TestMacOSPingFangRenders(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Minute)
	defer cancel()
	dir := t.TempDir()
	res, err := mactool.Build(ctx, mactool.BuildOptions{Package: pingfang.App, Dir: "..", Out: filepath.Join(dir, "PingFang.app")})
	if err != nil {
		t.Fatalf("build: %+v", err)
	}
	shot := filepath.Join(dir, "frame.png")
	cmd := exec.CommandContext(ctx, res.Layout.Executable)
	cmd.Env = append(cmd.Environ(), "GLUTTER_MACOS_ACCESSORY=1", "GLUTTER_RENDERER=metal", "GLUTTER_DISPLAYLINK=cv", "GLUTTER_SCREENSHOT="+shot)
	cmd.WaitDelay = 10 * time.Second
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("run: %v\n%s", err, out)
	}
	pingfang.CheckCapture(t, shot, string(out))
}
