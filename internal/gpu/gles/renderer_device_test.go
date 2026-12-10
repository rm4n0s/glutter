package gles

import (
	"bytes"
	"fmt"
	"image"
	"log/slog"
	"slices"
	"strings"
	"testing"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/glutter/internal/gpu"
	"github.com/rm4n0s/glutter/internal/gpu/explicit"
	"github.com/rm4n0s/glutter/ui"
)

// deviceRenderer is a renderer over the fake GL with RendererOpts.GPUDevice, the events it sent, its registry of
// textures and its log.
type deviceRenderer struct {
	r      *Renderer
	gl     *fakeGL
	events []explicit.DeviceEvent
	reg    *explicit.TextureRegistry
	log    *bytes.Buffer
}

func newDeviceRenderer(t *testing.T, device, floatTargets bool, opts ...RendererOpts) *deviceRenderer {
	t.Helper()
	dr := &deviceRenderer{reg: explicit.NewTextureRegistry(), log: &bytes.Buffer{}}
	o := RendererOpts{}
	if len(opts) == 1 {
		o = opts[0]
	}
	o.GPUDevice, o.Textures = device, dr.reg
	o.OnDevice = func(e explicit.DeviceEvent) { dr.events = append(dr.events, e) }
	o.Log = slog.New(slog.NewTextHandler(dr.log, nil))
	dr.r, _, dr.gl = newTestRenderer(o)
	if floatTargets {
		dr.gl.extensionList = append(dr.gl.extensionList, extColorBufferFloat)
	}
	return dr
}

// frame renders the scene into a 64 x 64 surface of the first window.
func (dr *deviceRenderer) frame(t *testing.T, scene *ui.Scene) {
	t.Helper()
	if len(dr.r.surfaces) == 0 {
		if _, err := dr.r.Attach(waylandHandle); err != nil {
			t.Fatal(err)
		}
	}
	for s := range dr.r.surfaces {
		if err := dr.r.Render(s, scene, ui.Size{Width: 64, Height: 64}, 1); err != nil {
			t.Fatal(err)
		}
	}
}

func eventKinds(events []explicit.DeviceEvent) []string {
	var out []string
	for _, e := range events {
		out = append(out, e.Kind.String())
	}
	return out
}

func TestTheRendererOpensItsGPUDeviceAtTheFirstFrame(t *testing.T) {
	tests := []struct {
		name          string
		device, float bool
		before, after explicit.HostState
		events        []string
		logged        int
	}{
		{"without the option (Linux, Android)", false, true, explicit.HostUnavailable, explicit.HostUnavailable, nil, 0},
		{"WebGL 2 with float color targets", true, true, explicit.HostPending, explicit.HostReady, []string{"opened"}, 0},
		{"WebGL 2 without float color targets", true, false, explicit.HostPending, explicit.HostUnavailable, nil, 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dr := newDeviceRenderer(t, tt.device, tt.float)
			if got := dr.r.GPUDeviceState(); got != tt.before {
				t.Errorf("state before the first frame = %v, want %v", got, tt.before)
			}
			dr.frame(t, nil)
			dr.frame(t, nil)
			if got := dr.r.GPUDeviceState(); got != tt.after {
				t.Errorf("state after two frames = %v, want %v", got, tt.after)
			}
			if got := eventKinds(dr.events); !slices.Equal(got, tt.events) {
				t.Errorf("events = %v, want %v", got, tt.events)
			}
			if len(dr.events) == 1 && dr.events[0].Device != explicit.Device(dr.r.gpuDev) {
				t.Errorf("the event's device is not the renderer's")
			}
			if n := strings.Count(dr.log.String(), "no GPU device: the WebGL 2 context has no EXT_color_buffer_float"); n != tt.logged {
				t.Errorf("logged %d times, want %d:\n%s", n, tt.logged, dr.log.String())
			}
			d := dr.r.gpuDev
			if err := dr.r.Close(); err != nil {
				t.Fatal(err)
			}
			want := tt.events
			if tt.after == explicit.HostReady {
				want = append(slices.Clone(want), "closed")
				if !d.closed {
					t.Error("Close did not close the device")
				}
			}
			if got := eventKinds(dr.events); !slices.Equal(got, want) {
				t.Errorf("events after Close = %v, want %v", got, want)
			}
		})
	}
}

