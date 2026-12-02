package gles

import (
	"bytes"
	"fmt"
	"image"
	"slices"
	"testing"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/glutter/internal/gpu/explicit"
	"github.com/rm4n0s/glutter/internal/leaktest"
)

// call is a call as the fake logs it.
func call(name string, args ...any) string { return name + fmt.Sprint(args...) }

// filled returns n bytes that differ from byte to byte.
func filled(n int) []byte {
	out := make([]byte, n)
	for i := range out {
		out[i] = byte(i*7 + 3)
	}
	return out
}

// staging makes a buffer of copies that holds data, as the staging buffers of package gpu are.
func staging(t testing.TB, d *GPUDevice, data []byte) *gpuBuffer {
	t.Helper()
	b := mustBuffer(t, d, len(data), explicit.BufferCopySource)
	d.WriteBuffer(b, 0, data)
	return b
}

func TestTheCopiesMakeTheirGLCalls(t *testing.T) {
	rgba := explicit.TextureFormatRGBA8Unorm
	sampled := explicit.TextureSampled | explicit.TextureCopySource
	layout := explicit.BufferLayout{Offset: 16, BytesPerRow: 256, RowsPerImage: 4}
	box := explicit.TextureRegion{Origin: [3]int{2, 1, 0}, Size: [3]int{5, 3, 1}}
	tests := []struct {
		name string
		run  func(t *testing.T, d *GPUDevice, enc explicit.Encoder) []string
	}{
		{"a buffer into a buffer", func(t *testing.T, d *GPUDevice, enc explicit.Encoder) []string {
			src := staging(t, d, filled(64))
			dst := mustBuffer(t, d, 64, explicit.BufferCopyDestination|explicit.BufferVertex)
			enc.CopyBuffer(src, 8, dst, 20, 36)
			return []string{
				call("bindBuffer", glCopyReadBuffer, src.data), call("bindBuffer", glCopyWriteBuffer, dst.data),
				call("copyBufferSubData", glCopyReadBuffer, glCopyWriteBuffer, 8, 20, 36),
				call("bindBuffer", glCopyReadBuffer, 0), call("bindBuffer", glCopyWriteBuffer, 0),
			}
		}},
		{"a staging buffer into an index buffer", func(t *testing.T, d *GPUDevice, enc explicit.Encoder) []string {
			src := staging(t, d, filled(64))
			dst := mustBuffer(t, d, 64, explicit.BufferCopyDestination|explicit.BufferIndex)
			enc.CopyBuffer(src, 8, dst, 20, 36)
			return []string{
				call("copyBufferSubData", glCopyReadBuffer, glCopyWriteBuffer, 8, 20, 36),
				call("bindBuffer", glElementArrayBuffer, dst.index), call("bufferSubData", glElementArrayBuffer, 20, 36),
				call("bindBuffer", glElementArrayBuffer, 0),
			}
		}},
		{"a staging buffer into a texture", func(t *testing.T, d *GPUDevice, enc explicit.Encoder) []string {
			tex := mustTexture(t, d, explicit.TextureDesc{Width: 9, Height: 6, Format: rgba, Usage: sampled})
			enc.CopyBufferToTexture(staging(t, d, filled(16+256*2+20)), layout, tex, box)
			return []string{
				call("pixelStorei", glUnpackRowLength, 64), call("bindTexture", glTexture2D, tex.id),
				call("texSubImage2D", glTexture2D, 0, 2, 1, 5, 3, glRgba, glUnsignedByte),
			}
		}},
		{"a buffer of the GPU into a texture", func(t *testing.T, d *GPUDevice, enc explicit.Encoder) []string {
			tex := mustTexture(t, d, explicit.TextureDesc{Width: 9, Height: 6, Format: rgba, Usage: sampled})
			src := mustBuffer(t, d, 1024, explicit.BufferCopySource|explicit.BufferVertex)
			enc.CopyBufferToTexture(src, layout, tex, box)
			return []string{
				call("bindBuffer", glPixelUnpackBuffer, src.data), call("pixelStorei", glUnpackRowLength, 64),
				call("bindTexture", glTexture2D, tex.id), call("texSubImage2DFromBuffer", glTexture2D, 0, 2, 1, 5, 3, glRgba, glUnsignedByte, 16),
				call("bindTexture", glTexture2D, 0), call("pixelStorei", glUnpackRowLength, 0), call("bindBuffer", glPixelUnpackBuffer, 0),
			}
		}},
		{"a buffer of the GPU into two faces of a cube", func(t *testing.T, d *GPUDevice, enc explicit.Encoder) []string {
			cube := mustTexture(t, d, explicit.TextureDesc{Kind: explicit.TextureKindCube, Width: 8, Height: 8, DepthOrLayers: 6, Format: rgba, Usage: sampled})
			src := mustBuffer(t, d, 4096, explicit.BufferCopySource|explicit.BufferVertex)
			enc.CopyBufferToTexture(src, layout, cube, explicit.TextureRegion{Origin: [3]int{0, 0, 2}, Size: [3]int{4, 4, 2}})
			return []string{
				call("texSubImage2DFromBuffer", glTextureCubeMapPositiveX+2, 0, 0, 0, 4, 4, glRgba, glUnsignedByte, 16),
				call("texSubImage2DFromBuffer", glTextureCubeMapPositiveX+3, 0, 0, 0, 4, 4, glRgba, glUnsignedByte, 16+256*4),
			}
		}},
		{"a buffer of the GPU into layers of an array", func(t *testing.T, d *GPUDevice, enc explicit.Encoder) []string {
			arr := mustTexture(t, d, explicit.TextureDesc{Kind: explicit.TextureKind2DArray, Width: 8, Height: 8, DepthOrLayers: 3, Format: rgba, Usage: sampled})
			src := mustBuffer(t, d, 4096, explicit.BufferCopySource|explicit.BufferVertex)
			enc.CopyBufferToTexture(src, explicit.BufferLayout{BytesPerRow: 256, RowsPerImage: 5}, arr, explicit.TextureRegion{Origin: [3]int{0, 0, 1}, Size: [3]int{4, 4, 2}})
			return []string{
				call("pixelStorei", glUnpackImageHeight, 5),
				call("texSubImage3DFromBuffer", glTexture2DArray, 0, 0, 0, 1, 4, 4, 2, glRgba, glUnsignedByte, 0),
				call("pixelStorei", glUnpackImageHeight, 0),
			}
		}},
		{"a texture into a texture", func(t *testing.T, d *GPUDevice, enc explicit.Encoder) []string {
			src := mustTexture(t, d, rgbaTarget)
			dst := mustTexture(t, d, rgbaTarget)
			enc.CopyTexture(src, image.Rect(0, 0, 4, 4), dst, image.Pt(1, 2))
			return []string{
				call("framebufferTexture2D", glFramebuffer, glColorAttachment0, glTexture2D, src.id, 0),
				call("framebufferTexture2D", glFramebuffer, glColorAttachment0, glTexture2D, dst.id, 0),
				call("bindFramebuffer", glDrawFramebuffer), call("disable", glScissorTest),
				call("blitFramebuffer", 0, 0, 4, 4, 1, 2, 5, 6, glColorBufferBit, glNearest),
				call("bindFramebuffer", glFramebuffer, 0),
			}
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			g := &fakeGL{keepData: true}
			d := newTestGPUDevice(t, g)
			enc := mustBegin(t, d)
			n := len(g.log)
			want := tt.run(t, d, enc)
			got := callsAfter(g, n)
			if !has(got, want...) {
				t.Errorf("calls\n%v\nwant in order\n%v", got, want)
			}
			if err := enc.Submit(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestACopyIntoAnIndexBufferWritesItsBytes(t *testing.T) {
	g := &fakeGL{keepData: true}
	d := newTestGPUDevice(t, g)
	src := staging(t, d, filled(64))
	dst := mustBuffer(t, d, 64, explicit.BufferCopyDestination|explicit.BufferIndex)
	enc := mustBegin(t, d)
	enc.CopyBuffer(src, 8, dst, 20, 36)
	if err := enc.Submit(); err != nil {
		t.Fatal(err)
	}
	want := filled(64)[8:44]
	if got := g.data[dst.index][20:56]; !bytes.Equal(got, want) {
		t.Errorf("the index buffer has %v, want %v", got, want)
	}
	if got := g.data[dst.data][20:56]; !bytes.Equal(got, want) {
		t.Errorf("the buffer of copies has %v, want %v", got, want)
	}
}

// TestAnArrayOfSixLayersIsCopiedIntoTheFacesOfACube is what viewport3d does with an environment.
func TestAnArrayOfSixLayersIsCopiedIntoTheFacesOfACube(t *testing.T) {
	g := &fakeGL{}
	d := newTestGPUDevice(t, g)
	f16 := explicit.TextureFormatRGBA16Float
	arr := mustTexture(t, d, explicit.TextureDesc{Kind: explicit.TextureKind2DArray, Width: 8, Height: 8, DepthOrLayers: 6, Format: f16,
		Usage: explicit.TextureRenderTarget | explicit.TextureCopySource})
	cube := mustTexture(t, d, explicit.TextureDesc{Kind: explicit.TextureKindCube, Width: 8, Height: 8, DepthOrLayers: 6, Format: f16,
		Usage: explicit.TextureSampled | explicit.TextureRenderTarget})
	enc := mustBegin(t, d)
	for face := 0; face < 6; face++ {
		n := len(g.log)
		enc.CopyTexture(arr.Layer(0, face), image.Rect(0, 0, 8, 8), cube.Layer(0, face), image.Point{})
		want := []string{
			call("framebufferTextureLayer", glFramebuffer, glColorAttachment0, arr.id, 0, face),
			call("framebufferTexture2D", glFramebuffer, glColorAttachment0, glTextureCubeMapPositiveX+face, cube.id, 0),
			call("blitFramebuffer", 0, 0, 8, 8, 0, 0, 8, 8, glColorBufferBit, glNearest),
		}
		if got := callsAfter(g, n); !has(got, want...) {
			t.Errorf("face %d: calls\n%v\nwant in order\n%v", face, got, want)
		}
	}
	if err := enc.Submit(); err != nil {
		t.Fatal(err)
	}
}

func TestAReadWaitsForItsFence(t *testing.T) {
	tests := []struct {
		name   string
		gl     *fakeGL
		doneAt int // the Poll that runs done; 0 for none of the ten
	}{
		{"signaled at the first Poll", &fakeGL{keepData: true}, 1},
		{"signaled at the fourth Poll", &fakeGL{keepData: true, signalAfter: 3}, 4},
		{"never signaled", &fakeGL{keepData: true, neverSignal: true}, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			g := tt.gl
			d := newTestGPUDevice(t, g)
			soon := 0
			d.opts.Soon = func(fn func()) { soon++ }
			buffers := g.liveCount("buffer")
			tex := mustTexture(t, d, rgbaTarget)
			enc := mustBegin(t, d)
			ran := 0
			enc.ReadTextureBytes(tex, image.Rect(0, 0, 2, 2), func([]byte, int, error) { ran++ })
			if err := enc.Submit(); err != nil {
				t.Fatal(err)
			}
			if ran != 0 || soon != 1 {
				t.Fatalf("after Submit: done ran %d times, Soon asked %d times; want 0 and 1", ran, soon)
			}
			for i := 1; i <= 10; i++ {
				d.Poll()
				want, wantSoon := 0, i+1
				if tt.doneAt != 0 && i >= tt.doneAt {
					want, wantSoon = 1, tt.doneAt
				}
				if ran != want || soon != wantSoon {
					t.Fatalf("after Poll %d: done ran %d times, Soon asked %d times; want %d and %d", i, ran, soon, want, wantSoon)
				}
			}
			if tt.doneAt != 0 && (g.liveCount("sync") != 0 || g.liveCount("buffer") != buffers) {
				t.Errorf("%d fences and %d buffers live after the read, want 0 and %d", g.liveCount("sync"), g.liveCount("buffer"), buffers)
			}
		})
	}
}

func TestReadsAreHandedOverInOrder(t *testing.T) {
	g := &fakeGL{keepData: true, signalAfter: 1}
	d := newTestGPUDevice(t, g)
	b := staging(t, d, filled(16))
	enc := mustBegin(t, d)
	var order []string
	enc.ReadBuffer(b, 0, 4, func([]byte, error) { order = append(order, "first") })
	enc.ReadBuffer(b, 4, 4, func([]byte, error) { order = append(order, "second") })
	enc.OnComplete(func() { order = append(order, "complete") })
	if err := enc.Submit(); err != nil {
		t.Fatal(err)
	}
	// Each fence is signaled at its second wait, and Poll asks the second only after the first is done.
	for i, want := range [][]string{nil, nil, {"first"}, {"first", "second"}, {"first", "second", "complete"}} {
		if i > 0 {
			d.Poll()
		}
		if !slices.Equal(order, want) {
			t.Fatalf("after %d Polls: %v, want %v", i, order, want)
		}
	}
}

// TestACopyIntoABufferIsWhatReadBufferReads is what viewport3d's pick does: the id under the pointer is
// copied into a buffer of copies, which is read.
func TestACopyIntoABufferIsWhatReadBufferReads(t *testing.T) {
	u32 := func(vs ...uint32) []byte { return uint32Bytes(vs) }
	// readPixels gives four channels; R32Uint keeps the first.
	g := &fakeGL{keepData: true, pixels: u32(7, 0, 0, 1, 9, 0, 0, 1, 11, 0, 0, 1, 13, 0, 0, 1)}
	d := newTestGPUDevice(t, g)
	ids := mustTexture(t, d, explicit.TextureDesc{Width: 8, Height: 8, Format: explicit.TextureFormatR32Uint, Usage: explicit.TextureRenderTarget})
	const size = 8 + 256 + 8
	dst := mustBuffer(t, d, size, explicit.BufferCopySource|explicit.BufferCopyDestination)
	enc := mustBegin(t, d)
	layout := explicit.BufferLayout{Offset: 8, BytesPerRow: 256, RowsPerImage: 2}
	enc.CopyTextureToBuffer(ids, explicit.TextureRegion{Origin: [3]int{3, 4, 0}, Size: [3]int{2, 2, 1}}, dst, layout)
	var got []byte
	enc.ReadBuffer(dst, 0, size, func(data []byte, err error) {
		if err != nil {
			t.Fatal(err)
		}
		got = data
	})
	if err := enc.Submit(); err != nil {
		t.Fatal(err)
	}
	d.Poll()
	want := make([]byte, size)
	copy(want[8:], u32(7, 9))
	copy(want[8+256:], u32(11, 13))
	if !bytes.Equal(got, want) {
		t.Errorf("ReadBuffer gave\n%v\nwant\n%v", got, want)
	}
	if !bytes.Equal(dst.shadow, want) {
		t.Errorf("the buffer keeps\n%v\nwant\n%v", dst.shadow, want)
	}
}

func TestALostDeviceMakesNoGLCall(t *testing.T) {
	g := &fakeGL{keepData: true, neverSignal: true}
	d := newTestGPUDevice(t, g)
	tex := mustTexture(t, d, rgbaTarget)
	buf := staging(t, d, filled(16))
	enc := mustBegin(t, d)
	var errs []error
	enc.ReadTextureBytes(tex, image.Rect(0, 0, 2, 2), func(_ []byte, _ int, err error) { errs = append(errs, err) })
	enc.ReadBuffer(buf, 0, 16, func(_ []byte, err error) { errs = append(errs, err) })
	if err := enc.Submit(); err != nil {
		t.Fatal(err)
	}
	d.Poll()
	n := len(g.log)
	d.Lose(errors.New(tagWebGLContextLost, "the context was lost"))
	d.Poll()
	if len(errs) != 2 {
		t.Fatalf("%d reads got their done, want 2", len(errs))
	}
	for _, err := range errs {
		appErr := routeOf(t, err, explicit.TagGPUDeviceLost)
		if !appErr.HasRoute("GPUDevice.Poll.GPUDeviceLost") {
			t.Errorf("unexpected failure path: %s", appErr.Route())
		}
		if appErr.Metadata["cause"] != tagWebGLContextLost {
			t.Errorf("metadata = %v, want the cause", appErr.Metadata)
		}
	}
	d.WriteBuffer(buf, 0, filled(4))
	tex.Destroy()
	buf.Destroy()
	if err := d.Close(); err != nil {
		t.Fatal(err)
	}
	if got := callsAfter(g, n); len(got) != 0 {
		t.Errorf("the lost device made GL calls: %v", got)
	}
}

func TestTheGPUDeviceCopyAndReadErrorRoutes(t *testing.T) {
	lostCause := func() error { return errors.New(tagWebGLContextLost, "the context was lost") }
	// readErr submits an encoder with a read of a buffer and returns the error that its done gets.
	readErr := func(t *testing.T, d *GPUDevice, b explicit.Buffer, after func()) error {
		enc := mustBegin(t, d)
		var got error
		ran := false
		enc.ReadBuffer(b, 0, 4, func(_ []byte, err error) { got, ran = err, true })
		if err := enc.Submit(); err != nil {
			t.Fatal(err)
		}
		after()
		if !ran {
			t.Fatal("done did not run")
		}
		return got
	}
	tests := []struct {
		name, tag, route string
		run              func(t *testing.T) error
	}{
		{"a copy into an index buffer from a buffer of the GPU", tagGPUFeatureUnavailable, "gpuEncoder.CopyBuffer.GPUFeatureUnavailable", func(t *testing.T) error {
			d := newTestGPUDevice(t, nil)
			enc := mustBegin(t, d)
			enc.CopyBuffer(mustBuffer(t, d, 16, explicit.BufferCopySource|explicit.BufferVertex), 0,
				mustBuffer(t, d, 16, explicit.BufferCopyDestination|explicit.BufferIndex), 0, 16)
			return enc.Submit()
		}},
		{"a copy into a BGRA texture from a buffer of the GPU", tagGPUFeatureUnavailable, "gpuEncoder.CopyBufferToTexture.GPUFeatureUnavailable", func(t *testing.T) error {
			d := newTestGPUDevice(t, nil)
			tex := mustTexture(t, d, explicit.TextureDesc{Width: 4, Height: 4, Format: explicit.TextureFormatBGRA8Unorm, Usage: explicit.TextureSampled})
			enc := mustBegin(t, d)
			enc.CopyBufferToTexture(mustBuffer(t, d, 1024, explicit.BufferCopySource|explicit.BufferVertex), explicit.BufferLayout{BytesPerRow: 256, RowsPerImage: 4},
				tex, explicit.TextureRegion{Size: [3]int{4, 4, 1}})
			return enc.Submit()
		}},
		{"a read whose fence fails", tagGLDeviceReadFailed, "GPUDevice.Poll.GLDeviceReadFailed", func(t *testing.T) error {
			d := newTestGPUDevice(t, &fakeGL{failWait: true})
			return readErr(t, d, staging(t, d, filled(16)), d.Poll)
		}},
		{"a read of a buffer destroyed before it was read", tagGLDeviceReadFailed, "GPUDevice.Poll->GPUDevice.collect.GLDeviceReadFailed", func(t *testing.T) error {
			d := newTestGPUDevice(t, nil)
			b := staging(t, d, filled(16))
			return readErr(t, d, b, func() { b.Destroy(); d.Poll() })
		}},
		{"a read of a texture whose framebuffer is not complete", tagGLDeviceFramebufferIncomplete,
			"gpuEncoder.ReadTextureBytes->gpuEncoder.readTexture->GPUDevice.framebuffer.GLDeviceFramebufferIncomplete", func(t *testing.T) error {
				d := newTestGPUDevice(t, &fakeGL{fbStatus: 0x8CD6})
				enc := mustBegin(t, d)
				var got error
				enc.ReadTextureBytes(mustTexture(t, d, rgbaTarget), image.Rect(0, 0, 2, 2), func(_ []byte, _ int, err error) { got = err })
				if err := enc.Submit(); err != nil {
					t.Fatal(err)
				}
				d.Poll()
				return got
			}},
		{"a read that waits when the device is closed", tagGLDeviceClosed, "GPUDevice.Close->GPUDevice.Poll.GLDeviceClosed", func(t *testing.T) error {
			d := newTestGPUDevice(t, &fakeGL{neverSignal: true})
			return readErr(t, d, staging(t, d, filled(16)), func() {
				if err := d.Close(); err != nil {
					t.Fatal(err)
				}
			})
		}},
		{"a read that waits when the context is lost", explicit.TagGPUDeviceLost, "GPUDevice.Poll.GPUDeviceLost", func(t *testing.T) error {
			d := newTestGPUDevice(t, &fakeGL{neverSignal: true})
			return readErr(t, d, staging(t, d, filled(16)), func() { d.Lose(lostCause()); d.Poll() })
		}},
		{"a buffer of a lost device", explicit.TagGPUDeviceLost, "GPUDevice.NewBuffer->GPUDevice.usable.GPUDeviceLost", func(t *testing.T) error {
			d := newTestGPUDevice(t, nil)
			d.Lose(lostCause())
			_, err := d.NewBuffer(16, explicit.BufferVertex)
			return err
		}},
		{"an encoder open when the context is lost", explicit.TagGPUDeviceLost, "gpuEncoder.Submit.GPUDeviceLost", func(t *testing.T) error {
			d := newTestGPUDevice(t, nil)
			enc := mustBegin(t, d)
			d.Lose(lostCause())
			return enc.Submit()
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			appErr := routeOf(t, tt.run(t), tt.tag)
			if !appErr.HasRoute(tt.route) {
				t.Errorf("unexpected failure path: %s", appErr.Route())
			}
		})
	}
}

func TestLeaksGPUDeviceReads(t *testing.T) {
	g := &fakeGL{quiet: true}
	d := newTestGPUDevice(t, g)
	tex := mustTexture(t, d, explicit.TextureDesc{Width: 8, Height: 8, Format: explicit.TextureFormatR32Uint, Usage: explicit.TextureRenderTarget})
	dst := mustBuffer(t, d, 512, explicit.BufferCopySource|explicit.BufferCopyDestination)
	buffers := g.liveCount("buffer")
	leaktest.Run(t, "gles/gpu device reads", func() func() {
		i := 0
		return func() {
			enc, err := d.Begin()
			if err != nil {
				t.Fatal(err)
			}
			enc.CopyTextureToBuffer(tex, explicit.TextureRegion{Origin: [3]int{i % 7, 0, 0}, Size: [3]int{1, 1, 1}}, dst, explicit.BufferLayout{BytesPerRow: 256, RowsPerImage: 1})
			enc.ReadBuffer(dst, 0, 4, func([]byte, error) {})
			enc.ReadTextureBytes(tex, image.Rect(0, 0, 2, 2), func([]byte, int, error) {})
			enc.OnComplete(func() {})
			if err := enc.Submit(); err != nil {
				t.Fatal(err)
			}
			d.Poll()
			i++
		}
	}, leaktest.Opts{N: 1250, Warmup: 20, Counters: map[string]func() int{
		"fences": func() int { return g.liveCount("sync") }, "buffers": func() int { return g.liveCount("buffer") - buffers },
	}})
	if g.liveCount("sync") != 0 || g.liveCount("buffer") != buffers || len(d.pending) != 0 {
		t.Errorf("%d fences, %d buffers and %d pending reads live", g.liveCount("sync"), g.liveCount("buffer")-buffers, len(d.pending))
	}
}
