package video

import (
	"testing"
	"testing/fstest"
	"time"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/glutter/gluttertest"
)

// TestVideoPlayerControllerErrors checks the error of each way a video fails, its route and the value it leaves.
func TestVideoPlayerControllerErrors(t *testing.T) {
	tests := []struct {
		name  string
		setup func(ts *gluttertest.Tester) *VideoPlayerController
		play  bool
		tag   string
		route string
		meta  map[string]any
	}{
		{"a file that is not there", func(ts *gluttertest.Tester) *VideoPlayerController {
			return NewVideoPlayerControllerFile("/missing.mp4")
		}, false, TagVideoOpenFailed, "VideoPlayerController.Initialize->VideoPlayerController.open->Video.Open->VideoPlayer.open->VideoPlayer.openSource." + TagVideoOpenFailed, map[string]any{"reason": "not added"}},
		{"a codec the platform has not", func(ts *gluttertest.Tester) *VideoPlayerController {
			ts.Video().Add("/av1.webm", gluttertest.VideoSpec{Unsupported: true, Codec: "av1"})
			return NewVideoPlayerControllerFile("/av1.webm")
		}, false, TagVideoUnsupported, "VideoPlayerController.Initialize->VideoPlayerController.open->Video.Open->VideoPlayer.open->VideoPlayer.openSource." + TagVideoUnsupported, map[string]any{"codec": "av1"}},
		{"a playback that fails", func(ts *gluttertest.Tester) *VideoPlayerController {
			ts.Video().Add("/broken.mp4", gluttertest.VideoSpec{FailAt: 500 * time.Millisecond})
			return NewVideoPlayerControllerFile("/broken.mp4")
		}, true, TagVideoPlaybackFailed, "Fake.Advance->VideoPlayer.tick." + TagVideoPlaybackFailed, map[string]any{"reason": "FailAt"}},
		{"no video player", func(ts *gluttertest.Tester) *VideoPlayerController {
			ts.Video().SetUnavailable(true)
			return NewVideoPlayerControllerFile("/v.mp4")
		}, false, TagVideoUnsupported, "VideoPlayerController.Initialize->VideoPlayerController.open->UnavailableVideo.Open." + TagVideoUnsupported, map[string]any{"platform": "test"}},
		{"an asset that is not there", func(ts *gluttertest.Tester) *VideoPlayerController {
			return NewVideoPlayerControllerAsset("videos/missing.mp4")
		}, false, "AssetNotFound", "VideoPlayerController.Initialize->VideoPlayerController.Initialize.func1->FSAssetBundle.Load." + "AssetNotFound", nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ts := gluttertest.New(t, gluttertest.Opts{Assets: fstest.MapFS{"videos/a.mp4": {Data: []byte("v")}}})
			c := tt.setup(ts)
			defer c.Dispose()
			err := initialized(t, ts, c)
			if tt.play {
				if err != nil {
					t.Fatal(err)
				}
				c.Play()
				ts.Pump(time.Second)
				err = c.Value().Err
			}
			appErr, ok := errors.FromError(err)
			if !ok {
				t.Fatalf("expected *errors.Error, got %T (%v)", err, err)
			}
			if appErr.Tag != tt.tag || !appErr.HasRoute(tt.route) {
				t.Errorf("tag %s, route %s; want %s", appErr.Tag, appErr.Route(), tt.route)
			}
			for k, want := range tt.meta {
				if got := appErr.Metadata[k]; got != want {
					t.Errorf("metadata %s = %v, want %v", k, got, want)
				}
			}
			v := c.Value()
			if !v.HasError() || v.Err != err || v.ErrorDescription != err.Error() || v.IsInitialized || v.IsPlaying {
				t.Errorf("value = %v", v)
			}
		})
	}
}
