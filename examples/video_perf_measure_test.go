//go:build linux && (glutter_display || glutter_wine)

package examples

import (
	"fmt"
	"testing"
	"time"

	"github.com/rm4n0s/glutter/internal/procstat"
)

// videoUsage is what the processes used over the window: the share of one core, and the memory at its end.
type videoUsage struct {
	CoreShare float64
	PSS, RSS  int64
	Processes int
}

func (u videoUsage) String() string {
	return fmt.Sprintf("%.0f%% of a core, PSS %d MB, RSS %d MB, %d processes", 100*u.CoreShare, u.PSS>>20, u.RSS>>20, u.Processes)
}

// measureVideo waits for the settle and reads the usage that read gives at the start and at the end of the window; alive says
// whether the program still runs.
func measureVideo(t *testing.T, read func() (procstat.Usage, error), alive func() bool) videoUsage {
	t.Helper()
	time.Sleep(perfVideoSettle)
	if !alive() {
		t.Fatal("the program ended before the measurement")
	}
	u0, err := read()
	if err != nil {
		t.Fatal(err)
	}
	t0 := time.Now()
	time.Sleep(perfVideoWindow)
	u1, err := read()
	if err != nil {
		t.Fatal(err)
	}
	window := time.Since(t0)
	if !alive() {
		t.Fatal("the program ended during the measurement")
	}
	return videoUsage{CoreShare: float64(u1.CPU-u0.CPU) / float64(window), PSS: u1.PSS, RSS: u1.RSS, Processes: u1.Processes}
}
