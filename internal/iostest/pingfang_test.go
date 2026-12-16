//go:build glutter_ios

package iostest_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/rm4n0s/glutter/internal/appletest/pingfang"
	"github.com/rm4n0s/glutter/internal/iostest"
)

func TestIOSPingFangRenders(t *testing.T) {
	h := iostest.New(t)
	dev, res := installed(t, h, pingfang.App)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	container, err := h.Simctl.Container(ctx, dev.UDID, res.Info.ID)
	if err != nil {
		t.Fatal(err)
	}
	shot := filepath.Join(container, "Documents", "pingfang-frame.png")
	if err := os.Remove(shot); err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	app, err := h.Launch(ctx, dev.UDID, res.Info.ID, "GLUTTER_RENDERER=metal", "GLUTTER_SCREENSHOT="+shot)
	if err != nil {
		t.Fatal(err)
	}
	defer app.Stop()
	if _, err := app.WaitFor("screenshot saved", time.Minute); err != nil {
		t.Fatalf("capture: %v\n%s", err, strings.Join(app.Output(), "\n"))
	}
	pingfang.CheckCapture(t, shot, strings.Join(app.Output(), "\n"))
}
