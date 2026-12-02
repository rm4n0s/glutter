package viewport3d_test

import (
	"math/rand/v2"
	"testing"

	"github.com/rm4n0s/glutter/foundation"
	"github.com/rm4n0s/glutter/internal/scenetest"
	"github.com/rm4n0s/glutter/vecmath"
	"github.com/rm4n0s/glutter/viewport3d"
)

// wantBounds is the union of the boxes of the visible items, made the long way.
func wantBounds(s *viewport3d.Scene) vecmath.Box3 {
	b := vecmath.EmptyBox3()
	for _, it := range s.Items() {
		if it.Visible() {
			b = b.Union(it.Bounds())
		}
	}
	return b
}

// The scene keeps its bounds without a walk over every item when an item moves inside them (Scene.itemMoved); they
// must stay the exact union after every kind of change, those that grow them, shrink them, and leave them.
func TestTheBoundsOfTheSceneStayExact(t *testing.T) {
	box := scenetest.Box(1, 1, 1)
	mat := viewport3d.NewPhongMaterial()
	tests := []struct {
		name string
		run  func(t *testing.T, s, other *viewport3d.Scene, items []*viewport3d.Item, check func(string))
	}{
		{"an item inside moves inside", func(t *testing.T, s, _ *viewport3d.Scene, items []*viewport3d.Item, check func(string)) {
			items[1].SetTransform(translation(1, 1, 1))
			check("moved")
		}},
		{"an item inside moves out and grows them", func(t *testing.T, s, _ *viewport3d.Scene, items []*viewport3d.Item, check func(string)) {
			items[1].SetTransform(translation(30, 0, 0))
			check("moved out")
		}},
		{"the item that makes a face moves in and shrinks them", func(t *testing.T, s, _ *viewport3d.Scene, items []*viewport3d.Item, check func(string)) {
			items[2].SetTransform(translation(0, 0, 0))
			check("moved in")
		}},
		{"the item that makes a face is hidden, then shown", func(t *testing.T, s, _ *viewport3d.Scene, items []*viewport3d.Item, check func(string)) {
			items[2].SetVisible(false)
			check("hidden")
			items[2].SetVisible(true)
			check("shown")
		}},
		{"an item inside is hidden", func(t *testing.T, s, _ *viewport3d.Scene, items []*viewport3d.Item, check func(string)) {
			items[1].SetVisible(false)
			check("hidden")
		}},
		{"an item gets a bigger mesh", func(t *testing.T, s, _ *viewport3d.Scene, items []*viewport3d.Item, check func(string)) {
			items[1].SetMesh(scenetest.Box(40, 1, 1))
			check("bigger mesh")
		}},
		{"items are added and removed", func(t *testing.T, s, _ *viewport3d.Scene, items []*viewport3d.Item, check func(string)) {
			far := viewport3d.NewItem(box, mat, viewport3d.ItemOpts{Transform: foundation.Some(translation(0, -50, 0))})
			s.Add(far)
			check("a far item added")
			s.Remove(items[1])
			check("an inner item removed")
			s.Remove(far)
			check("the far item removed")
		}},
		{"the item that makes a face goes to another scene", func(t *testing.T, s, other *viewport3d.Scene, items []*viewport3d.Item, check func(string)) {
			other.Add(items[2])
			check("moved away")
			if got, want := other.Bounds(), wantBounds(other); got != want {
				t.Errorf("the other scene's bounds are %v, want %v", got, want)
			}
		}},
		{"a thousand random moves", func(t *testing.T, s, _ *viewport3d.Scene, items []*viewport3d.Item, check func(string)) {
			r := rand.New(rand.NewPCG(1, 2))
			for i := 0; i < 1000; i++ {
				it := items[r.IntN(len(items))]
				switch r.IntN(10) {
				case 0:
					it.SetVisible(!it.Visible())
				default:
					it.SetTransform(translation(r.Float64()*40-20, r.Float64()*40-20, r.Float64()*40-20))
				}
				check("a random move")
			}
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s, other := viewport3d.NewScene(), viewport3d.NewScene()
			// Item 0 and item 2 make the faces of the bounds; item 1 is inside them.
			items := []*viewport3d.Item{
				viewport3d.NewItem(box, mat, viewport3d.ItemOpts{Transform: foundation.Some(translation(-10, -10, -10))}),
				viewport3d.NewItem(box, mat),
				viewport3d.NewItem(box, mat, viewport3d.ItemOpts{Transform: foundation.Some(translation(10, 10, 10))}),
			}
			s.Add(items...)
			check := func(what string) {
				t.Helper()
				if got, want := s.Bounds(), wantBounds(s); got != want {
					t.Fatalf("%s: the bounds are %v, want %v", what, got, want)
				}
			}
			check("made")
			tt.run(t, s, other, items, check)
		})
	}
}

// A frame of a game: a thousand characters move inside a level, and the view reads the bounds after each move (it gives
// them to the camera when the scene notifies).
func BenchmarkMoveAThousandItemsInsideALevel(b *testing.B) {
	box := scenetest.Box(1, 1, 1)
	mat := viewport3d.NewPhongMaterial()
	s := viewport3d.NewScene()
	s.Add(viewport3d.NewItem(scenetest.Box(200, 10, 200), mat))
	items := make([]*viewport3d.Item, 1000)
	for i := range items {
		items[i] = viewport3d.NewItem(box, mat)
	}
	s.Add(items...)
	s.AddListener(func() { _ = s.Bounds() })
	b.ReportAllocs()
	for n := 0; b.Loop(); n++ {
		for i, it := range items {
			it.SetTransform(translation(float64(i%50-25), 0, float64(n%50-25)))
		}
	}
}