func TestTheRendererPollsItsGPUDeviceAtEachFrame(t *testing.T) {
	dr := newDeviceRenderer(t, true, true)
	dr.frame(t, nil)
	enc, err := dr.r.gpuDev.Begin()
	if err != nil {
		t.Fatal(err)
	}
	ran := 0
	enc.OnComplete(func() { ran++ })
	if err := enc.Submit(); err != nil {
		t.Fatal(err)
	}
	if ran != 0 {
		t.Fatal("OnComplete ran inside Submit")
	}
	dr.frame(t, nil)
	if ran != 1 {
		t.Errorf("OnComplete ran %d times after the frame, want 1", ran)
	}
}

func TestALostContextLosesTheGPUDevice(t *testing.T) {
	tests := []struct {
		name string
		// between says that the context is lost and restored between two frames, with no frame that saw it lost.
		between bool
	}{
		{"a frame while the context is lost", false},
		{"lost and restored between two frames", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var events []explicit.DeviceEvent
			var loadsAtEvent []int
			reg := explicit.NewTextureRegistry()
			var e *lossyEGL
			r, e := newLossyRenderer(RendererOpts{GPUDevice: true, Textures: reg, OnDevice: func(ev explicit.DeviceEvent) {
				events = append(events, ev)
				loadsAtEvent = append(loadsAtEvent, len(e.loads))
			}})
			e.extensions = []string{extColorBufferFloat}
			s, err := r.Attach(gpu.SurfaceHandle{Kind: gpu.SurfaceKindWeb})
			if err != nil {
				t.Fatal(err)
			}
			size := ui.Size{Width: 32, Height: 32}
			if err := r.Render(s, nil, size, 1); err != nil {
				t.Fatal(err)
			}
			first := r.gpuDev
			if first == nil {
				t.Fatal("no device after the first frame")
			}
			tex, err := first.NewTexture(explicit.TextureDesc{Width: 4, Height: 4, Format: explicit.TextureFormatRGBA8Unorm, Usage: explicit.TextureSampled | explicit.TextureCopySource})
			if err != nil {
				t.Fatal(err)
			}
			reg.Register(first, tex)
			enc, err := first.Begin()
			if err != nil {
				t.Fatal(err)
			}
			var readErr error
			enc.ReadTextureBytes(tex, image.Rect(0, 0, 4, 4), func(_ []byte, _ int, err error) { readErr = err })
			if err := enc.Submit(); err != nil {
				t.Fatal(err)
			}
			e.loads[0].neverSignal = true

			e.onLost()
			if !tt.between {
				if err := r.Render(s, nil, size, 1); err != nil {
					t.Fatal(err)
				}
				if got := r.GPUDeviceState(); got != explicit.HostPending {
					t.Errorf("state while the context is lost = %v", got)
				}
			}
			e.onRestored()
			if err := r.Render(s, nil, size, 1); err != nil {
				t.Fatal(err)
			}
			if got := eventKinds(events); !slices.Equal(got, []string{"opened", "lost", "opened"}) {
				t.Fatalf("events = %v", got)
			}
			// The loss was told before the context was made again: one GL was loaded then.
			if loadsAtEvent[1] != 1 || loadsAtEvent[2] != 2 {
				t.Errorf("GLs loaded at the events = %v, want [1 1 2]", loadsAtEvent)
			}
			lost := events[1]
			if lost.Device != explicit.Device(first) || events[2].Device == explicit.Device(first) || events[2].Device != explicit.Device(r.gpuDev) {
				t.Error("the events do not name the old and the new device")
			}
			if appErr, ok := errors.FromError(lost.Err); !ok || !appErr.HasRoute("Renderer.loseDevice.WebGLContextLost") {
				t.Errorf("the loss's error = %v", lost.Err)
			}
			if appErr, ok := errors.FromError(readErr); !ok || appErr.Tag != explicit.TagGPUDeviceLost {
				t.Errorf("the waiting read got %v, want GPUDeviceLost", readErr)
			}
			if reg.Len() != 0 {
				t.Errorf("the registry kept %d textures of the lost device", reg.Len())
			}
			if got := r.GPUDeviceState(); got != explicit.HostReady {
				t.Errorf("state after the restoration = %v", got)
			}
		})
	}
}

