//go:build glutter_android

package androidtest

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/rm4n0s/glutter/internal/androidtool"
	"github.com/rm4n0s/glutter/internal/goldens"
	"github.com/rm4n0s/glutter/internal/gpu/gputest"
)

// withValidation is the build option that packs the validation layer, and the extra that turns it
// on. A device test of Vulkan fails, with the way to get the layer, when it is not in
// .android-test/vvl (SPEC §24.13).
func withValidation(t *testing.T) (androidtool.BuildOptions, map[string]string) {
	t.Helper()
	dir, err := ValidationLayerDir()
	if err != nil {
		t.Fatal(Describe(err))
	}
	return androidtool.BuildOptions{ValidationLayerDir: dir}, map[string]string{"GLUTTER_VULKAN_VALIDATION": "1"}
}

// setRotation turns the emulator (0 portrait, 1 landscape, 2 upside down, 3 the other landscape) and
// turns it back to portrait when the test ends.
func setRotation(ctx context.Context, t *testing.T, e *Emulator, rotation int) {
	t.Helper()
	shell(ctx, t, e, "settings", "put", "system", "accelerometer_rotation", "0")
	t.Cleanup(func() {
		_, _ = e.ADB.Output(context.Background(), "shell", "settings", "put", "system", "user_rotation", "0")
	})
	shell(ctx, t, e, "settings", "put", "system", "user_rotation", fmt.Sprint(rotation))
	// The turn takes a while, and longer right after another test turned it back: wait until the
	// window manager reports it (a fixed sleep raced with it), then let the activity settle.
	want := fmt.Sprintf("mCurrentRotation=ROTATION_%d", rotation*90)
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		out, err := e.ADB.Output(ctx, "shell", "dumpsys", "window", "displays")
		if err != nil || !strings.Contains(string(out), "mCurrentRotation=") {
			break // a system that does not report it: the settle time below is all there is
		}
		if strings.Contains(string(out), want) {
			break
		}
		time.Sleep(250 * time.Millisecond)
	}
	time.Sleep(2 * time.Second)
}

// checkNoValidationErrors fails when the validation layer said anything of the run.
func checkNoValidationErrors(t *testing.T, files map[string][]byte) {
	t.Helper()
	if msg := strings.TrimSpace(string(files["validation.txt"])); msg != "" {
		t.Errorf("the validation layer reported errors:\n%s", msg)
	}
	if dev := string(files["device.txt"]); !strings.Contains(dev, "vulkan:") {
		t.Errorf("the parity run did not use Vulkan: %q", dev)
	}
}

// TestVulkanParityWithSoftAndValidation draws every proof scene through the explicit renderer on the
// emulator's Vulkan device, with the validation layer on, and compares with the software renderer's
// images drawn on the device (step 25.5).
func TestVulkanParityWithSoftAndValidation(t *testing.T) {
	e := Shared(t, "glutter-37")
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Minute)
	defer cancel()
	opts, extras := withValidation(t)
	files := runParity(ctx, t, e, "vulkan", extras, opts)
	checkNoValidationErrors(t, files)
	checkParity(t, files)
}

// TestVulkanParityInLandscapeWithValidation is the same with the emulator turned: the swapchain then
// has a pre-transform, its images are turned, and the validation layer checks the whole sequence.
func TestVulkanParityInLandscapeWithValidation(t *testing.T) {
	e := Shared(t, "glutter-37")
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Minute)
	defer cancel()
	opts, extras := withValidation(t)
	setRotation(ctx, t, e, 1)
	files := runParity(ctx, t, e, "vulkan", extras, opts)
	checkNoValidationErrors(t, files)
	checkParity(t, files)
}

