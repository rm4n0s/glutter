package gles

import (
	"fmt"
	"image"
	"slices"
	"strings"
	"testing"

	"github.com/rm4n0s/glutter/internal/gpu"
	"github.com/rm4n0s/glutter/internal/gpu/explicit"
	"github.com/rm4n0s/glutter/internal/leaktest"
)

// newTestGPUDevice makes the GPU device over a fake GL that has the extensions it needs, with the 2D
// device beside it as the renderer has it.
func newTestGPUDevice(t testing.TB, g *fakeGL) *GPUDevice {
	t.Helper()
	if g == nil {
		g = &fakeGL{}
	}
	if g.versionString == "" {
		g.versionString = "OpenGL ES 3.0 fake"
	}
	if !slices.Contains(g.extensionList, extColorBufferFloat) {
		g.extensionList = append(g.extensionList, extColorBufferFloat)
	}
	dev, err := newDevice(g)
	if err != nil {
		t.Fatal(err)
	}
	d, err := NewGPUDevice(&Context{gl: g, dev: dev}, GPUDeviceOpts{})
	if err != nil {
		t.Fatal(err)
	}
	g.resetCalls()
	return d
}

// callsOf returns the log of the fake without the calls that only read (getError, getInteger).
func callsOf(g *fakeGL) []string {
	var out []string
	for _, c := range g.log {
		if !strings.HasPrefix(c, "getError") && !strings.HasPrefix(c, "getInteger") {
			out = append(out, c)
		}
	}
	return out
}

func TestTheGPUDeviceSaysWhatItHas(t *testing.T) {
	tests := []struct {
		name                       string
		extensions                 []string
		filterable, independentBld bool
	}{
		{"no optional extension", nil, false, false},
		{"float linear", []string{extTextureFloatLinear}, true, false},
		{"indexed draw buffers", []string{extDrawBuffersIndexed}, false, true},
		{"both", []string{extTextureFloatLinear, extDrawBuffersIndexed}, true, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d := newTestGPUDevice(t, &fakeGL{extensionList: tt.extensions})
			f := d.Features()
			want := explicit.Features{Float32Filterable: tt.filterable, IndependentBlend: tt.independentBld, Compatibility: true}
			if f != want {
				t.Errorf("Features() = %+v, want %+v", f, want)
			}
		})
	}
}

func TestTheGPUDeviceLimitsAreWhatTheContextSays(t *testing.T) {
	def := explicit.DefaultLimits()
	small := func(l explicit.Limits) explicit.Limits {
		l.MaxTextureSize, l.MaxTextureSize3D, l.MaxTextureArrayLayers = 2048, 256, 64
		l.MaxColorAttachments, l.MaxVertexAttributes, l.MaxUniformBindingSize = 2, 8, 16384
		l.MaxUniformBuffersPerStage, l.MaxSampledTexturesPerStage, l.MaxSamplersPerStage = 6, 8, 8
		l.UniformOffsetAlignment = 512
		return l
	}
	noStorage := func(l explicit.Limits) explicit.Limits {
		l.MaxStorageBuffersPerStage, l.MaxStorageTexturesPerStage, l.MaxStorageBindingSize = 0, 0, 0
		l.MaxComputeInvocationsPerWorkgroup, l.MaxComputeWorkgroupSize, l.MaxComputeWorkgroupsPerDimension = 0, [3]int{}, 0
		return l
	}
	tests := []struct {
		name string
		g    *fakeGL
		want explicit.Limits
	}{
		{"small answers lower the limits", &fakeGL{maxTexture: 2048, maxUnits: 8, ints: map[uint32]int32{
			glMax3DTextureSize: 256, glMaxArrayTextureLayers: 64, glMaxColorAttachments: 4, glMaxDrawBuffers: 2,
			glMaxVertexAttribs: 8, glMaxUniformBlockSize: 16384, glMaxUniformBufferBindings: 24,
			glMaxVertexUniformBlocks: 6, glMaxFragmentUniformBlocks: 12, glUniformBufferOffsetAlignment: 512,
		}}, noStorage(small(def))},
		{"huge answers keep the defaults", &fakeGL{maxTexture: 1 << 15, maxUnits: 64, ints: map[uint32]int32{
			glMax3DTextureSize: 1 << 14, glMaxArrayTextureLayers: 4096, glMaxColorAttachments: 16, glMaxDrawBuffers: 16,
			glMaxVertexAttribs: 32, glMaxUniformBlockSize: 1 << 20, glMaxUniformBufferBindings: 96,
			glMaxVertexUniformBlocks: 32, glMaxFragmentUniformBlocks: 32, glUniformBufferOffsetAlignment: 4,
		}}, noStorage(def)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := newTestGPUDevice(t, tt.g).Limits(); got != tt.want {
				t.Errorf("Limits() =\n%+v\nwant\n%+v", got, tt.want)
			}
		})
	}
}