// textureScene is a scene with one texture layer of 40 x 20 pixels at 10, 10.
func textureScene(id int64, q ui.FilterQuality) *ui.Scene {
	b := ui.NewSceneBuilder()
	b.AddTexture(id, ui.AddTextureOpts{Offset: ui.Offset{Dx: 10, Dy: 10}, Width: 40, Height: 20, FilterQuality: q})
	return b.Build()
}

func TestATextureLayerDrawsTheDevicesTexture(t *testing.T) {
	formats := []struct {
		name   string
		format explicit.TextureFormat
		linear float32
	}{
		{"RGBA8Unorm", explicit.TextureFormatRGBA8Unorm, 0},
		{"BGRA8Unorm", explicit.TextureFormatBGRA8Unorm, 0},
		{"RGBA16Float", explicit.TextureFormatRGBA16Float, 1},
	}
	qualities := []ui.FilterQuality{ui.FilterQualityNone, ui.FilterQualityLow, ui.FilterQualityMedium, ui.FilterQualityHigh}
	for _, f := range formats {
		for _, q := range qualities {
			t.Run(fmt.Sprintf("%s with quality %d", f.name, q), func(t *testing.T) {
				dr := newDeviceRenderer(t, true, true)
				dr.frame(t, nil)
				tex, err := dr.r.gpuDev.NewTexture(explicit.TextureDesc{Width: 8, Height: 8, Format: f.format, Usage: explicit.TextureSampled})
				if err != nil {
					t.Fatal(err)
				}
				id := dr.reg.Register(dr.r.gpuDev, tex)
				dr.gl.resetCalls()
				dr.frame(t, textureScene(id, q))
				if st := dr.r.LastFrame(); st.Drawn != 1 || st.Skipped != 0 {
					t.Errorf("stats = %+v, want one command drawn", st)
				}
				gt := tex.(*gpuTexture)
				calls := strings.Join(dr.gl.log, "\n")
				for _, want := range []string{
					fmt.Sprintf("bindTexture%d %d", glTexture2D, gt.id),
					fmt.Sprintf("texParameteri%d %d %d", glTexture2D, glTextureMinFilter, glLinearMipmapNearest),
					fmt.Sprintf("texParameteri%d %d %d", glTexture2D, glTextureWrapS, glClampToEdge),
				} {
					if !strings.Contains(calls, want+"\n") {
						t.Errorf("no call %q in\n%s", want, calls)
					}
				}
				data := dr.r.builder.frame.data[pipeImage]
				if len(data) != 32 {
					t.Fatalf("%d floats of image instances, want one instance", len(data))
				}
				if data[11] != f.linear {
					t.Errorf("the linear flag = %v, want %v", data[11], f.linear)
				}
				if data[25] != float32(q-ui.FilterQualityNone) {
					t.Errorf("the quality = %v, want %v", data[25], q-ui.FilterQualityNone)
				}
				// The layer's rectangle in pixels (the box of an axis-aligned rectangle; the quad is a pixel larger for
				// the smooth edge).
				if data[20] != 10 || data[21] != 10 || data[22] != 50 || data[23] != 30 {
					t.Errorf("the box = %v", data[20:24])
				}
				// The texture is the device's: the frame does not delete it, and its Destroy forgets the binding.
				if dr.gl.calls["deleteTexture"] != 0 {
					t.Error("the frame deleted a texture")
				}
				tex.Destroy()
				if slices.Contains(dr.r.ctx.dev.state.texture[:], gt.id) && gt.id != 0 {
					t.Error("the 2D device still has the destroyed texture bound")
				}
			})
		}
	}
}

