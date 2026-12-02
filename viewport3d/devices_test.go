package viewport3d_test

import (
	"strings"
	"testing"

	"github.com/rm4n0s/glutter/gluttertest"
)

// eachDevice runs fn on the full recording device and on the compatibility device, which has the features, the
// limits and the rules of the WebGL 2 device (gluttertest.Opts.GPUCompatibility, SPEC §27.13): what the view draws
// without a PBR material must obey them (step 67.7).
func eachDevice(t *testing.T, fn func(t *testing.T, compat bool)) {
	for _, d := range []struct {
		name   string
		compat bool
	}{{"full device", false}, {"compatibility device", true}} {
		t.Run(d.name, func(t *testing.T) { fn(t, d.compat) })
	}
}

// newGPUTester is gluttertest.New with a recording GPU device, the compatibility device with compat. On it a test
// that needs a PBR material (needsStorage) is skipped.
func newGPUTester(t testing.TB, compat bool, opts gluttertest.Opts) *gluttertest.Tester {
	t.Helper()
	if compat {
		if step, ok := needsStorage(t.Name()); ok {
			t.Skipf("the PBR materials need storage buffers, which the compatibility device has from step %s", step)
		}
	}
	opts.GPU, opts.GPUCompatibility = true, compat
	return gluttertest.New(t, opts)
}

// needsStorage says whether the test of this name (a test, or a test and a case of it) draws a PBR material, whose
// shaders read storage buffers, and which step makes it draw on the compatibility device.
func needsStorage(name string) (step string, ok bool) {
	parts := strings.Split(name, "/")
	for _, s := range storageTests {
		if parts[0] == s.test && (s.sub == "" || parts[len(parts)-1] == strings.ReplaceAll(s.sub, " ", "_")) {
			return s.step, true
		}
	}
	return "", false
}

// storageTests are the tests (and cases) that draw a PBR material: step 67.9 removes them. (The two of the environment, which
// step 67.8 makes with render passes, draw PBR items too, and the pipeline of those fails first.)
var storageTests = []struct{ test, sub, step string }{
	{"TestTheEnvironmentIsMadeOnceAndAgainWhenItChanges", "", "67.9"},
	{"TestLeaksPBREnvironment", "", "67.9"},
	{"TestASteadyFrameAllocatesNothing", "PBR items, shaded with edges", "67.9"},
	{"TestASteadyFrameAllocatesNothing", "PBR items with a shadow, and a Phong item that casts one", "67.9"},
	{"TestASteadyFrameAllocatesNothing", "a skinned item, one with morph targets, a transparent one, and the sections", "67.9"},
	{"TestAFrameOfMovingThingsAllocatesNothing", "", "67.9"},
	{"TestLeaksTheGameLevel", "", "67.9"},
	{"TestLeaksPBRModel", "", "67.9"},
	{"TestLeaksPBRView", "", "67.9"},
	{"TestLeaksPBRDeviceLoss", "", "67.9"},
	{"TestTheStyleResolvesTheShadowAndTheToneMapping", "", "67.9"},
	{"TestPBRItemsAreDrawnIntoTheFloatTargetAndToneMapped", "", "67.9"},
	{"TestPBRItemsThatShareAMeshAndAMaterialAreOneDraw", "", "67.9"},
}