// TestVulkanDrawsUprightInEveryOrientation turns the emulator through the four rotations while the
// counter runs with Vulkan and with soft: when the swapchain has a pre-transform (the log says which)
// the frame is drawn rotated to it, and either way the screen shows the same upright counter: the
// Vulkan screen equals the software one (the part below the status bar, whose clock differs).
func TestVulkanDrawsUprightInEveryOrientation(t *testing.T) {
	e := Shared(t, "glutter-37")
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Minute)
	defer cancel()
	appID := installApp(ctx, t, e, "./examples/counter")
	t.Cleanup(func() { _, _ = e.ADB.Output(context.Background(), "shell", "am", "force-stop", appID) })
	shot := func(renderer string) (*image.RGBA, string) {
		t.Helper()
		_, _ = e.ADB.Output(ctx, "shell", "am", "force-stop", appID)
		if err := e.Launch(ctx, appID, map[string]string{"GLUTTER_RENDERER": renderer}); err != nil {
			t.Fatal(Describe(err))
		}
		log, err := e.WaitLog(ctx, appID, "renderer chosen", time.Minute)
		if err != nil {
			t.Fatal(Describe(err))
		}
		time.Sleep(3 * time.Second)
		b, err := e.ADB.Screencap(ctx)
		if err != nil {
			t.Fatal(Describe(err))
		}
		return decodePNG(t, b), log
	}
	preRotated := false
	defer func() {
		if !preRotated {
			t.Error("no orientation made a swapchain with a pre-transform: the pre-rotation was not exercised")
		}
	}()
	for rotation := 0; rotation < 4; rotation++ {
		t.Run(fmt.Sprintf("rotation %d", rotation), func(t *testing.T) {
			setRotation(ctx, t, e, rotation)
			soft, _ := shot("soft")
			vk, log := shot("vulkan")
			// The system reports the transform of a surface when it likes (for a half turn, which
			// changes no size, often not at all: the compositor then turns the frame, correctly);
			// what the swapchain was made with is in the log.
			for turns := 1; turns < 4; turns++ {
				if strings.Contains(log, fmt.Sprintf("pre_rotation=%d", turns)) {
					preRotated = true
				}
			}
			for _, l := range strings.Split(log, "\n") {
				if strings.Contains(l, "Vulkan swapchain") {
					t.Log(strings.TrimSpace(l))
				}
			}
			if vk.Rect != soft.Rect {
				t.Fatalf("the Vulkan screen is %v, the software one %v", vk.Rect, soft.Rect)
			}
			wantSize := image.Pt(1080, 2400)
			if rotation%2 == 1 {
				wantSize = image.Pt(2400, 1080)
			}
			if vk.Rect.Size() != wantSize {
				t.Errorf("the screen is %v, want %v", vk.Rect.Size(), wantSize)
			}
			band := image.Rect(0, 160, vk.Rect.Dx(), vk.Rect.Dy()-120)
			gputest.Tolerance{Over8Permille: 1}.Check(t, "below the status bar", gputest.DiffRect(vk, soft, band))
		})
	}
}

// TestAutoChoosesVulkanOnTheEmulator checks `auto` on the emulator, which has Android 17 and Vulkan
// 1.3 on its (virtual) GPU, and the log that says what was chosen and on what: the device, the
// Vulkan version, the swapchain (step 25.5).
func TestAutoChoosesVulkanOnTheEmulator(t *testing.T) {
	e := Shared(t, "glutter-37")
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Minute)
	defer cancel()
	appID := installApp(ctx, t, e, "./examples/counter")
	t.Cleanup(func() { _, _ = e.ADB.Output(context.Background(), "shell", "am", "force-stop", appID) })
	if err := e.Launch(ctx, appID, nil); err != nil {
		t.Fatal(Describe(err))
	}
	log, err := e.WaitLog(ctx, appID, "renderer chosen", time.Minute)
	if err != nil {
		t.Fatal(Describe(err))
	}
	for _, want := range []string{`INFO Vulkan device device="vulkan: `, "api=1.", "INFO Vulkan swapchain", "present_mode=", `INFO renderer chosen renderer="vulkan: `} {
		if !strings.Contains(log, want) {
			t.Errorf("the log lacks %q:\n%s", want, log)
		}
	}
	if strings.Contains(log, "renderer not usable") {
		t.Errorf("auto tried a renderer that was not usable:\n%s", log)
	}
}