func TestATextureLayerThatCannotBeDrawnDrawsNothingAndIsLoggedOnce(t *testing.T) {
	tests := []struct {
		name   string
		make   func(t *testing.T, dr *deviceRenderer) int64
		reason string
	}{
		{"an id that is not registered", func(*testing.T, *deviceRenderer) int64 { return 99 }, "the texture is not registered"},
		{"a destroyed texture", func(t *testing.T, dr *deviceRenderer) int64 {
			tex := mustTexture(t, dr.r.gpuDev, explicit.TextureDesc{Width: 4, Height: 4, Format: explicit.TextureFormatRGBA8Unorm, Usage: explicit.TextureSampled})
			id := dr.reg.Register(dr.r.gpuDev, tex)
			tex.Destroy()
			return id
		}, "the texture was destroyed"},
		{"a format the image program cannot read", func(t *testing.T, dr *deviceRenderer) int64 {
			tex := mustTexture(t, dr.r.gpuDev, explicit.TextureDesc{Width: 4, Height: 4, Format: explicit.TextureFormatR32Float, Usage: explicit.TextureSampled})
			return dr.reg.Register(dr.r.gpuDev, tex)
		}, "the format of the texture is not RGBA8Unorm, BGRA8Unorm or RGBA16Float"},
		{"a texture shaders do not sample", func(t *testing.T, dr *deviceRenderer) int64 {
			tex := mustTexture(t, dr.r.gpuDev, explicit.TextureDesc{Width: 4, Height: 4, Format: explicit.TextureFormatRGBA8Unorm, Usage: explicit.TextureRenderTarget})
			return dr.reg.Register(dr.r.gpuDev, tex)
		}, "the texture is not a 2D texture of one sample that shaders sample"},
		{"a texture of another device", func(t *testing.T, dr *deviceRenderer) int64 {
			other := newTestGPUDevice(t, nil)
			tex := mustTexture(t, other, explicit.TextureDesc{Width: 4, Height: 4, Format: explicit.TextureFormatRGBA8Unorm, Usage: explicit.TextureSampled})
			return dr.reg.Register(other, tex)
		}, "the texture is not registered"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dr := newDeviceRenderer(t, true, true)
			dr.frame(t, nil)
			id := tt.make(t, dr)
			for range 3 {
				dr.frame(t, textureScene(id, ui.FilterQualityLow))
				if n := len(dr.r.builder.frame.data[pipeImage]); n != 0 {
					t.Fatalf("%d floats of image instances, want none", n)
				}
				if st := dr.r.LastFrame(); st.Commands != 1 || st.Drawn != 1 {
					t.Errorf("stats = %+v, want the command done with nothing drawn", st)
				}
			}
			out := dr.log.String()
			if n := strings.Count(out, "a texture layer draws nothing"); n != 1 || !strings.Contains(out, tt.reason) {
				t.Errorf("logged %d times, want once with %q:\n%s", n, tt.reason, out)
			}
		})
	}
	t.Run("without a device the layer is skipped as before", func(t *testing.T) {
		dr := newDeviceRenderer(t, false, true)
		dr.frame(t, textureScene(1, ui.FilterQualityLow))
		if st := dr.r.LastFrame(); st.Commands != 1 || st.Skipped != 1 || st.Drawn != 0 {
			t.Errorf("stats = %+v, want the command skipped", st)
		}
		if dr.log.Len() != 0 {
			t.Errorf("the renderer logged (the engine does):\n%s", dr.log.String())
		}
	})
}

func TestTheRasterCacheNeverKeepsATextureLayer(t *testing.T) {
	dr := newDeviceRenderer(t, true, true, RendererOpts{RasterCacheAfter: 1})
	dr.frame(t, nil)
	tex := mustTexture(t, dr.r.gpuDev, explicit.TextureDesc{Width: 4, Height: 4, Format: explicit.TextureFormatRGBA8Unorm, Usage: explicit.TextureSampled})
	id := dr.reg.Register(dr.r.gpuDev, tex)
	var kept *ui.OffsetEngineLayer
	for i := range 4 {
		b := ui.NewSceneBuilder()
		if kept == nil {
			kept = b.PushOffset(5, 5)
			b.AddTexture(id, ui.AddTextureOpts{Width: 20, Height: 20})
			b.Pop()
		} else {
			b.AddRetained(kept)
		}
		dr.frame(t, b.Build())
		if st := dr.r.LastFrame(); st.CachedLayersMade != 0 || st.CachedLayersDrawn != 0 || st.Drawn != 1 {
			t.Errorf("frame %d: %+v, want the texture drawn and nothing cached", i, st)
		}
	}
}

