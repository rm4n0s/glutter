package viewport3d

import (
	"bytes"
	"encoding/binary"
	"math"
	"testing"

	"github.com/rm4n0s/glutter/foundation"
	"github.com/rm4n0s/glutter/gluttertest"
	"github.com/rm4n0s/glutter/gpu"
	"github.com/rm4n0s/glutter/vecmath"
	"github.com/rm4n0s/glutter/widgets"
)

// TestTheTexelOfAnIndex checks where texelRows puts the element i of an array: the texel (i mod 1024, i / 1024) that
// skin_texture.wgsl.inc's skin_texel reads.
func TestTheTexelOfAnIndex(t *testing.T) {
	tests := []struct{ i, x, y int }{{0, 0, 0}, {1023, 1023, 0}, {1024, 0, 1}, {4095, 1023, 3}}
	for _, tt := range tests {
		src := make([]float32, 4*(tt.i+1))
		src[4*tt.i] = 7
		var scratch []byte
		b := texelRows(&scratch, src, skinRows(tt.i+1))
		off := (tt.y*skinTexWidth + tt.x) * 16
		if got := math.Float32frombits(binary.LittleEndian.Uint32(b[off:])); got != 7 {
			t.Errorf("element %d: the texel (%d, %d) holds %v, want 7", tt.i, tt.x, tt.y, got)
		}
		if want := (tt.i/skinTexWidth + 1) * skinTexRow; len(b) != want {
			t.Errorf("element %d: %d bytes, want %d (whole rows)", tt.i, len(b), want)
		}
	}
}

// skinFrame draws one frame of the two-bone chain of TestJointMatricesOfATwoBoneChain, as a bar with a PBR material, with its
// skins in storage buffers or (textures) in textures, and returns the renderer after it.
func skinFrame(t *testing.T, textures bool) *Renderer {
	t.Helper()
	ts := gluttertest.New(t, gluttertest.Opts{GPU: true})
	var d MeshData
	for i := 0; i < 5; i++ {
		x := float32(i) * 0.5
		w1 := min(max(x-0.5, 0), 1)
		d.Positions = append(d.Positions, x, 0, 0, x, 0.2, 0, x, 0, 0.2)
		for k := 0; k < 3; k++ {
			d.Joints = append(d.Joints, 0, 1, 0, 0)
			d.Weights = append(d.Weights, 1-w1, w1, 0, 0)
		}
	}
	for i := 0; i < 4; i++ {
		a := uint16(3 * i)
		d.Indices16 = append(d.Indices16, a, a+3, a+1, a+1, a+3, a+4, a, a+2, a+3)
	}
	mesh, err := NewMesh(d)
	if err != nil {
		t.Fatal(err)
	}
	skin := NewSkin([]vecmath.Mat4{vecmath.Mat4Identity(), vecmath.NewMat4Translation(vecmath.Vec3{X: -1})})
	root := vecmath.NewMat4Translation(vecmath.Vec3{Y: 2})
	skin.SetJoints([]vecmath.Mat4{root, root.Mul(vecmath.NewMat4Translation(vecmath.Vec3{X: 1})).Mul(vecmath.NewMat4RotationZ(math.Pi / 2))})
	bar := NewItem(mesh, NewPBRMaterial())
	bar.SetSkin(skin)
	scene := NewScene()
	scene.Add(bar)
	r := NewRenderer(scene, NewCamera())
	r.forceSkinTextures = textures
	view := gpu.NewView(r.Draw, gpu.ViewOpts{DepthFormat: gpu.TextureFormatDepth32Float, OnInit: r.Init, OnDispose: r.Dispose})
	ts.PumpWidget(widgets.NewCenter(widgets.NewSizedBox(view, widgets.SizedBoxOpts{Width: foundation.Some(64.0), Height: foundation.Some(64.0)})))
	ts.Pump(16e6)
	return r
}

// TestTheJointTextureHoldsTheBytesOfTheJointBuffer checks that the joint texture of a device without storage buffers is written
// with the bytes that the joint buffer gets for the same skin, padded with zeros to a whole row, and that each weight of a morph
// target takes a texel of its own.
func TestTheJointTextureHoldsTheBytesOfTheJointBuffer(t *testing.T) {
	buf := skinFrame(t, false)
	tex := skinFrame(t, true)
	if buf.pbr.joints == nil || buf.pbr.jointTex != nil || tex.pbr.jointTex == nil || tex.pbr.joints != nil {
		t.Fatalf("the paths: buffer %v, texture %v (storage frame); buffer %v, texture %v (texture frame)",
			buf.pbr.joints != nil, buf.pbr.jointTex != nil, tex.pbr.joints != nil, tex.pbr.jointTex != nil)
	}
	n := 4 * len(buf.pbr.jf)
	if n != 2*64 {
		t.Fatalf("the frame wrote %d bytes of joint matrices, want two matrices", n)
	}
	written := tex.pbr.jb
	if len(written) != skinTexRow {
		t.Fatalf("the joint texture was written with %d bytes, want one row of %d", len(written), skinTexRow)
	}
	if !bytes.Equal(written[:n], buf.pbr.jb[:n]) {
		t.Error("the joint texture's texels are not the bytes of the joint buffer")
	}
	if !bytes.Equal(written[n:], make([]byte, skinTexRow-n)) {
		t.Error("the rest of the joint texture's row is not zeros")
	}
	tex.pbr.wf = append(tex.pbr.wf[:0], 0.25, 0.5)
	if !tex.ensureSkinTextures() {
		t.Fatal("the textures could not be written")
	}
	if want := []float32{0.25, 0, 0, 0, 0.5, 0, 0, 0}; !equalFloats(tex.pbr.wt, want) {
		t.Errorf("the weights as texels are %v, want %v", tex.pbr.wt, want)
	}
}

func equalFloats(a, b []float32) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
