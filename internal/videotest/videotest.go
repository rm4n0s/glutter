// Package videotest holds the test videos of the platforms' video players (step 84.2, SPEC §34.5) and what their tests know of
// them: two seconds at 30 frames a second, in which each frame shows its number as fake.VideoFrame draws it (read back with
// fake.VideoFrameNumber), with a sine of 440 Hz as the sound, in H.264 (MP4), VP9 and AV1 (WebM), at 320x240 and 1920x1080.
// internal/videotest/gen makes them (go generate ./video). The apps of the device and browser tests embed them through Files;
// the tests that open a file use Path. It does not import testing.
//
// Flutter: no counterpart
package videotest

import (
	"embed"
	"path/filepath"
	"runtime"
	"time"
)

// Files are the test videos, by their names.
//
//go:embed *.mp4 *.webm
var Files embed.FS

// The timing of every test video.
const (
	// FPS is the number of frames a second.
	FPS = 30
	// Frames is the number of frames, numbered from 0.
	Frames = 60
	// Duration is the length of a video.
	Duration = Frames * time.Second / FPS
)

// Video is one test video.
type Video struct {
	// Name is its file name in Files and beside this package.
	Name string
	// Width and Height are the size of its frames.
	Width, Height int
	// Codec is "h264", "vp9" or "av1"; Container "mp4" or "webm".
	Codec, Container string
	// MIME is its type, with the codecs, for a browser's canPlayType.
	MIME string
}

// Videos are the test videos, the small ones first.
var Videos = []Video{
	{"count-320x240-h264.mp4", 320, 240, "h264", "mp4", `video/mp4; codecs="avc1.640015, mp4a.40.2"`},
	{"count-320x240-vp9.webm", 320, 240, "vp9", "webm", `video/webm; codecs="vp09.00.10.08, opus"`},
	{"count-320x240-av1.webm", 320, 240, "av1", "webm", `video/webm; codecs="av01.0.00M.08, opus"`},
	{"count-1920x1080-h264.mp4", 1920, 1080, "h264", "mp4", `video/mp4; codecs="avc1.640028, mp4a.40.2"`},
	{"count-1920x1080-vp9.webm", 1920, 1080, "vp9", "webm", `video/webm; codecs="vp09.00.40.08, opus"`},
	{"count-1920x1080-av1.webm", 1920, 1080, "av1", "webm", `video/webm; codecs="av01.0.08M.08, opus"`},
}

// MPEG2 is the 320x240 video as MPEG-2 in MP4, without sound: a codec that the Android emulator has no decoder for, so that its
// player says VideoUnsupported (step 84.4). The other platforms do not play it in their tests.
var MPEG2 = Video{"count-320x240-mpeg2.mp4", 320, 240, "mpeg2", "mp4", `video/mp4; codecs="mp4v.61"`}

// Path returns the absolute path of a test video in the source tree, for the tests that run beside it.
func Path(name string) string {
	_, file, _, _ := runtime.Caller(0)
	return filepath.Join(filepath.Dir(file), name)
}

// FrameAt returns the number of the frame that a video shows at a time: the last frame from its end on.
func FrameAt(at time.Duration) int {
	return min(Frames-1, max(0, int(at*FPS/time.Second)))
}