func TestTheGPUDeviceMakesBuffers(t *testing.T) {
	const (
		arr  = glArrayBuffer
		elem = glElementArrayBuffer
		dyn  = glDynamicDraw
	)
	tests := []struct {
		name   string
		usage  explicit.BufferUsage
		want   []string
		shadow bool
	}{
		{"vertex", explicit.BufferVertex, []string{
			"genBuffer", fmt.Sprint("bindBuffer", arr, 1), fmt.Sprint("bufferData", arr, 64, 0, dyn), fmt.Sprint("bindBuffer", arr, 0),
		}, false},
		{"uniform", explicit.BufferUniform, []string{
			"genBuffer", fmt.Sprint("bindBuffer", arr, 1), fmt.Sprint("bufferData", arr, 64, 0, dyn), fmt.Sprint("bindBuffer", arr, 0),
		}, false},
		{"index", explicit.BufferIndex, []string{
			"genBuffer", fmt.Sprint("bindBuffer", elem, 1), fmt.Sprint("bufferData", elem, 64, 0, dyn), fmt.Sprint("bindBuffer", elem, 0),
		}, false},
		{"index and vertex: two buffers", explicit.BufferIndex | explicit.BufferVertex, []string{
			"genBuffer", fmt.Sprint("bindBuffer", elem, 1), fmt.Sprint("bufferData", elem, 64, 0, dyn), fmt.Sprint("bindBuffer", elem, 0),
			"genBuffer", fmt.Sprint("bindBuffer", arr, 2), fmt.Sprint("bufferData", arr, 64, 0, dyn), fmt.Sprint("bindBuffer", arr, 0),
		}, false},
		{"read-back: a copy in Go too", explicit.BufferCopySource | explicit.BufferCopyDestination, []string{
			"genBuffer", fmt.Sprint("bindBuffer", arr, 1), fmt.Sprint("bufferData", arr, 64, 0, dyn), fmt.Sprint("bindBuffer", arr, 0),
		}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			g := &fakeGL{}
			d := newTestGPUDevice(t, g)
			g.next = 0 // the names of this test start at 1
			b, err := d.NewBuffer(64, tt.usage)
			if err != nil {
				t.Fatal(err)
			}
			got := slices.DeleteFunc(callsOf(g), func(c string) bool { return strings.HasPrefix(c, "bindVertexArray") })
			if !slices.Equal(got, tt.want) {
				t.Errorf("calls =\n%q\nwant\n%q", got, tt.want)
			}
			if gb := b.(*gpuBuffer); (gb.shadow != nil) != tt.shadow {
				t.Errorf("a copy in Go: %v, want %v", gb.shadow != nil, tt.shadow)
			}
			if b.Size() != 64 || b.Usage() != tt.usage {
				t.Errorf("Size, Usage = %d, %v", b.Size(), b.Usage())
			}
		})
	}
}

func TestAWriteGoesIntoEveryBufferOfABuffer(t *testing.T) {
	g := &fakeGL{}
	d := newTestGPUDevice(t, g)
	b, err := d.NewBuffer(16, explicit.BufferIndex|explicit.BufferVertex|explicit.BufferUniform)
	if err != nil {
		t.Fatal(err)
	}
	gb := b.(*gpuBuffer)
	g.resetCalls()
	d.WriteBuffer(b, 4, []byte{1, 2, 3, 4})
	want := []string{
		fmt.Sprint("bindBuffer", glElementArrayBuffer, gb.index), fmt.Sprint("bufferSubData", glElementArrayBuffer, 4, 4), fmt.Sprint("bindBuffer", glElementArrayBuffer, 0),
		fmt.Sprint("bindBuffer", glArrayBuffer, gb.data), fmt.Sprint("bufferSubData", glArrayBuffer, 4, 4), fmt.Sprint("bindBuffer", glArrayBuffer, 0),
	}
	got := slices.DeleteFunc(callsOf(g), func(c string) bool { return strings.HasPrefix(c, "bindVertexArray") })
	if !slices.Equal(got, want) {
		t.Errorf("calls =\n%q\nwant\n%q", got, want)
	}

	rb, err := d.NewBuffer(8, explicit.BufferCopySource|explicit.BufferCopyDestination)
	if err != nil {
		t.Fatal(err)
	}
	d.WriteBuffer(rb, 2, []byte{7, 8})
	if s := rb.(*gpuBuffer).shadow; !slices.Equal(s, []byte{0, 0, 7, 8, 0, 0, 0, 0}) {
		t.Errorf("the copy in Go = %v", s)
	}
}

func TestAnIndexBufferDoesNotTouchTheVertexArrayOfThe2DRenderer(t *testing.T) {
	g := &fakeGL{}
	d := newTestGPUDevice(t, g)
	d.dev.BindVertexArray(9) // the 2D renderer's
	g.resetCalls()
	b, err := d.NewBuffer(16, explicit.BufferIndex)
	if err != nil {
		t.Fatal(err)
	}
	d.WriteBuffer(b, 0, []byte{1, 2})
	log := callsOf(g)
	first := slices.IndexFunc(log, func(c string) bool { return strings.HasPrefix(c, "bindBuffer") })
	if first < 0 || !slices.Contains(log[:first], fmt.Sprint("bindVertexArray", 0)) {
		t.Errorf("the element array was bound with the 2D renderer's vertex array: %q", log)
	}
	if d.dev.state.vao != 0 {
		t.Errorf("the 2D device thinks vertex array %d is bound", d.dev.state.vao)
	}
}