func TestTheTextureVersionRedrawsATextureLayer(t *testing.T) {
	dr := newDeviceRenderer(t, true, true)
	dr.frame(t, nil)
	tex := mustTexture(t, dr.r.gpuDev, explicit.TextureDesc{Width: 4, Height: 4, Format: explicit.TextureFormatRGBA8Unorm, Usage: explicit.TextureSampled})
	id := dr.reg.Register(dr.r.gpuDev, tex)
	for s := range dr.r.surfaces {
		if s.tracker.TextureVersion == nil || s.tracker.TextureVersion(id) != 1 {
			t.Fatal("the damage tracker does not read the registry's versions")
		}
		dr.reg.MarkFrameAvailable(id)
		if s.tracker.TextureVersion(id) != 2 {
			t.Error("a new frame of the texture did not change its version")
		}
	}
}

// TestADeviceSubmissionLeavesThe2DFrameAsAResetDoes: gpu.View submits while the scene is built, before the frame of
// the 2D renderer; the frame after a submission makes the same GL calls as one after a plain ResetState of the 2D
// device, so nothing that the submission set is left for the 2D renderer to trip on.
func TestADeviceSubmissionLeavesThe2DFrameAsAResetDoes(t *testing.T) {
	dr := newDeviceRenderer(t, true, true)
	scene := cachedThingsScene()
	dr.frame(t, scene)
	ds := newDrawSceneOn(t, dr.r.gpuDev, dr.gl)
	ds.pass.End()
	if err := ds.enc.Submit(); err != nil {
		t.Fatal(err)
	}
	dr.frame(t, scene)

	dr.r.ctx.dev.ResetState()
	dr.gl.resetCalls()
	dr.frame(t, scene)
	reset := slices.Clone(dr.gl.log)

	ds = newDrawSceneOn(t, dr.r.gpuDev, dr.gl)
	ds.pass.SetScissor(image.Rect(0, 0, 4, 4))
	ds.pass.DrawIndexed(3, 1, 0, 0, 0)
	ds.pass.End()
	if err := ds.enc.Submit(); err != nil {
		t.Fatal(err)
	}
	dr.gl.resetCalls()
	dr.frame(t, scene)
	// The frame puts back what the submission owes the 2D state (settle, which ends with a reset), then draws as after a reset.
	after := dr.gl.log
	if len(after) <= len(reset) || !slices.Equal(after[len(after)-len(reset):], reset) || !slices.Contains(after[:len(after)-len(reset)], "disable3024") {
		t.Errorf("the frame after a submission\n%s\nthe frame after a reset\n%s", strings.Join(after, "\n"), strings.Join(reset, "\n"))
	}
}

