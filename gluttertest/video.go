package gluttertest

import (
	"image"
	"time"

	"github.com/rm4n0s/glutter/internal/platform"
	"github.com/rm4n0s/glutter/internal/platform/fake"
	"github.com/rm4n0s/glutter/ui"
)

// TestVideo is the video player of the test platform (step 84.1): a test adds the videos that package video opens, keyed by
// their source (an asset's key, a URL or a file's path), and reads what the app asked of the players. A video's frames are
// pictures made from numbers (VideoFrame: each shows its number), which come on the tester's fake clock, so that Pump steps
// through a video.
//
// Flutter: no counterpart
type TestVideo struct {
	t *Tester
}

// VideoSpec describes a video of the test platform. The zero value is a video of 2 seconds, 64x48 pixels, 10 frames a
// second.
//
// Flutter: no counterpart
type VideoSpec struct {
	// Width and Height are the size of the frames; the default is 64x48.
	Width, Height int
	// Duration is the length of the video; the default is 2 seconds.
	Duration time.Duration
	// FPS is the number of frames a second; the default is 10.
	FPS int
	// Rotation is the rotation the player reports, in degrees: 0, 90, 180 or 270.
	Rotation int
	// OpenDelay is how long, on the fake clock, the player takes to open the video; 0 opens it at once.
	OpenDelay time.Duration
	// Codec names the codec in the error of a video that is Unsupported.
	Codec string
	// Unsupported makes the player fail to open the video with VideoUnsupported.
	Unsupported bool
	// FailAt, when above 0, makes the playback fail with VideoPlaybackFailed when it reaches that time.
	FailAt time.Duration
}

// Video returns the video player of the tester.
//
// Flutter: no counterpart
func (t *Tester) Video() *TestVideo { return &TestVideo{t: t} }

// Add makes the video with the source one that the player opens. A source that was not added fails to open with
// VideoOpenFailed.
//
// Flutter: no counterpart
func (v *TestVideo) Add(source string, spec VideoSpec) {
	v.t.videosvc.Add(source, fake.VideoSpec{
		Width: spec.Width, Height: spec.Height, Duration: spec.Duration, FPS: spec.FPS, Rotation: spec.Rotation,
		OpenDelay: spec.OpenDelay, Codec: spec.Codec, Unsupported: spec.Unsupported, FailAt: spec.FailAt,
	})
}

// SetUnavailable makes the platform one without a video player (every Initialize fails with VideoUnsupported), or gives
// the player back.
//
// Flutter: no counterpart
func (v *TestVideo) SetUnavailable(unavailable bool) {
	if unavailable {
		v.t.host.VideoService = platform.UnavailableVideo{Name: "test"}
	} else {
		v.t.host.VideoService = v.t.videosvc
	}
}

// TestVideoPlayer is a player that package video opened on the test platform.
//
// Flutter: no counterpart
type TestVideoPlayer struct {
	p *fake.VideoPlayer
}

// TestVideoPlayerState is what the app asked of a player of the test platform.
//
// Flutter: no counterpart
type TestVideoPlayerState struct {
	// Source is the source the player opened: an asset's key, a URL or a file's path.
	Source string
	// Ready says that the player opened the video; Playing, Looping and Closed are its state.
	Ready, Playing, Looping, Closed bool
	// Volume and Speed are the last ones the app set.
	Volume, Speed float64
	// Position is the time of the playback now.
	Position time.Duration
	// Plays and Seeks count the calls of Play and SeekTo that reached the player.
	Plays, Seeks int
}

// Players returns the players that package video opened, in order, with the 16 newest of the closed ones.
//
// Flutter: no counterpart
func (v *TestVideo) Players() []*TestVideoPlayer {
	ps := v.t.videosvc.Players()
	out := make([]*TestVideoPlayer, len(ps))
	for i, p := range ps {
		out[i] = &TestVideoPlayer{p: p}
	}
	return out
}

// OpenPlayers is the number of players that package video opened and did not close.
//
// Flutter: no counterpart
func (v *TestVideo) OpenPlayers() int { return v.t.videosvc.OpenPlayers() }

// FrameSources is the number of sources of frames registered with the renderer: one for each controller whose player is
// open.
//
// Flutter: no counterpart
func (v *TestVideo) FrameSources() int { return v.t.host.Textures.FrameSources() }

// State returns what the app asked of the player.
//
// Flutter: no counterpart
func (p *TestVideoPlayer) State() TestVideoPlayerState {
	s := p.p.State()
	return TestVideoPlayerState{
		Source: s.Source.URI, Ready: s.Ready, Playing: s.Playing, Looping: s.Looping, Closed: s.Closed,
		Volume: s.Volume, Speed: s.Speed, Position: s.Position, Plays: s.Plays, Seeks: s.Seeks,
	}
}

// VideoFrame is the frame with the number n of a video of the test platform, width x height pixels: its color comes
// from the number, and its top quarter shows the number's 8 bits, highest first, as squares, white for 1 and black for 0.
//
// Flutter: no counterpart
func VideoFrame(n, width, height int) *ui.Image { return fake.VideoFrame(n, width, height) }

// VideoFrameNumber reads the number of a frame of a video of the test platform where it was drawn: in the rectangle r of
// the image (a screenshot). ok is false when the rectangle shows no such frame.
//
// Flutter: no counterpart
func VideoFrameNumber(img *image.RGBA, r image.Rectangle) (n int, ok bool) {
	r = r.Sub(img.Rect.Min)
	return fake.VideoFrameNumber(img.Pix, img.Stride, r.Min.X, r.Min.Y, r.Dx(), r.Dy())
}