func TestTheGPUDeviceMakesTextures(t *testing.T) {
	tests := []struct {
		name string
		desc explicit.TextureDesc
		want []string
	}{
		{"RGBA8 2D with levels", explicit.TextureDesc{Width: 64, Height: 32, Format: explicit.TextureFormatRGBA8Unorm, MipLevels: 3, Usage: explicit.TextureSampled}, []string{
			"genTexture", fmt.Sprint("bindTexture", glTexture2D, 1), fmt.Sprint("texStorage2D", glTexture2D, 3, glRgba8, 64, 32), fmt.Sprint("bindTexture", glTexture2D, 0),
		}},
		{"BGRA8 is RGBA8", explicit.TextureDesc{Width: 8, Height: 8, Format: explicit.TextureFormatBGRA8Unorm, Usage: explicit.TextureRenderTarget}, []string{
			"genTexture", fmt.Sprint("bindTexture", glTexture2D, 1), fmt.Sprint("texStorage2D", glTexture2D, 1, glRgba8, 8, 8), fmt.Sprint("bindTexture", glTexture2D, 0),
		}},
		{"R8", explicit.TextureDesc{Width: 8, Height: 8, Format: explicit.TextureFormatR8Unorm, Usage: explicit.TextureSampled}, []string{
			"genTexture", fmt.Sprint("bindTexture", glTexture2D, 1), fmt.Sprint("texStorage2D", glTexture2D, 1, glR8, 8, 8), fmt.Sprint("bindTexture", glTexture2D, 0),
		}},
		{"RGBA16F cube", explicit.TextureDesc{Width: 16, Height: 16, Kind: explicit.TextureKindCube, Format: explicit.TextureFormatRGBA16Float, MipLevels: 5, Usage: explicit.TextureSampled}, []string{
			"genTexture", fmt.Sprint("bindTexture", glTextureCubeMap, 1), fmt.Sprint("texStorage2D", glTextureCubeMap, 5, glRgba16f, 16, 16), fmt.Sprint("bindTexture", glTextureCubeMap, 0),
		}},
		{"RGBA32F array", explicit.TextureDesc{Width: 4, Height: 4, Kind: explicit.TextureKind2DArray, DepthOrLayers: 3, Format: explicit.TextureFormatRGBA32Float, Usage: explicit.TextureSampled}, []string{
			"genTexture", fmt.Sprint("bindTexture", glTexture2DArray, 1), fmt.Sprint("texStorage3D", glTexture2DArray, 1, glRgba32f, 4, 4, 3), fmt.Sprint("bindTexture", glTexture2DArray, 0),
		}},
		{"R32F 3D", explicit.TextureDesc{Width: 4, Height: 4, Kind: explicit.TextureKind3D, DepthOrLayers: 4, Format: explicit.TextureFormatR32Float, Usage: explicit.TextureSampled}, []string{
			"genTexture", fmt.Sprint("bindTexture", glTexture3D, 1), fmt.Sprint("texStorage3D", glTexture3D, 1, glR32f, 4, 4, 4), fmt.Sprint("bindTexture", glTexture3D, 0),
		}},
		{"R32Uint", explicit.TextureDesc{Width: 8, Height: 8, Format: explicit.TextureFormatR32Uint, Usage: explicit.TextureRenderTarget | explicit.TextureCopySource}, []string{
			"genTexture", fmt.Sprint("bindTexture", glTexture2D, 1), fmt.Sprint("texStorage2D", glTexture2D, 1, glR32ui, 8, 8), fmt.Sprint("bindTexture", glTexture2D, 0),
		}},
		{"RG32Uint", explicit.TextureDesc{Width: 8, Height: 8, Format: explicit.TextureFormatRG32Uint, Usage: explicit.TextureSampled}, []string{
			"genTexture", fmt.Sprint("bindTexture", glTexture2D, 1), fmt.Sprint("texStorage2D", glTexture2D, 1, glRg32ui, 8, 8), fmt.Sprint("bindTexture", glTexture2D, 0),
		}},
		{"Depth32F", explicit.TextureDesc{Width: 8, Height: 8, Format: explicit.TextureFormatDepth32Float, Usage: explicit.TextureRenderTarget}, []string{
			"genTexture", fmt.Sprint("bindTexture", glTexture2D, 1), fmt.Sprint("texStorage2D", glTexture2D, 1, glDepthComponent32f, 8, 8), fmt.Sprint("bindTexture", glTexture2D, 0),
		}},
		{"Depth24Stencil8", explicit.TextureDesc{Width: 8, Height: 8, Format: explicit.TextureFormatDepth24PlusStencil8, Usage: explicit.TextureRenderTarget}, []string{
			"genTexture", fmt.Sprint("bindTexture", glTexture2D, 1), fmt.Sprint("texStorage2D", glTexture2D, 1, glDepth24Stencil8, 8, 8), fmt.Sprint("bindTexture", glTexture2D, 0),
		}},
		{"4 samples: a renderbuffer", explicit.TextureDesc{Width: 8, Height: 8, Format: explicit.TextureFormatRGBA16Float, SampleCount: 4, Usage: explicit.TextureRenderTarget}, []string{
			fmt.Sprint("getInternalformatSamples", glRenderbuffer, glRgba16f), "genRenderbuffer", fmt.Sprint("bindRenderbuffer", glRenderbuffer, 1),
			fmt.Sprint("renderbufferStorageMultisample", glRenderbuffer, 4, glRgba16f, 8, 8), fmt.Sprint("bindRenderbuffer", glRenderbuffer, 0),
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			g := &fakeGL{}
			d := newTestGPUDevice(t, g)
			g.next = 0
			tex, err := d.NewTexture(tt.desc)
			if err != nil {
				t.Fatal(err)
			}
			if got := callsOf(g); !slices.Equal(got, tt.want) {
				t.Errorf("calls =\n%q\nwant\n%q", got, tt.want)
			}
			if tex.Desc() != tt.desc.Normalized() {
				t.Errorf("Desc() = %+v", tex.Desc())
			}
		})
	}
}

