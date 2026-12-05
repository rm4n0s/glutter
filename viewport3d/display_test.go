//go:build (linux || (darwin && !ios)) && glutter_display

package viewport3d_test

import (
	"image"
	"testing"

	"github.com/rm4n0s/glutter/internal/gpu/gputest"
	"github.com/rm4n0s/glutter/internal/scenetest"
	"github.com/rm4n0s/glutter/vecmath"
	"github.com/rm4n0s/glutter/viewport3d"
)

// These tests draw the scenes of package scenetest on Vulkan with Mesa's lavapipe and the validation layer on (Linux) and on Metal
// with its API validation on (macOS), and compare the pictures with the goldens (SPEC §27.12, §29.5). They need no display; the
// device is opened by device_linux_test.go and device_darwin_test.go. A golden is made with -update-goldens and looked at.

// keepGoing makes the Fatalf of the golden check an Errorf, so that one case that fails does not stop the others (the cases
// run on the test's goroutine, which package gpu requires: it is the UI thread's).
type keepGoing struct{ *testing.T }

func (k keepGoing) Fatalf(format string, args ...any) { k.Helper(); k.Errorf(format, args...) }

// TestTheEnvironmentOfRenderPassesIsTheOneOfComputePasses draws the PBR scenes that need no skin and no morph target twice on
// the same device, once with the environment made by compute passes and once by the render passes of a device without compute
// (step 67.8), and compares the pictures within envPathsTolerance: a face of a cube flipped or turned shows as a seam in the
// reflections.
func TestTheEnvironmentOfRenderPassesIsTheOneOfComputePasses(t *testing.T) {
	app, d := deviceApp(t)
	names := map[string]bool{"pbr-environment": true, "pbr-spheres": true, "pbr-normal-maps": true, "pbr-shadow": true, "pbr-alpha": true, "pbr-samples": true}
	n := 0
	for _, c := range scenetest.Cases() {
		if !names[c.Name] {
			continue
		}
		n++
		compute, err := scenetest.Render(d, waitFor(app), c)
		if err != nil {
			t.Errorf("%s: %v", c.Name, err)
			continue
		}
		render, err := scenetest.RenderAsking(d, waitFor(app), c, func(r *viewport3d.Renderer, _ *viewport3d.Scene, _ *viewport3d.Camera) func() bool {
			r.ForceEnvironmentRender()
			return func() bool { return true }
		})
		if err != nil {
			t.Errorf("%s with render passes: %v", c.Name, err)
			continue
		}
		envPathsTolerance.Check(t, c.Name, gputest.DiffRect(render, compute, compute.Bounds()))
	}
	if n != len(names) {
		t.Errorf("%d of the %d scenes were found", n, len(names))
	}
}

// TestSkinsFromTexturesAreTheSkinsFromStorageBuffers draws the PBR scenes with skins and morph targets twice on the same device,
// once with them in storage buffers and once in the textures of a device without storage buffers (step 67.9), and compares the
// pictures within skinPathsTolerance.
func TestSkinsFromTexturesAreTheSkinsFromStorageBuffers(t *testing.T) {
	app, d := deviceApp(t)
	names := map[string]bool{"pbr-skin-a": true, "pbr-skin-b": true, "pbr-morph": true, "pbr-sample-skin-a": true, "pbr-sample-skin-b": true}
	n := 0
	for _, c := range scenetest.Cases() {
		if !names[c.Name] {
			continue
		}
		n++
		storage, err := scenetest.Render(d, waitFor(app), c)
		if err != nil {
			t.Errorf("%s: %v", c.Name, err)
			continue
		}
		textures, err := scenetest.RenderAsking(d, waitFor(app), c, func(r *viewport3d.Renderer, _ *viewport3d.Scene, _ *viewport3d.Camera) func() bool {
			r.ForceSkinTextures()
			return func() bool { return true }
		})
		if err != nil {
			t.Errorf("%s with textures: %v", c.Name, err)
			continue
		}
		skinPathsTolerance.Check(t, c.Name, gputest.DiffRect(textures, storage, storage.Bounds()))
	}
	if n != len(names) {
		t.Errorf("%d of the %d scenes were found", n, len(names))
	}
}

// skinPathsTolerance is how far a scene whose skins and morph targets were read from textures may be from the same scene read
// from storage buffers, on one device. Measured on 2026-12-02 on Vulkan with lavapipe: the five pictures are equal to the pixel.
// Joint matrices and weights left out of their textures (tried by hand) made up to 40,612 pixels differ by more than 96 levels.
var skinPathsTolerance = gputest.Tolerance{Over8Permille: 1, Over32Permille: 1, Over96: 0}

// envPathsTolerance is how far a PBR scene whose environment was made by render passes may be from the same scene with the
// environment of compute passes, on one device. Measured on 2026-12-02 on Vulkan with lavapipe: the six pictures are equal to
// the pixel (the same math, compiled by the same compiler). A face of the render passes that took the wrong record (every pass
// drawing face 0, tried by hand) made up to 16,282 pixels differ by more than 96 levels. The tolerance leaves room for a
// device that compiles a fragment shader and a compute shader a little differently.
var envPathsTolerance = gputest.Tolerance{Over8Permille: 1, Over32Permille: 1, Over96: 0}

