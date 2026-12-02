package viewport3d_test

import (
	"testing"

	"github.com/rm4n0s/glutter/gluttertest"
)

// eachDevice runs fn on the full recording device and on the compatibility device, which has the features, the
// limits and the rules of the WebGL 2 device (gluttertest.Opts.GPUCompatibility, SPEC §27.13): what the view draws
// must obey them (steps 67.7 to 67.9).
func eachDevice(t *testing.T, fn func(t *testing.T, compat bool)) {
	for _, d := range []struct {
		name   string
		compat bool
	}{{"full device", false}, {"compatibility device", true}} {
		t.Run(d.name, func(t *testing.T) { fn(t, d.compat) })
	}
}

// newGPUTester is gluttertest.New with a recording GPU device, the compatibility device with compat.
func newGPUTester(t testing.TB, compat bool, opts gluttertest.Opts) *gluttertest.Tester {
	t.Helper()
	opts.GPU, opts.GPUCompatibility = true, compat
	return gluttertest.New(t, opts)
}