func TestTheGPUDeviceUploadsTextures(t *testing.T) {
	const ub, rgba = glUnsignedByte, glRgba
	tests := []struct {
		name  string
		desc  explicit.TextureDesc
		view  func(explicit.Texture) explicit.Texture
		write func(d *GPUDevice, t explicit.Texture)
		want  []string
		data  []byte // what the fake got, when it is checked
	}{
		{"a rectangle of a 2D texture, with a stride", explicit.TextureDesc{Width: 16, Height: 16, Format: explicit.TextureFormatRGBA8Unorm, Usage: explicit.TextureSampled}, nil,
			func(d *GPUDevice, t explicit.Texture) {
				d.WriteTexture(t, 0, image.Rect(2, 3, 6, 5), make([]byte, 40*2), 40)
			}, []string{
				fmt.Sprint("pixelStorei", glUnpackAlignment, 1), fmt.Sprint("pixelStorei", glUnpackRowLength, 10),
				fmt.Sprint("bindTexture", glTexture2D, 1), fmt.Sprint("texSubImage2D", glTexture2D, 0, 2, 3, 4, 2, rgba, ub, 80),
				fmt.Sprint("bindTexture", glTexture2D, 0), fmt.Sprint("pixelStorei", glUnpackRowLength, 0),
			}, nil},
		{"a level view writes its level", explicit.TextureDesc{Width: 16, Height: 16, Format: explicit.TextureFormatR8Unorm, MipLevels: 3, Usage: explicit.TextureSampled},
			func(t explicit.Texture) explicit.Texture { return t.Level(2) },
			func(d *GPUDevice, t explicit.Texture) {
				d.WriteTexture(t, 0, image.Rect(0, 0, 4, 4), make([]byte, 16), 4)
			},
			[]string{
				fmt.Sprint("pixelStorei", glUnpackAlignment, 1), fmt.Sprint("pixelStorei", glUnpackRowLength, 4),
				fmt.Sprint("bindTexture", glTexture2D, 1), fmt.Sprint("texSubImage2D", glTexture2D, 2, 0, 0, 4, 4, glRed, ub, 16),
				fmt.Sprint("bindTexture", glTexture2D, 0), fmt.Sprint("pixelStorei", glUnpackRowLength, 0),
			}, nil},
		{"two faces of a cube", explicit.TextureDesc{Width: 2, Height: 2, Kind: explicit.TextureKindCube, Format: explicit.TextureFormatRGBA8Unorm, Usage: explicit.TextureSampled}, nil,
			func(d *GPUDevice, t explicit.Texture) {
				d.WriteTextureRegion(t, explicit.TextureRegion{Origin: [3]int{0, 0, 3}, Size: [3]int{2, 2, 2}}, make([]byte, 32), 8, 2)
			}, []string{
				fmt.Sprint("pixelStorei", glUnpackAlignment, 1), fmt.Sprint("pixelStorei", glUnpackRowLength, 2),
				fmt.Sprint("bindTexture", glTextureCubeMap, 1),
				fmt.Sprint("texSubImage2D", glTextureCubeMapPositiveX+3, 0, 0, 0, 2, 2, rgba, ub, 32),
				fmt.Sprint("texSubImage2D", glTextureCubeMapPositiveX+4, 0, 0, 0, 2, 2, rgba, ub, 16),
				fmt.Sprint("bindTexture", glTextureCubeMap, 0), fmt.Sprint("pixelStorei", glUnpackRowLength, 0),
			}, nil},
		{"a layer view of an array, with rows between the layers", explicit.TextureDesc{Width: 4, Height: 4, Kind: explicit.TextureKind2DArray, DepthOrLayers: 4, Format: explicit.TextureFormatRGBA16Float, Usage: explicit.TextureSampled},
			func(t explicit.Texture) explicit.Texture { return t.Layer(0, 2) },
			func(d *GPUDevice, t explicit.Texture) {
				d.WriteTextureRegion(t, explicit.TextureRegion{Size: [3]int{4, 4, 1}}, make([]byte, 32*5), 32, 5)
			}, []string{
				fmt.Sprint("pixelStorei", glUnpackAlignment, 1), fmt.Sprint("pixelStorei", glUnpackRowLength, 4),
				fmt.Sprint("bindTexture", glTexture2DArray, 1), fmt.Sprint("pixelStorei", glUnpackImageHeight, 5),
				fmt.Sprint("texSubImage3D", glTexture2DArray, 0, 0, 0, 2, 4, 4, 1, rgba, glHalfFloat, 160),
				fmt.Sprint("pixelStorei", glUnpackImageHeight, 0),
				fmt.Sprint("bindTexture", glTexture2DArray, 0), fmt.Sprint("pixelStorei", glUnpackRowLength, 0),
			}, nil},
		{"slices of a 3D texture", explicit.TextureDesc{Width: 2, Height: 2, Kind: explicit.TextureKind3D, DepthOrLayers: 2, Format: explicit.TextureFormatR32Uint, Usage: explicit.TextureSampled}, nil,
			func(d *GPUDevice, t explicit.Texture) {
				d.WriteTextureRegion(t, explicit.TextureRegion{Size: [3]int{2, 2, 2}}, make([]byte, 32), 8, 2)
			}, []string{
				fmt.Sprint("pixelStorei", glUnpackAlignment, 1), fmt.Sprint("pixelStorei", glUnpackRowLength, 2),
				fmt.Sprint("bindTexture", glTexture3D, 1),
				fmt.Sprint("texSubImage3D", glTexture3D, 0, 0, 0, 0, 2, 2, 2, glRedInteger, glUnsignedInt, 32),
				fmt.Sprint("bindTexture", glTexture3D, 0), fmt.Sprint("pixelStorei", glUnpackRowLength, 0),
			}, nil},
		{"a depth texture is not written", explicit.TextureDesc{Width: 4, Height: 4, Format: explicit.TextureFormatDepth32Float, Usage: explicit.TextureRenderTarget}, nil,
			func(d *GPUDevice, t explicit.Texture) {
				d.WriteTexture(t, 0, image.Rect(0, 0, 4, 4), make([]byte, 64), 16)
			},
			nil, nil},
		{"a multisampled texture is not written", explicit.TextureDesc{Width: 4, Height: 4, Format: explicit.TextureFormatRGBA8Unorm, SampleCount: 4, Usage: explicit.TextureRenderTarget}, nil,
			func(d *GPUDevice, t explicit.Texture) {
				d.WriteTexture(t, 0, image.Rect(0, 0, 4, 4), make([]byte, 64), 16)
			},
			nil, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			g := &fakeGL{}
			d := newTestGPUDevice(t, g)
			g.next = 0
			tex, err := d.NewTexture(tt.desc)
			if err != nil {
				t.Fatal(err)
			}
			if tt.view != nil {
				tex = tt.view(tex)
			}
			g.resetCalls()
			tt.write(d, tex)
			if got := callsOf(g); !slices.Equal(got, tt.want) {
				t.Errorf("calls =\n%q\nwant\n%q", got, tt.want)
			}
		})
	}
}

