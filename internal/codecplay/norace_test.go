//go:build !race

package codecplay

// raceEnabled is true when the tests run under the race detector, which makes the decoders several times slower.
const raceEnabled = false