// TestWithoutVulkanNamedFailsAndAutoUsesGLES starts an emulator without Vulkan (-feature -Vulkan):
// GLUTTER_RENDERER=vulkan fails with the tag of the Vulkan error and no fallback, and auto says why
// Vulkan was not used and draws with gles.
func TestWithoutVulkanNamedFailsAndAutoUsesGLES(t *testing.T) {
	StopShared() // one emulator at a time
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Minute)
	defer cancel()
	e, err := Start(ctx, Options{AVD: "glutter-37", Args: []string{"-feature", "-Vulkan"}})
	if err != nil {
		t.Fatalf("starting glutter-37 without Vulkan: %v", Describe(err))
	}
	t.Cleanup(e.Stop) // registered first, so it runs after the cleanup below that still talks to the emulator
	appID := installApp(ctx, t, e, "./examples/counter")
	t.Cleanup(func() { _, _ = e.ADB.Output(context.Background(), "shell", "am", "force-stop", appID) })

	if err := e.Launch(ctx, appID, map[string]string{"GLUTTER_RENDERER": "vulkan"}); err != nil {
		t.Fatal(Describe(err))
	}
	if err := e.WaitExit(ctx, appID, time.Minute); err != nil {
		log, _ := e.Log(ctx, appID)
		t.Fatalf("the app that asked for Vulkan still runs: %s\n%s", Describe(err), log)
	}
	// The error that ended Run is the last thing the app logs.
	log, err := e.WaitLog(ctx, appID, "ERROR glutter:", 30*time.Second)
	if err != nil {
		full, _ := e.FullLog(ctx)
		var about []string
		for _, l := range strings.Split(full, "\n") {
			if strings.Contains(l, "glutter") || strings.Contains(l, "AndroidRuntime") || strings.Contains(l, "ActivityManager") || strings.Contains(l, "ActivityTaskManager") || strings.Contains(l, "libc ") {
				if !strings.Contains(l, "adbd") && !strings.Contains(l, "logdr") {
					about = append(about, l)
				}
			}
		}
		t.Fatalf("%s\n%s", Describe(err), strings.Join(about, "\n"))
	}
	if !strings.Contains(log, "err.Tag=Vulkan") {
		t.Errorf("the log does not say that Vulkan failed with the tag of its error:\n%s", log)
	}
	if strings.Contains(log, "renderer chosen") {
		t.Errorf("a renderer was chosen although Vulkan was asked for by name:\n%s", log)
	}

	if err := e.Launch(ctx, appID, nil); err != nil {
		t.Fatal(Describe(err))
	}
	log, err = e.WaitLog(ctx, appID, "renderer chosen", time.Minute)
	if err != nil {
		t.Fatal(Describe(err))
	}
	for _, want := range []string{"renderer not usable", "renderer=vulkan", "tag=Vulkan", `renderer chosen renderer="gles: `} {
		if !strings.Contains(log, want) {
			t.Errorf("the log of auto lacks %q:\n%s", want, log)
		}
	}
}

// TestVulkanRunsTheScenesOfTheExplicitDevice runs the scenes that every backend runs (SPEC §27.1, step
// 30.1: formats, depth, multisampling, texture kinds, four attachments, clip space, topologies, stencil,
// vertex formats) on the emulator's Vulkan device with the validation layer on.
func TestVulkanRunsTheScenesOfTheExplicitDevice(t *testing.T) {
	e := Shared(t, "glutter-37")
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Minute)
	defer cancel()
	opts, extras := withValidation(t)
	appID := installAppWith(ctx, t, e, "./examples/dev/android-scenes", opts)
	if err := e.Launch(ctx, appID, extras); err != nil {
		t.Fatal(Describe(err))
	}
	if err := e.WaitExit(ctx, appID, 4*time.Minute); err != nil {
		log, _ := e.Log(ctx, appID)
		t.Fatalf("%s\n%s", Describe(err), log)
	}
	files, err := e.PullAppDir(ctx, appID, "files/scenes")
	if err != nil {
		t.Fatal(Describe(err))
	}
	if _, ok := files["DONE"]; !ok {
		log, _ := e.Log(ctx, appID)
		t.Fatalf("the run did not finish (files: %d)\n%s", len(files), log)
	}
	checkNoValidationErrors(t, files)
	ok := 0
	for _, line := range strings.Split(strings.TrimSpace(string(files["results.txt"])), "\n") {
		if strings.HasPrefix(line, "ok ") {
			ok++
			continue
		}
		t.Error(line)
	}
	if ok < 76 {
		t.Errorf("only %d parts of the scenes ran", ok)
	}
}

