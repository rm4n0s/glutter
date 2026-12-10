package android

import (
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/glutter/internal/platform"
	"github.com/rm4n0s/glutter/ui"
)

// recordingSink records the calls of a player.
type recordingSink struct {
	mu     sync.Mutex
	calls  []string
	info   platform.VideoInfo
	frames []*ui.Image
	ranges []platform.VideoRange
	err    error
}

func (s *recordingSink) add(c string) { s.mu.Lock(); s.calls = append(s.calls, c); s.mu.Unlock() }
func (s *recordingSink) Ready(info platform.VideoInfo) {
	s.mu.Lock()
	s.info = info
	s.mu.Unlock()
	s.add("ready")
}
func (s *recordingSink) Frame(img *ui.Image, _ time.Duration) {
	s.mu.Lock()
	s.frames = append(s.frames, img)
	s.mu.Unlock()
	s.add("frame")
}
func (s *recordingSink) Playing(p bool) {
	if p {
		s.add("playing")
	} else {
		s.add("paused")
	}
}
func (s *recordingSink) Buffering(b bool) {
	if b {
		s.add("buffering")
	} else {
		s.add("buffered-enough")
	}
}
func (s *recordingSink) Buffered(r []platform.VideoRange) {
	s.mu.Lock()
	s.ranges = r
	s.mu.Unlock()
	s.add("buffered")
}
func (s *recordingSink) Ended() { s.add("ended") }
func (s *recordingSink) Failed(err error) {
	s.mu.Lock()
	s.err = err
	s.mu.Unlock()
	s.add("failed")
}

// gray is a picture of 4x2 pixels of one gray (Y) and no color, in planes of the layout of NV12 (U and V interleaved) with padded
// rows, cropped from the left and the top.
func grayPlanes(y byte) yuvPlanes {
	const row = 8
	p := yuvPlanes{Width: 4, Height: 2, CropLeft: 2, CropTop: 2, YRow: row, YPix: 1, UVRow: row, UVPix: 2}
	p.Y = make([]byte, row*4)
	for i := range p.Y {
		p.Y[i] = y
	}
	uv := make([]byte, row*2)
	for i := range uv {
		uv[i] = 128
	}
	p.U, p.V = uv, uv[1:]
	return p
}

func TestVideoFramesOfYUVPlanes(t *testing.T) {
	for _, tt := range []struct {
		name    string
		planes  yuvPlanes
		bt709   bool
		want    [4]byte
		invalid bool
	}{
		{"black", grayPlanes(16), false, [4]byte{0, 0, 0, 255}, false},
		{"white", grayPlanes(235), true, [4]byte{255, 255, 255, 255}, false},
		{"gray", grayPlanes(126), false, [4]byte{128, 128, 128, 255}, false},
		{"red of BT.601", yuvPlanes{Width: 1, Height: 1, Y: []byte{81}, YRow: 1, YPix: 1, U: []byte{90}, V: []byte{240}, UVRow: 1, UVPix: 1},
			false, [4]byte{255, 0, 0, 255}, false},
		{"red of BT.709", yuvPlanes{Width: 1, Height: 1, Y: []byte{63}, YRow: 1, YPix: 1, U: []byte{102}, V: []byte{240}, UVRow: 1, UVPix: 1},
			true, [4]byte{255, 0, 0, 255}, false},
		{"planes too small", func() yuvPlanes { p := grayPlanes(16); p.Y = p.Y[:20]; return p }(), false, [4]byte{}, true},
		{"chroma too small", func() yuvPlanes { p := grayPlanes(16); p.V = p.V[:3]; return p }(), false, [4]byte{}, true},
		{"no size", yuvPlanes{}, false, [4]byte{}, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			img := tt.planes.rgba(tt.bt709)
			if tt.invalid {
				if img != nil {
					t.Fatal("a frame of planes that are too small")
				}
				return
			}
			if img == nil {
				t.Fatal("no frame")
			}
			pix, w, h := img.Pixels(), img.Width(), img.Height()
			if w != tt.planes.Width || h != tt.planes.Height {
				t.Fatalf("the frame is %dx%d", w, h)
			}
			for i := 0; i < len(pix); i += 4 {
				for c := range 4 {
					if d := int(pix[i+c]) - int(tt.want[c]); d < -2 || d > 2 {
						t.Fatalf("pixel %d is %v, want %v", i/4, pix[i:i+4], tt.want)
					}
				}
			}
		})
	}
}

