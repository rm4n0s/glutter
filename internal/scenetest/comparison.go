package scenetest

import (
	"math"

	"github.com/rm4n0s/glutter/foundation"
	"github.com/rm4n0s/glutter/ui"
	"github.com/rm4n0s/glutter/vecmath"
	"github.com/rm4n0s/glutter/viewport3d"
)

// Comparison is a scene of the 3D comparison with three.js (benchmarks/threejs, docs/BENCHMARKS.md) and what a frame of it
// changes: the camera turns about the vertical axis, and the copies of the moving scene all move. The benchmark's app and the
// tests that count the calls of its frames share it.
type Comparison struct {
	Scene     *viewport3d.Scene
	Camera    *viewport3d.Camera
	Instances *viewport3d.Instances
	start     viewport3d.CameraPose
	// positions are those of the copies at a frame, which Update gives them in one call.
	positions []vecmath.Vec3
}

// NewComparison makes the scene of a name of the comparison (terrace, onebox, shared, moving, separate) for a target of w x h
// pixels, shaded on the background of the comparison; nil for a name it does not know.
func NewComparison(name string, w, h int) *Comparison {
	c := &Comparison{}
	switch name {
	case "terrace":
		c.Scene, c.Camera = TerraceScene(w, h)
	case "onebox":
		c.Scene = viewport3d.NewScene()
		c.Scene.Add(viewport3d.NewItem(Box(0.8, 0.8, 0.8), viewport3d.NewPhongMaterial()))
		c.Camera = Isometric(c.Scene, w, h)
	case "shared", "moving":
		c.Scene, c.Camera = InstancedScene(w, h)
	case "separate":
		c.Scene, c.Camera = SeparateScene(w, h)
	default:
		return nil
	}
	c.Scene.SetStyle(viewport3d.SceneStyle{DisplayMode: viewport3d.DisplayModeShaded, Background: foundation.Some(ui.NewColor(0xFF22272E))})
	if name == "moving" {
		items := c.Scene.Items()
		c.Instances = viewport3d.NewInstances(items[0].Mesh(), items[0].Material(), len(items), viewport3d.InstancesOpts{
			Bounds: foundation.Some(vecmath.NewBox3(vecmath.Vec3{X: -2, Y: -2, Z: -2}, vecmath.Vec3{X: 102, Y: 102, Z: 2}))})
		c.Scene.Clear()
		c.Scene.AddInstances(c.Instances)
		c.positions = make([]vecmath.Vec3, c.Instances.Count())
	}
	c.start = c.Camera.Pose()
	return c
}

// Start is the pose of the camera at time 0.
func (c *Comparison) Start() viewport3d.CameraPose { return c.start }

// Update sets the scene to time t, in seconds.
func (c *Comparison) Update(t float64) {
	p := c.start
	p.Orientation = vecmath.NewQuatAxisAngle(vecmath.Vec3Y, 0.4*math.Sin(t)).Mul(c.start.Orientation)
	c.Camera.SetPose(p)
	if in := c.Instances; in != nil {
		for i := range c.positions {
			c.positions[i] = vecmath.Vec3{X: float64(i % 100), Y: float64(i / 100), Z: math.Sin(float64(i)*0.1 + t)}
		}
		in.SetPositions(0, c.positions)
	}
}
