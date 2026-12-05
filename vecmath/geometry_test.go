package vecmath

import (
	"math/rand/v2"
	"testing"
)

// TestABoxUnderATransformIsTheBoxOfItsCorners: the fast way of an affine matrix gives the numbers of the corners, bit for bit.
func TestABoxUnderATransformIsTheBoxOfItsCorners(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	f := func() float64 { return (r.Float64() - 0.5) * 200 }
	for i := 0; i < 2000; i++ {
		b := NewBox3(Vec3{f(), f(), f()}, Vec3{f(), f(), f()})
		m := NewMat4Translation(Vec3{f(), f(), f()}).Mul(NewQuatAxisAngle(Vec3{f(), f(), f()}.Normalize(), f()).Mat4())
		want := EmptyBox3()
		for c := 0; c < 8; c++ {
			want = want.Expand(m.TransformPoint(b.Corner(c)))
		}
		if got := b.Transform(m); got != want {
			t.Fatalf("box %d: %v, want %v", i, got, want)
		}
	}
}