func TestVideoOpenSendsTheSource(t *testing.T) {
	file := filepath.Join(t.TempDir(), "v.mp4")
	if err := os.WriteFile(file, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		name   string
		src    platform.VideoSource
		kind   int64
		fields []string
	}{
		{"an asset", platform.VideoSource{Kind: platform.VideoSourceAsset, URI: "a.mp4", Data: []byte{0, 1, 2}}, videoSourceAsset,
			[]string{"a.mp4", "\x00\x01\x02"}},
		{"a URL", platform.VideoSource{Kind: platform.VideoSourceNetwork, URI: "https://x/v.webm",
			HTTPHeaders: map[string]string{"b": "2", "a": "1"}}, videoSourceNetwork, []string{"https://x/v.webm", "a", "1", "b", "2"}},
		{"a file", platform.VideoSource{Kind: platform.VideoSourceFile, URI: file}, videoSourceFile, []string{file}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			b, h := newBridge(), newFakeHost()
			v := &Video{b: b, h: h}
			p, err := v.Open(tt.src, &recordingSink{})
			if err != nil {
				t.Fatal(err)
			}
			cmds := h.sentCommands()
			if len(cmds) != 1 || cmds[0].Op != opVideoOpen || cmds[0].B != tt.kind || cmds[0].A != 1 {
				t.Fatalf("the commands %+v", cmds)
			}
			got, ok := splitFields(cmds[0].S)
			if !ok || !slices.Equal(got, tt.fields) {
				t.Errorf("the fields %q, want %q", got, tt.fields)
			}
			p.Close()
			p.Play()
			if cmds := h.sentCommands(); len(cmds) != 2 || cmds[1].Op != opVideoClose {
				t.Errorf("the commands after Close %+v", cmds)
			}
		})
	}
}

func TestVideoOpenFailsWithoutAFile(t *testing.T) {
	for _, tt := range []struct {
		name, uri, route string
	}{
		{"a relative path", "v.mp4", "Video.Open.VideoOpenFailed"},
		{"no file", filepath.Join(t.TempDir(), "none.mp4"), "Video.Open.VideoOpenFailed"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			v := &Video{b: newBridge(), h: newFakeHost()}
			_, err := v.Open(platform.VideoSource{Kind: platform.VideoSourceFile, URI: tt.uri}, &recordingSink{})
			appErr, ok := errors.FromError(err)
			if !ok {
				t.Fatalf("expected *errors.Error, got %T", err)
			}
			if !appErr.HasRoute(tt.route) {
				t.Errorf("unexpected failure path: %s", appErr.Route())
			}
		})
	}
}