// swapGL is a fake GL that keeps the bytes of the last texSubImage2D.
type swapGL struct {
	fakeGL
	got []byte
}

func (g *swapGL) texSubImage2D(t uint32, level, x, y, w, h int32, format, kind uint32, data []byte) {
	g.got = append([]byte(nil), data...)
}

func TestBGRAIsUploadedWithRedAndBlueSwapped(t *testing.T) {
	g := &swapGL{}
	g.versionString, g.extensionList = "OpenGL ES 3.0 fake", []string{extColorBufferFloat}
	dev, err := newDevice(g)
	if err != nil {
		t.Fatal(err)
	}
	d, err := NewGPUDevice(&Context{gl: g, dev: dev}, GPUDeviceOpts{})
	if err != nil {
		t.Fatal(err)
	}
	tex, err := d.NewTexture(explicit.TextureDesc{Width: 2, Height: 1, Format: explicit.TextureFormatBGRA8Unorm, Usage: explicit.TextureSampled})
	if err != nil {
		t.Fatal(err)
	}
	src := []byte{1, 2, 3, 4, 5, 6, 7, 8}
	d.WriteTexture(tex, 0, image.Rect(0, 0, 2, 1), src, 8)
	if want := []byte{3, 2, 1, 4, 7, 6, 5, 8}; !slices.Equal(g.got, want) {
		t.Errorf("uploaded %v, want %v", g.got, want)
	}
	if !slices.Equal(src, []byte{1, 2, 3, 4, 5, 6, 7, 8}) {
		t.Errorf("the caller's bytes were changed: %v", src)
	}
}

func TestATextureUploadLeavesTheCacheOfThe2DRendererRight(t *testing.T) {
	g := &fakeGL{}
	d := newTestGPUDevice(t, g)
	d.dev.bindTextureID(3, 42) // the 2D renderer's texture on its active unit
	tex, err := d.NewTexture(explicit.TextureDesc{Width: 4, Height: 4, Format: explicit.TextureFormatRGBA8Unorm, Usage: explicit.TextureSampled})
	if err != nil {
		t.Fatal(err)
	}
	d.WriteTexture(tex, 0, image.Rect(0, 0, 4, 4), make([]byte, 64), 16)
	if d.dev.state.activeUnit != 3 || d.dev.state.texture[3] != 0 {
		t.Errorf("the 2D device thinks unit %d is active with texture %d; want unit 3 with none", d.dev.state.activeUnit, d.dev.state.texture[3])
	}
	if slices.ContainsFunc(g.log, func(c string) bool {
		return strings.HasPrefix(c, "activeTexture") && c != fmt.Sprint("activeTexture", glTexture0+3)
	}) {
		t.Errorf("the GPU device changed the active unit: %q", g.log)
	}
}

