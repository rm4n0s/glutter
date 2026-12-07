package viewport3d_test

import (
	"math"
	"testing"

	"github.com/rm4n0s/glutter/internal/scenetest"
	"github.com/rm4n0s/glutter/vecmath"
)

// BenchmarkMovingInstances is the update of a frame of the moving scene of the 3D comparison (10,000 copies that all move), and the
// part of it that is the app's own: the positions computed without being given to the copies.
func BenchmarkMovingInstances(b *testing.B) {
	cmp := scenetest.NewComparison("moving", 200, 100)
	in := cmp.Instances
	n := in.Count()
	b.Run("the positions alone", func(b *testing.B) {
		pos := make([]vecmath.Vec3, n)
		for f := 0; f < b.N; f++ {
			t := float64(f) * 0.01
			for i := range pos {
				pos[i] = vecmath.Vec3{X: float64(i % 100), Y: float64(i / 100), Z: math.Sin(float64(i)*0.1 + t)}
			}
		}
	})
	b.Run("SetPositions", func(b *testing.B) {
		pos := make([]vecmath.Vec3, n)
		for f := 0; f < b.N; f++ {
			t := float64(f) * 0.01
			for i := range pos {
				pos[i] = vecmath.Vec3{X: float64(i % 100), Y: float64(i / 100), Z: math.Sin(float64(i)*0.1 + t)}
			}
			in.SetPositions(0, pos)
		}
	})
	b.Run("SetPosition", func(b *testing.B) {
		for f := 0; f < b.N; f++ {
			t := float64(f) * 0.01
			for i := 0; i < n; i++ {
				in.SetPosition(i, vecmath.Vec3{X: float64(i % 100), Y: float64(i / 100), Z: math.Sin(float64(i)*0.1 + t)})
			}
		}
	})
}