func TestVideoEventsReachTheSink(t *testing.T) {
	b, h := newBridge(), newFakeHost()
	v := &Video{b: b, h: h}
	sink := &recordingSink{}
	p, err := v.Open(platform.VideoSource{Kind: platform.VideoSourceAsset, URI: "a.mp4", Data: []byte{1}}, sink)
	if err != nil {
		t.Fatal(err)
	}
	b.videoEvent(1, videoEventReady, 1920, 1080, 2000, "90")
	b.videoEvent(1, videoEventBuffered, 50, 2000, 0, "")
	b.videoEvent(1, videoEventPlaying, 1, 0, 0, "")
	b.videoFrame(1, 300*time.Millisecond, grayPlanes(16))
	if got := p.Position(); got != 300*time.Millisecond {
		t.Errorf("the position after a frame is %v", got)
	}
	p.SeekTo(time.Second)
	b.videoEvent(1, videoEventPosition, 1000, 0, 0, "")
	if got := p.Position(); got != time.Second {
		t.Errorf("the position after the seek is %v", got)
	}
	b.videoEvent(1, videoEventBuffering, 1, 0, 0, "")
	b.videoEvent(1, videoEventEnded, 0, 0, 0, "")
	b.videoEvent(2, videoEventEnded, 0, 0, 0, "") // no such player
	want := []string{"ready", "buffered", "playing", "frame", "buffering", "ended"}
	if !slices.Equal(sink.calls, want) {
		t.Errorf("the calls %q, want %q", sink.calls, want)
	}
	if sink.info != (platform.VideoInfo{Width: 1920, Height: 1080, Duration: 2 * time.Second, Rotation: 90}) {
		t.Errorf("the info %+v", sink.info)
	}
	if len(sink.ranges) != 1 || sink.ranges[0].End != time.Second {
		t.Errorf("the ranges %+v", sink.ranges)
	}
	p.SetVolume(2)
	p.SetSpeed(1.5)
	p.SetLooping(true)
	cmds := h.sentCommands()
	if got := cmds[len(cmds)-3:]; got[0].Op != opVideoVolume || got[0].B != 1e6 || got[1].Op != opVideoSpeed || got[1].B != 1.5e6 ||
		got[2].Op != opVideoLoop || got[2].B != 1 {
		t.Errorf("the commands %+v", got)
	}
	p.Close()
	b.videoEvent(1, videoEventEnded, 0, 0, 0, "")
	b.videoFrame(1, 0, grayPlanes(16))
	if len(sink.calls) != len(want) {
		t.Errorf("calls after Close: %q", sink.calls[len(want):])
	}
}

func TestVideoErrorsOfTheJavaSide(t *testing.T) {
	for _, tt := range []struct {
		name          string
		kind          int
		x, y          int64
		text          string
		route, reason string
		meta          string
	}{
		{"no decoder", videoEventUnsupported, 0, 0, "video/av01",
			"bridge.videoEvent->videoPlayer.onEvent.VideoUnsupported", "", "video/av01"},
		{"a source that cannot be read", videoEventOpenFailed, 0, 0, "java.io.FileNotFoundException: x",
			"bridge.videoEvent->videoPlayer.onEvent.VideoOpenFailed", "java.io.FileNotFoundException: x", ""},
		{"MediaPlayer's error before it is ready", videoEventOpenFailed, mediaErrorUnknown, mediaErrorIO, "",
			"bridge.videoEvent->videoPlayer.onEvent.VideoOpenFailed", "the source could not be read", ""},
		{"MediaPlayer's error while it plays", videoEventPlaybackFailed, mediaErrorServerDied, 0, "",
			"bridge.videoEvent->videoPlayer.onEvent.VideoPlaybackFailed", "the media server died", ""},
		{"an unknown error", videoEventPlaybackFailed, mediaErrorUnknown, -38, "",
			"bridge.videoEvent->videoPlayer.onEvent.VideoPlaybackFailed", "MediaPlayer error 1 -38", ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			b := newBridge()
			v := &Video{b: b, h: newFakeHost()}
			sink := &recordingSink{}
			if _, err := v.Open(platform.VideoSource{Kind: platform.VideoSourceAsset, URI: "a"}, sink); err != nil {
				t.Fatal(err)
			}
			b.videoEvent(1, tt.kind, tt.x, tt.y, 0, tt.text)
			appErr, ok := errors.FromError(sink.err)
			if !ok {
				t.Fatalf("expected *errors.Error, got %T", sink.err)
			}
			if !appErr.HasRoute(tt.route) {
				t.Errorf("unexpected failure path: %s", appErr.Route())
			}
			if tt.reason != "" && appErr.Metadata["reason"] != tt.reason {
				t.Errorf("the reason %v, want %q", appErr.Metadata["reason"], tt.reason)
			}
			if tt.meta != "" && appErr.Metadata["codec"] != tt.meta {
				t.Errorf("the codec %v, want %q", appErr.Metadata["codec"], tt.meta)
			}
		})
	}
}