func TestTheGPUDeviceMakesSamplers(t *testing.T) {
	const minF, magF, ws, wt, wr = glTextureMinFilter, glTextureMagFilter, glTextureWrapS, glTextureWrapT, glTextureWrapR
	tests := []struct {
		name string
		desc explicit.SamplerDesc
		want []string
	}{
		{"the zero value: nearest, clamped, level 0 only", explicit.SamplerDesc{}, []string{
			"genSampler", fmt.Sprint("samplerParameteri", 1, minF, glNearest), fmt.Sprint("samplerParameteri", 1, magF, glNearest),
			fmt.Sprint("samplerParameteri", 1, ws, glClampToEdge), fmt.Sprint("samplerParameteri", 1, wt, glClampToEdge),
			fmt.Sprint("samplerParameteri", 1, wr, glClampToEdge), fmt.Sprint("samplerParameterf", 1, glTextureMaxLod, 0),
		}},
		{"trilinear, repeated and mirrored", explicit.SamplerDesc{
			MinFilter: explicit.FilterLinear, MagFilter: explicit.FilterLinear, MipmapFilter: explicit.FilterLinear,
			AddressU: explicit.AddressRepeat, AddressV: explicit.AddressMirror, AddressW: explicit.AddressClamp,
		}, []string{
			"genSampler", fmt.Sprint("samplerParameteri", 1, minF, glLinearMipmapLinear), fmt.Sprint("samplerParameteri", 1, magF, glLinear),
			fmt.Sprint("samplerParameteri", 1, ws, glRepeat), fmt.Sprint("samplerParameteri", 1, wt, glMirroredRepeat),
			fmt.Sprint("samplerParameteri", 1, wr, glClampToEdge),
		}},
		{"nearest levels, linear texels", explicit.SamplerDesc{MinFilter: explicit.FilterLinear, MipmapFilter: explicit.FilterNearest}, []string{
			"genSampler", fmt.Sprint("samplerParameteri", 1, minF, glLinearMipmapNearest), fmt.Sprint("samplerParameteri", 1, magF, glNearest),
			fmt.Sprint("samplerParameteri", 1, ws, glClampToEdge), fmt.Sprint("samplerParameteri", 1, wt, glClampToEdge),
			fmt.Sprint("samplerParameteri", 1, wr, glClampToEdge),
		}},
		{"linear levels, nearest texels", explicit.SamplerDesc{MipmapFilter: explicit.FilterLinear}, []string{
			"genSampler", fmt.Sprint("samplerParameteri", 1, minF, glNearestMipmapLinear), fmt.Sprint("samplerParameteri", 1, magF, glNearest),
			fmt.Sprint("samplerParameteri", 1, ws, glClampToEdge), fmt.Sprint("samplerParameteri", 1, wt, glClampToEdge),
			fmt.Sprint("samplerParameteri", 1, wr, glClampToEdge),
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			g := &fakeGL{}
			d := newTestGPUDevice(t, g)
			g.next = 0
			if _, err := d.NewSampler(tt.desc); err != nil {
				t.Fatal(err)
			}
			if got := callsOf(g); !slices.Equal(got, tt.want) {
				t.Errorf("calls =\n%q\nwant\n%q", got, tt.want)
			}
		})
	}
}