// TestASourceOfFramesIsDrawnWithoutAGPUDevice draws a texture layer of a source of frames (package video, step 84.1) with
// the renderer of Linux and Android, which has no GPUDevice: nothing before its first frame, then the frame from one
// texture of the source, uploaded only when the frame changes, and given back to the pool when no layer has drawn it for
// gpu.IdleFrames frames.
func TestASourceOfFramesIsDrawnWithoutAGPUDevice(t *testing.T) {
	dr := newDeviceRenderer(t, false, false)
	var cur *ui.Image
	id := dr.reg.RegisterFrames(func() *ui.Image { return cur })
	scene := textureScene(id, ui.FilterQualityLow)
	uploads := func() int {
		n := 0
		for _, b := range dr.gl.uploads {
			if b == 8*6*4 || b == 10*10*4 {
				n++
			}
		}
		return n
	}
	inUse := func() int { s := dr.r.ctx.dev.Stats(); return s.Textures - s.FreeTextures }
	dr.frame(t, nil)
	dr.frame(t, scene)
	if st := dr.r.LastFrame(); st.Drawn != 1 || len(dr.r.builder.frame.data[pipeImage]) != 0 {
		t.Errorf("a source without a frame: stats %+v, %d floats of images", st, len(dr.r.builder.frame.data[pipeImage]))
	}
	steps := []struct {
		name        string
		frame       *ui.Image
		wantUploads int
	}{
		{"the first frame", ui.NewImageFromRGBA(make([]byte, 8*6*4), 8, 6), 1},
		{"the same frame", nil, 1},
		{"a new frame", ui.NewImageFromRGBA(make([]byte, 8*6*4), 8, 6), 2},
		{"a frame of another size", ui.NewImageFromRGBA(make([]byte, 10*10*4), 10, 10), 3},
	}
	used := 0
	for i, s := range steps {
		if s.frame != nil {
			cur = s.frame
			dr.reg.MarkFrameAvailable(id)
		}
		dr.frame(t, scene)
		if st := dr.r.LastFrame(); st.Drawn != 1 || st.Skipped != 0 {
			t.Errorf("%s: stats %+v, want one command drawn", s.name, st)
		}
		if n := len(dr.r.builder.frame.data[pipeImage]); n != 32 {
			t.Errorf("%s: %d floats of image instances, want one instance", s.name, n)
		}
		if n := uploads(); n != s.wantUploads {
			t.Errorf("%s: %d uploads of a frame, want %d", s.name, n, s.wantUploads)
		}
		if i == 0 {
			used = inUse()
		} else if n := inUse(); n != used {
			t.Errorf("%s: %d textures in use, want %d (one for the source)", s.name, n, used)
		}
	}
	empty := ui.NewSceneBuilder().Build()
	for range gpu.IdleFrames + 2 {
		dr.frame(t, empty)
	}
	if n := inUse(); n != used-1 {
		t.Errorf("%d textures in use after the layer went, want %d", n, used-1)
	}
	if strings.Contains(dr.log.String(), "draws nothing") {
		t.Errorf("a source of frames was logged: %s", dr.log.String())
	}
}

// TestASourceOfHostFramesIsCopiedFromThePlatformByWebGL draws a texture layer of a source whose frames the platform keeps (the
// web's <video>, step 84.3): the GL API copies the frame from the platform's handle (WebGL's texImage2D of the element) when the
// source's version changes, without the frame's pixels; an API that refuses the handle draws the pixels instead.
func TestASourceOfHostFramesIsCopiedFromThePlatformByWebGL(t *testing.T) {
	for _, refuse := range []bool{false, true} {
		t.Run(map[bool]string{false: "copied", true: "refused"}[refuse], func(t *testing.T) {
			dr := newDeviceRenderer(t, false, false)
			dr.gl.refuseHost = refuse
			pixelCalls := 0
			id := dr.reg.RegisterHostFrames(func() *ui.Image {
				pixelCalls++
				return ui.NewImageFromRGBA(make([]byte, 8*6*4), 8, 6)
			}, func() (any, int, int, bool) { return "video", 8, 6, true })
			scene := textureScene(id, ui.FilterQualityLow)
			dr.frame(t, nil)
			dr.frame(t, scene)
			dr.frame(t, scene)
			dr.reg.MarkFrameAvailable(id)
			dr.frame(t, scene)
			if st := dr.r.LastFrame(); st.Drawn != 1 || st.Skipped != 0 {
				t.Errorf("stats %+v, want one command drawn", st)
			}
			wantCopies, wantPixels := 2, false
			if refuse {
				wantCopies, wantPixels = 0, true
			}
			if n := len(dr.gl.hostUploads); n != wantCopies {
				t.Errorf("%d copies from the handle, want %d", n, wantCopies)
			}
			if (pixelCalls > 0) != wantPixels {
				t.Errorf("the frame's pixels were asked for %d times; want them asked: %v", pixelCalls, wantPixels)
			}
		})
	}
}
