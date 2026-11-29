//go:build darwin && !ios

package metal

import (
	"testing"

	"github.com/rm4n0s/glutter/internal/issues"
	"github.com/rm4n0s/glutter/internal/platform/darwin"
)

// TestMacOSMetalLayerFollowsItsView runs the reproduction of the issue of step 64.1 (internal/issues, metal-layer) on macOS: a swap
// chain on a layer that stands for a window's view (scale 2), configured at the view's size, the view resized, and configured again.
// The layer must have the view's size after each configure, and on macOS it keeps AppKit's autoresizing mask, which follows a live
// resize between two configures. The check is the one of the Simulator's runner (iostest.TestIOSMetalLayerFollowsItsView).
func TestMacOSMetalLayerFollowsItsView(t *testing.T) {
	d := openTestDevice(t, Options{})
	host := hostLayer(t, 200, 100)
	sc, err := d.NewSwapchain(surfaceOf(host))
	if err != nil {
		t.Fatal(err)
	}
	defer sc.Destroy()
	rep := issues.MetalLayerReport{Platform: "macos"}
	for i, size := range []darwin.CGSize{{Width: 200, Height: 100}, {Width: 150, Height: 320}} {
		if i > 0 {
			call(host, "setFrame:", cgRect{Size: size})
		}
		if err := sc.Configure(int(size.Width*2), int(size.Height*2)); err != nil {
			t.Fatalf("Configure: %v", err)
		}
		info, ok := SwapchainLayer(sc)
		if !ok {
			t.Fatal("SwapchainLayer did not read the swap chain of NewSwapchain")
		}
		rep.States = append(rep.States, issues.MetalLayerState{DrawableW: info.Drawable.X, DrawableH: info.Drawable.Y,
			ViewW: info.View.X, ViewH: info.View.Y, LayerW: info.Layer.X, LayerH: info.Layer.Y, Mask: info.Mask})
	}
	for _, line := range rep.Lines() {
		t.Log(line)
	}
	for _, p := range rep.Problems() {
		t.Error(p)
	}
	if rep.States[0].Mask != layerSizable {
		t.Errorf("the layer's autoresizing mask is %d, want %d on macOS", rep.States[0].Mask, layerSizable)
	}
}