func TestTheGPUDeviceErrorRoutes(t *testing.T) {
	tests := []struct {
		name, tag, route string
		run              func(t *testing.T) error
	}{
		{"no float color targets", tagGLDeviceExtensionMissing, "NewGPUDevice.GLDeviceExtensionMissing", func(t *testing.T) error {
			g := &fakeGL{versionString: "OpenGL ES 3.0 fake"}
			dev, err := newDevice(g)
			if err != nil {
				t.Fatal(err)
			}
			_, err = NewGPUDevice(&Context{gl: g, dev: dev}, GPUDeviceOpts{})
			return err
		}},
		{"a closed context", tagGLDeviceClosed, "NewGPUDevice.GLDeviceClosed", func(*testing.T) error {
			_, err := NewGPUDevice(&Context{closed: true}, GPUDeviceOpts{})
			return err
		}},
		{"no swapchain", tagGLDeviceNoSwapchain, "GPUDevice.NewSwapchain.GLDeviceNoSwapchain", func(t *testing.T) error {
			_, err := newTestGPUDevice(t, nil).NewSwapchain(gpu.SurfaceHandle{})
			return err
		}},
		{"4 samples of a format without them", tagGPUInvalidDescriptor, "GPUDevice.NewTexture.GPUInvalidDescriptor", func(t *testing.T) error {
			d := newTestGPUDevice(t, &fakeGL{formatSamples: map[uint32][]int32{glRgba32f: {}}})
			_, err := d.NewTexture(explicit.TextureDesc{Width: 4, Height: 4, Format: explicit.TextureFormatRGBA32Float, SampleCount: 4, Usage: explicit.TextureRenderTarget})
			return err
		}},
		{"4 samples of an integer format, whatever the query says", tagGPUInvalidDescriptor, "GPUDevice.NewTexture.GPUInvalidDescriptor", func(t *testing.T) error {
			d := newTestGPUDevice(t, &fakeGL{formatSamples: map[uint32][]int32{glR32ui: {4}}})
			_, err := d.NewTexture(explicit.TextureDesc{Width: 4, Height: 4, Format: explicit.TextureFormatR32Uint, SampleCount: 4, Usage: explicit.TextureRenderTarget})
			return err
		}},
		{"a texture without a format", tagGPUInvalidDescriptor, "GPUDevice.NewTexture.GPUInvalidDescriptor", func(t *testing.T) error {
			_, err := newTestGPUDevice(t, nil).NewTexture(explicit.TextureDesc{Width: 4, Height: 4})
			return err
		}},
		{"a storage texture", tagGPUFeatureUnavailable, "GPUDevice.NewTexture.GPUFeatureUnavailable", func(t *testing.T) error {
			d := newTestGPUDevice(t, nil)
			_, err := d.NewTexture(explicit.TextureDesc{Width: 4, Height: 4, Format: explicit.TextureFormatRGBA8Unorm, Usage: explicit.TextureStorage})
			return err
		}},
		{"a storage buffer", tagGPUFeatureUnavailable, "GPUDevice.NewBuffer.GPUFeatureUnavailable", func(t *testing.T) error {
			_, err := newTestGPUDevice(t, nil).NewBuffer(16, explicit.BufferStorage)
			return err
		}},
		{"a compute pipeline", tagGPUFeatureUnavailable, "GPUDevice.NewComputePipeline.GPUFeatureUnavailable", func(t *testing.T) error {
			_, err := newTestGPUDevice(t, nil).NewComputePipeline(explicit.ComputePipelineDesc{})
			return err
		}},
		{"a compute bind group", tagGPUFeatureUnavailable, "GPUDevice.NewComputeBindGroup.GPUFeatureUnavailable", func(t *testing.T) error {
			_, err := newTestGPUDevice(t, nil).NewComputeBindGroup(nil, 0, nil)
			return err
		}},
		{"a query set", explicit.TagGPUQueryUnsupported, "GPUDevice.NewQuerySet.GPUQueryUnsupported", func(t *testing.T) error {
			_, err := newTestGPUDevice(t, nil).NewQuerySet(2)
			return err
		}},
		{"a pipeline before step 67.4", tagGLDeviceNotImplemented, "GPUDevice.NewPipeline.GLDeviceNotImplemented", func(t *testing.T) error {
			_, err := newTestGPUDevice(t, nil).NewPipeline(explicit.PipelineDesc{})
			return err
		}},
		{"a bind group before step 67.4", tagGLDeviceNotImplemented, "GPUDevice.NewBindGroup.GLDeviceNotImplemented", func(t *testing.T) error {
			_, err := newTestGPUDevice(t, nil).NewBindGroup(nil, 0, nil)
			return err
		}},
		{"an encoder before step 67.4", tagGLDeviceNotImplemented, "GPUDevice.Begin.GLDeviceNotImplemented", func(t *testing.T) error {
			_, err := newTestGPUDevice(t, nil).Begin()
			return err
		}},
		{"a buffer of a closed device", tagGLDeviceClosed, "GPUDevice.NewBuffer->GPUDevice.usable.GLDeviceClosed", func(t *testing.T) error {
			d := newTestGPUDevice(t, nil)
			if err := d.Close(); err != nil {
				t.Fatal(err)
			}
			_, err := d.NewBuffer(4, explicit.BufferVertex)
			return err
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

func TestTheGPUDevicePanicsOnMisuse(t *testing.T) {
	other := newTestGPUDevice(t, nil)
	foreignBuf, err := other.NewBuffer(4, explicit.BufferVertex)
	if err != nil {
		t.Fatal(err)
	}
	foreignTex, err := other.NewTexture(explicit.TextureDesc{Width: 4, Height: 4, Format: explicit.TextureFormatRGBA8Unorm, Usage: explicit.TextureSampled})
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name, tag, route string
		run              func(d *GPUDevice)
	}{
		{"a buffer of another device", tagGLDeviceForeignResource, "GPUDevice.WriteBuffer.GLDeviceForeignResource", func(d *GPUDevice) {
			d.WriteBuffer(foreignBuf, 0, []byte{1})
		}},
		{"a write past the end", tagGLDeviceWriteOutOfRange, "GPUDevice.WriteBuffer.GLDeviceWriteOutOfRange", func(d *GPUDevice) {
			b, err := d.NewBuffer(4, explicit.BufferVertex)
			if err != nil {
				t.Fatal(err)
			}
			d.WriteBuffer(b, 2, []byte{1, 2, 3})
		}},
		{"a texture of another device", tagGLDeviceForeignResource, "GPUDevice.WriteTexture->GPUDevice.texture.GLDeviceForeignResource", func(d *GPUDevice) {
			d.WriteTexture(foreignTex, 0, image.Rect(0, 0, 1, 1), make([]byte, 4), 4)
		}},
		{"a level the texture has not", tagGLDeviceLevelInvalid, "gpuTexture.Level.GLDeviceLevelInvalid", func(d *GPUDevice) {
			tex, err := d.NewTexture(explicit.TextureDesc{Width: 4, Height: 4, Format: explicit.TextureFormatRGBA8Unorm, Usage: explicit.TextureSampled})
			if err != nil {
				t.Fatal(err)
			}
			tex.Level(1)
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d := newTestGPUDevice(t, nil)
			defer func() {
				err, _ := recover().(error)
				appErr := routeOf(t, err, tt.tag)
				if !appErr.HasRoute(tt.route) {
					t.Errorf("unexpected failure path: %s", appErr.Route())
				}
			}()
			tt.run(d)
		})
	}
}

func TestCloseDeletesWhatTheGPUDeviceMade(t *testing.T) {
	g := &fakeGL{}
	d := newTestGPUDevice(t, g)
	if _, err := d.NewBuffer(16, explicit.BufferIndex|explicit.BufferVertex); err != nil {
		t.Fatal(err)
	}
	if _, err := d.NewTexture(explicit.TextureDesc{Width: 4, Height: 4, Format: explicit.TextureFormatRGBA8Unorm, Usage: explicit.TextureSampled}); err != nil {
		t.Fatal(err)
	}
	if _, err := d.NewTexture(explicit.TextureDesc{Width: 4, Height: 4, Format: explicit.TextureFormatRGBA8Unorm, SampleCount: 4, Usage: explicit.TextureRenderTarget}); err != nil {
		t.Fatal(err)
	}
	if _, err := d.NewSampler(explicit.SamplerDesc{}); err != nil {
		t.Fatal(err)
	}
	for kind, want := range map[string]int{"buffer": 2, "texture": 1, "renderbuffer": 1, "sampler": 2} {
		if n := g.liveCount(kind); n != want {
			t.Errorf("%d live %s objects before Close, want %d", n, kind, want)
		}
	}
	for range 2 {
		if err := d.Close(); err != nil {
			t.Fatal(err)
		}
	}
	for _, kind := range []string{"buffer", "texture", "renderbuffer", "sampler"} {
		if n := g.liveCount(kind); n != 0 {
			t.Errorf("%d live %s objects after Close", n, kind)
		}
	}
}

func TestSwapRedBlue(t *testing.T) {
	tests := []struct {
		name     string
		src, out []byte
	}{
		{"empty", nil, []byte{}},
		{"two pixels", []byte{1, 2, 3, 4, 5, 6, 7, 8}, []byte{3, 2, 1, 4, 7, 6, 5, 8}},
		{"a partial pixel stays", []byte{1, 2, 3, 4, 9, 9}, []byte{3, 2, 1, 4, 9, 9}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := swapRedBlue(nil, tt.src); !slices.Equal(got, tt.out) {
				t.Errorf("swapRedBlue = %v, want %v", got, tt.out)
			}
		})
	}
}

func TestEveryTextureFormatHasAGLFormat(t *testing.T) {
	for f := explicit.TextureFormatRGBA8Unorm; f <= explicit.TextureFormatDepth24PlusStencil8; f++ {
		if _, ok := glFormatOf(f); !ok {
			t.Errorf("format %d has no GL format", f)
		}
	}
	if _, ok := glFormatOf(explicit.TextureFormatUnspecified); ok {
		t.Error("the unspecified format has a GL format")
	}
}

// TestLeaksGPUDeviceResources makes and destroys textures of every kind, buffers and samplers 1,000
// times over the fake GL (SPEC §15 "Memory over time"): no GL object stays and the heap is flat.
func TestLeaksGPUDeviceResources(t *testing.T) {
	g := &fakeGL{quiet: true}
	d := newTestGPUDevice(t, g)
	descs := []explicit.TextureDesc{
		{Width: 32, Height: 32, Format: explicit.TextureFormatRGBA8Unorm, MipLevels: 3, Usage: explicit.TextureSampled},
		{Width: 16, Height: 16, Kind: explicit.TextureKindCube, Format: explicit.TextureFormatRGBA16Float, Usage: explicit.TextureSampled},
		{Width: 8, Height: 8, Kind: explicit.TextureKind2DArray, DepthOrLayers: 2, Format: explicit.TextureFormatBGRA8Unorm, Usage: explicit.TextureSampled},
		{Width: 32, Height: 32, Format: explicit.TextureFormatRGBA8Unorm, SampleCount: 4, Usage: explicit.TextureRenderTarget},
	}
	pix := make([]byte, 32*32*8)
	count := func(kind string) func() int { return func() int { return g.liveCount(kind) } }
	leaktest.Run(t, "gles/gpu device resources", func() func() {
		i := 0
		return func() {
			desc := descs[i%len(descs)]
			tex, err := d.NewTexture(desc)
			if err != nil {
				t.Fatal(err)
			}
			tex.Level(0)
			if desc.Kind == explicit.TextureKindCube || desc.Kind == explicit.TextureKind2DArray {
				tex.Layer(0, 1)
			}
			d.WriteTexture(tex, 0, image.Rect(0, 0, 8, 8), pix, 8*desc.Format.BytesPerPixel())
			b, err := d.NewBuffer(256, explicit.BufferIndex|explicit.BufferVertex)
			if err != nil {
				t.Fatal(err)
			}
			d.WriteBuffer(b, 0, pix[:256])
			rb, err := d.NewBuffer(256, explicit.BufferCopySource|explicit.BufferCopyDestination)
			if err != nil {
				t.Fatal(err)
			}
			s, err := d.NewSampler(explicit.SamplerDesc{MinFilter: explicit.FilterLinear})
			if err != nil {
				t.Fatal(err)
			}
			tex.Destroy()
			b.Destroy()
			rb.Destroy()
			s.Destroy()
			i++
		}
	}, leaktest.Opts{N: 1000, Warmup: 20, Counters: map[string]func() int{
		"textures": count("texture"), "renderbuffers": count("renderbuffer"), "buffers": count("buffer"),
		"samplers": func() int { return g.liveCount("sampler") - 1 }, // the device's default sampler stays
	}})
}