// denseEdgesTolerance is the tolerance of the scene retained-edges on the emulator: 900 items with their edges in 480x360, where
// the edges are most of what is drawn. SwiftShader places the samples of a thin line otherwise than lavapipe: the picture is 44
// pixels in a thousand off by more than 8, 14 by more than 32, and 105 pixels by more than 96. The same scene drawn an item at a
// time on the emulator is off as much (step 71.2), so it is the device, not the retained edges. A picture without its edges is off
// in 5,620 pixels by more than 96, which this still fails.
var denseEdgesTolerance = gputest.Tolerance{Over8Permille: 60, Over32Permille: 20, Over96: 300}

// TestVulkanDrawsTheScenesOfThe3DView draws the scenes of the 3D view (internal/scenetest, step 30.9) through package gpu on the
// emulator's Vulkan device with the validation layer on, and compares each picture with the golden that Vulkan on lavapipe made,
// within gputest.ScenesTolerance (SPEC §27.12).
func TestVulkanDrawsTheScenesOfThe3DView(t *testing.T) {
	e := Shared(t, "glutter-37")
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Minute)
	defer cancel()
	// The validation layer is used when the owner has put it in .android-test/vvl; the pictures are compared either way.
	var opts androidtool.BuildOptions
	var extras map[string]string
	validated := false
	if dir, err := ValidationLayerDir(); err == nil {
		opts, extras, validated = androidtool.BuildOptions{ValidationLayerDir: dir}, map[string]string{"GLUTTER_VULKAN_VALIDATION": "1"}, true
	} else {
		t.Logf("running without the validation layer: %s", Describe(err))
	}
	appID := installAppWith(ctx, t, e, "./examples/dev/android-viewport3d", opts)
	if err := e.Launch(ctx, appID, extras); err != nil {
		t.Fatal(Describe(err))
	}
	if err := e.WaitExit(ctx, appID, 4*time.Minute); err != nil {
		log, _ := e.Log(ctx, appID)
		t.Fatalf("%s\n%s", Describe(err), log)
	}
	files, err := e.PullAppDir(ctx, appID, "files/viewport3d")
	if err != nil {
		t.Fatal(Describe(err))
	}
	if _, ok := files["DONE"]; !ok {
		log, _ := e.Log(ctx, appID)
		t.Fatalf("the run did not finish (files: %d)\n%s", len(files), log)
	}
	if validated {
		checkNoValidationErrors(t, files)
	} else if dev := string(files["device.txt"]); !strings.Contains(dev, "vulkan:") {
		t.Errorf("the run did not use Vulkan: %q", dev)
	}
	if msg := strings.TrimSpace(string(files["errors.txt"])); msg != "" {
		t.Errorf("scenes failed:\n%s", msg)
	}
	compared := 0
	for name, data := range files {
		if !strings.HasSuffix(name, ".png") {
			continue
		}
		got, err := png.Decode(bytes.NewReader(data))
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		want, err := goldens.ReadPNG(filepath.Join("..", "..", "viewport3d", "testdata", "goldens", name))
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		gotRGBA := image.NewRGBA(got.Bounds())
		draw.Draw(gotRGBA, got.Bounds(), got, got.Bounds().Min, draw.Src)
		if gotRGBA.Bounds() != want.Bounds() {
			t.Errorf("%s: the picture is %v, the golden %v", name, gotRGBA.Bounds(), want.Bounds())
			continue
		}
		tol := gputest.ScenesTolerance
		if name == "retained-edges.png" {
			tol = denseEdgesTolerance
		}
		tol.Check(t, name, gputest.DiffRect(gotRGBA, want, want.Bounds()))
		compared++
	}
	if compared < 16 {
		t.Errorf("only %d scenes were compared, want every one", compared)
	}
}