// TestTheRetainedItemsAreTheItemsDrawnOneByOne draws the scenes of many items twice on the same device, once with the items that
// stay on the GPU and once item by item (step 70.1), and compares the pictures within retainedTolerance.
func TestTheRetainedItemsAreTheItemsDrawnOneByOne(t *testing.T) {
	app, d := deviceApp(t)
	n := 0
	for _, c := range scenetest.Cases() {
		if c.Name != "retained" && c.Name != "retained-edges" && c.Name != "retained-pbr" && c.Name != "instances" {
			continue
		}
		n++
		if len(c.Steps) == 0 {
			c.Steps = make([]func(*viewport3d.Scene, *viewport3d.Camera), 6)
			for i := range c.Steps {
				c.Steps[i] = func(*viewport3d.Scene, *viewport3d.Camera) {}
			}
		}
		var drawn *viewport3d.Renderer
		retained, err := scenetest.RenderAsking(d, waitFor(app), c, func(r *viewport3d.Renderer, _ *viewport3d.Scene, _ *viewport3d.Camera) func() bool {
			drawn = r
			return func() bool { return true }
		})
		if err != nil {
			t.Fatalf("%s: %v", c.Name, err)
		}
		limit := 12
		if c.Name == "retained-pbr" {
			limit = 120 // while there are shadows a mesh of its own is a draw
		}
		if st := drawn.Stats(); st.Draws > limit {
			t.Errorf("%s: %+v: the items were not retained", c.Name, st)
		}
		single, err := scenetest.RenderAsking(d, waitFor(app), c, func(r *viewport3d.Renderer, _ *viewport3d.Scene, _ *viewport3d.Camera) func() bool {
			r.ForceItemByItem()
			return func() bool { return true }
		})
		if err != nil {
			t.Fatalf("%s item by item: %v", c.Name, err)
		}
		diff := gputest.DiffRect(retained, single, single.Bounds())
		t.Logf("%s: %+v", c.Name, diff)
		retainedTolerance.Check(t, c.Name, diff)
	}
	if n != 4 {
		t.Errorf("%d of the 4 scenes were found", n)
	}
}

// retainedTolerance is how far a picture of retained items may be from the same items drawn one by one, on one device: the float32
// matrices are multiplied on the GPU, so an edge can fall on the other side of a sample.
var retainedTolerance = gputest.Tolerance{Over8Permille: 2, Over32Permille: 1, Over96: 4}

func TestScenesAgainstTheirGoldens(t *testing.T) {
	app, d := deviceApp(t)
	for _, c := range scenetest.Cases() {
		img, err := scenetest.Render(d, waitFor(app), c)
		if err != nil {
			t.Errorf("%s: %v", c.Name, err)
			continue
		}
		checkGolden(keepGoing{t}, c.Name, img)
	}
}

func TestAPartFarFromTheOriginIsDrawnAsIfItWereAtTheOrigin(t *testing.T) {
	// The part is 50 km from the origin and moves by 1 mm: float32 positions there are 4 mm apart, so the picture would jump
	// or stand still. The matrices are relative to the eye (D30), so the picture is the one of the part at the origin.
	app, d := deviceApp(t)
	render := func(c scenetest.Case) *image.RGBA {
		img, err := scenetest.Render(d, waitFor(app), c)
		if err != nil {
			t.Fatal(err)
		}
		return img
	}
	far0, far1 := render(scenetest.PartAt("far-a", scenetest.FarOrigin, 0)), render(scenetest.PartAt("far-b", scenetest.FarOrigin, 0.001))
	near1 := render(scenetest.PartAt("near-b", vecmath.Vec3{}, 0.001))
	stats := func(a, b *image.RGBA) (differing, biggest int) {
		for i := range a.Pix {
			diff := int(a.Pix[i]) - int(b.Pix[i])
			if diff < 0 {
				diff = -diff
			}
			if diff > 0 {
				differing++
			}
			biggest = max(biggest, diff)
		}
		return
	}
	// The same part at the origin: the same picture, but for the rounding of the float32 matrices.
	if n, big := stats(far1, near1); big > 2 {
		t.Errorf("the part 50 km away differs from the one at the origin: %d channels, by up to %d", n, big)
	}
	// And 1 mm is seen: the two far pictures differ, at the edges only, by no more than a sample of the multisampling.
	n, big := stats(far0, far1)
	if n == 0 || big > 64 {
		t.Errorf("1 mm of the far part changed %d channels, by up to %d; want some change at the edges, by one sample at most", n, big)
	}
}

func TestAGridFarFromTheOriginIsDrawnAsIfItWereAtTheOrigin(t *testing.T) {
	// The grid's plane and the part are 50 km from the origin: the lines are worked out from the eye's coordinates in the plane in
	// float64 (reduced to the major period), so the picture is the one at the origin (D30).
	app, d := deviceApp(t)
	render := func(c scenetest.Case) *image.RGBA {
		img, err := scenetest.Render(d, waitFor(app), c)
		if err != nil {
			t.Fatal(err)
		}
		return img
	}
	near, far := render(scenetest.GridPartAt("grid-near", vecmath.Vec3{})), render(scenetest.GridPartAt("grid-far", scenetest.FarOrigin))
	differing, biggest := 0, 0
	for i := range near.Pix {
		diff := int(near.Pix[i]) - int(far.Pix[i])
		if diff < 0 {
			diff = -diff
		}
		if diff > 2 {
			differing++
		}
		biggest = max(biggest, diff)
	}
	if differing > 0 {
		t.Errorf("the grid 50 km away differs from the one at the origin: %d channels by more than 2, up to %d", differing, biggest)
	}
}
