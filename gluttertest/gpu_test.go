package gluttertest

import (
	"testing"

	"github.com/rm4n0s/glutter/internal/gpu/explicit"
	"github.com/rm4n0s/glutter/ui"
)

func TestGPUDeviceOnlyWithTheOption(t *testing.T) {
	tests := []struct {
		name string
		opts Opts
		want bool
	}{
		{"by default the app has no GPU device", Opts{}, false},
		{"with the option", Opts{GPU: true}, true},
		{"with the option and a spell checker", Opts{GPU: true, SpellChecker: func(string, string) []ui.SpellCheckSpan { return nil }}, true},
		{"with a spell checker only", Opts{SpellChecker: func(string, string) []ui.SpellCheckSpan { return nil }}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ts := New(t, tt.opts)
			if got := ts.GPUDevice() != nil; got != tt.want {
				t.Fatalf("GPUDevice() != nil is %v, want %v", got, tt.want)
			}
			var host explicit.DeviceHost
			if got := ts.Dispatcher().HostAs(&host); got != tt.want {
				t.Fatalf("the dispatcher's host has a GPU device: %v, want %v", got, tt.want)
			}
			if !tt.want {
				return
			}
			dev, state := host.GPUDevice()
			if state != explicit.HostReady || dev != explicit.Device(ts.GPUDevice().Device()) {
				t.Errorf("GPUDevice() = %v, %v", dev, state)
			}
		})
	}
}

// TestGPUCompatibility: Opts.GPUCompatibility gives a recording device with the features of the WebGL 2 device, and
// keeps it after a loss and with timestamps; without it the device has every feature.
func TestGPUCompatibility(t *testing.T) {
	tests := []struct {
		name   string
		opts   Opts
		compat bool
	}{
		{"a full device", Opts{GPU: true}, false},
		{"a compatibility device", Opts{GPU: true, GPUCompatibility: true}, true},
		{"a compatibility device with a spell checker", Opts{GPU: true, GPUCompatibility: true, SpellChecker: func(string, string) []ui.SpellCheckSpan { return nil }}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ts := New(t, tt.opts)
			r := ts.GPUDevice()
			r.SupportTimestamps(1)
			check := func(when string) {
				f := r.Device().Features()
				if f.Compatibility != tt.compat || f.Compute == tt.compat || f.StorageBuffers == tt.compat || f.IndirectDraw == tt.compat ||
					f.IndependentBlend == tt.compat || !f.TimestampQuery {
					t.Errorf("%s: features = %+v", when, f)
				}
				if l := r.Device().Limits(); tt.compat != (l.MaxTextureSize == 2048) {
					t.Errorf("%s: MaxTextureSize = %d", when, l.MaxTextureSize)
				}
			}
			check("at the start")
			r.Lose()
			check("after a loss")
		})
	}
}

func TestGPURecorderEvents(t *testing.T) {
	ts := New(t, Opts{GPU: true})
	rec := ts.GPUDevice()
	var kinds []explicit.DeviceEventKind
	stop := rec.WatchGPUDevice(func(e explicit.DeviceEvent) { kinds = append(kinds, e.Kind) })
	first := rec.Device()
	rec.Lose()
	if rec.Device() == first {
		t.Error("Lose kept the device")
	}
	rec.EndApp()
	rec.EndApp() // twice does nothing more
	want := []explicit.DeviceEventKind{explicit.DeviceLost, explicit.DeviceOpened, explicit.DeviceClosed, explicit.HostEnded}
	if len(kinds) != len(want) {
		t.Fatalf("events = %v, want %v", kinds, want)
	}
	for i := range want {
		if kinds[i] != want[i] {
			t.Errorf("event %d = %v, want %v", i, kinds[i], want[i])
		}
	}
	stop()
}

func TestGPURecorderKeepsTheCallsAndTheLog(t *testing.T) {
	ts := New(t, Opts{GPU: true})
	rec := ts.GPUDevice()
	if _, err := rec.Device().NewBuffer(16, explicit.BufferVertex); err != nil {
		t.Fatal(err)
	}
	if ops := rec.Ops(); len(ops) != 1 || ops[0] != "NewBuffer" {
		t.Errorf("Ops = %v", ops)
	}
	if calls := rec.Calls(); len(calls) != 1 {
		t.Errorf("Calls = %v", calls)
	}
	rec.Reset()
	if len(rec.Ops()) != 0 {
		t.Errorf("Reset kept %v", rec.Ops())
	}
	rec.GPULogger().Info("hello", "n", 1)
	if !rec.LogContains("hello") {
		t.Errorf("Logs = %q", rec.Logs())
	}
	rec.ClearLogs()
	if rec.Logs() != "" {
		t.Errorf("ClearLogs kept %q", rec.Logs())
	}
}
