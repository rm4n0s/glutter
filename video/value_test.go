package video

import (
	"testing"
	"time"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/glutter/ui"
)

func TestVideoPlayerValueUninitializedAndErroneous(t *testing.T) {
	err := errors.New(TagVideoOpenFailed, "foo")
	tests := []struct {
		name    string
		v       VideoPlayerValue
		wantErr bool
	}{
		{"uninitialized", NewVideoPlayerValueUninitialized(), false},
		{"erroneous", NewVideoPlayerValueErroneous(err), true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			v := tt.v
			if v.Duration != 0 || v.Position != 0 || v.Caption != CaptionNone || v.CaptionOffset != 0 || len(v.Buffered) != 0 ||
				v.IsPlaying || v.IsLooping || v.IsBuffering || v.Volume != 1 || v.PlaybackSpeed != 1 || v.Size != (ui.Size{}) ||
				v.IsInitialized || v.AspectRatio() != 1 {
				t.Errorf("value = %v", v)
			}
			if v.HasError() != tt.wantErr {
				t.Errorf("HasError = %v", v.HasError())
			}
			if tt.wantErr && (v.ErrorDescription != err.Error() || v.Err != err) {
				t.Errorf("error = %q, %v", v.ErrorDescription, v.Err)
			}
		})
	}
}

func TestVideoPlayerValueString(t *testing.T) {
	v := VideoPlayerValue{
		Duration: 5 * time.Second, Size: ui.Size{Width: 400, Height: 300}, Position: time.Second,
		Caption: Caption{Text: "foo"}, CaptionOffset: 250 * time.Millisecond,
		Buffered:      []DurationRange{{0, 4 * time.Second}},
		IsInitialized: true, IsPlaying: true, IsLooping: true, IsBuffering: true, Volume: 0.5, PlaybackSpeed: 1.5,
	}
	want := "VideoPlayerValue(duration: 0:00:05.000000, " +
		"size: Size(400.0, 300.0), " +
		"position: 0:00:01.000000, " +
		"caption: Caption(number: 0, start: 0:00:00.000000, end: 0:00:00.000000, text: foo), " +
		"captionOffset: 0:00:00.250000, " +
		"buffered: [DurationRange(start: 0:00:00.000000, end: 0:00:04.000000)], " +
		"isInitialized: true, isPlaying: true, isLooping: true, isBuffering: true, volume: 0.5, playbackSpeed: 1.5, " +
		"errorDescription: null, isCompleted: false)"
	if got := v.String(); got != want {
		t.Errorf("String() =\n%s\nwant\n%s", got, want)
	}
}

func TestVideoPlayerValueAspectRatio(t *testing.T) {
	tests := []struct {
		name string
		size ui.Size
		want float64
	}{
		{"640x480", ui.Size{Width: 640, Height: 480}, 4.0 / 3},
		{"no size", ui.Size{}, 1},
		{"no height", ui.Size{Width: 640}, 1},
		{"no width", ui.Size{Height: 480}, 1},
		{"negative", ui.Size{Width: 640, Height: -480}, 1},
	}
	for _, tt := range tests {
		v := VideoPlayerValue{IsInitialized: true, Size: tt.size, Duration: time.Second}
		if got := v.AspectRatio(); got != tt.want {
			t.Errorf("%s: AspectRatio = %v, want %v", tt.name, got, tt.want)
		}
	}
}

func TestDurationRange(t *testing.T) {
	r := DurationRange{Start: 100 * time.Millisecond, End: 200 * time.Millisecond}
	if r.StartFraction(time.Second) != 0.1 || r.EndFraction(time.Second) != 0.2 {
		t.Errorf("fractions %v %v", r.StartFraction(time.Second), r.EndFraction(time.Second))
	}
}
