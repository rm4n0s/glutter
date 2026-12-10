//go:build linux && !android

package gst

import (
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
	"unsafe"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/glutter/internal/platform"
	"github.com/rm4n0s/glutter/internal/platform/fake"
	"github.com/rm4n0s/glutter/internal/platform/linux/dl"
	"github.com/rm4n0s/glutter/internal/platform/linux/dl/layouttest"
	"github.com/rm4n0s/glutter/internal/videotest"
	"github.com/rm4n0s/glutter/ui"
)

// TestMain gives GStreamer a registry of its own in a temporary directory, so that a test scans the plugins that it can load
// itself, and never reads or writes the registry of the user.
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "glutter-gst-test-")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if os.Getenv("GST_REGISTRY") == "" {
		_ = os.Setenv("GST_REGISTRY", filepath.Join(dir, "registry.bin"))
	}
	code := m.Run()
	_ = os.RemoveAll(dir)
	os.Exit(code)
}

// newTestVideo returns a player whose sound goes to a fakesink; the test skips without GStreamer.
func newTestVideo(t *testing.T) *Video {
	t.Helper()
	v := &Video{audioSink: "fakesink"}
	v.once.Do(func() { v.lib, v.err = loadLibrary() })
	if v.err != nil {
		t.Skipf("no GStreamer: %v", v.err)
	}
	return v
}

// event is one call of the sink.
type event struct {
	kind   string // ready, frame, playing, buffering, buffered, ended, failed
	info   platform.VideoInfo
	number int // the number the frame shows; -1 when it cannot be read
	at     time.Duration
	wall   time.Time
	err    error
}

// recorder is a platform.VideoSink that keeps the events and hands them to the test.
type recorder struct {
	mu     sync.Mutex
	events []event
	signal chan struct{}
}

func newRecorder() *recorder { return &recorder{signal: make(chan struct{}, 1)} }

func (r *recorder) add(e event) {
	e.wall = time.Now()
	r.mu.Lock()
	r.events = append(r.events, e)
	r.mu.Unlock()
	select {
	case r.signal <- struct{}{}:
	default:
	}
}

func (r *recorder) Ready(info platform.VideoInfo) { r.add(event{kind: "ready", info: info}) }
func (r *recorder) Frame(img *ui.Image, at time.Duration) {
	n, ok := fake.VideoFrameNumber(img.Pixels(), 4*img.Width(), 0, 0, img.Width(), img.Height())
	if !ok {
		n = -1
	}
	r.add(event{kind: "frame", number: n, at: at})
}
func (r *recorder) Playing(bool)                   { r.add(event{kind: "playing"}) }
func (r *recorder) Buffering(bool)                 { r.add(event{kind: "buffering"}) }
func (r *recorder) Buffered([]platform.VideoRange) { r.add(event{kind: "buffered"}) }
func (r *recorder) Ended()                         { r.add(event{kind: "ended"}) }
func (r *recorder) Failed(err error)               { r.add(event{kind: "failed", err: err}) }

// since returns the events from index i on.
func (r *recorder) since(i int) []event {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]event(nil), r.events[min(i, len(r.events)):]...)
}

func (r *recorder) count() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.events)
}

// waitFor waits until an event from index i on satisfies ok, and returns it.
func (r *recorder) waitFor(t *testing.T, i int, what string, timeout time.Duration, ok func(event) bool) event {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for {
		for _, e := range r.since(i) {
			if ok(e) {
				return e
			}
			if e.kind == "failed" {
				t.Fatalf("waiting for %s, the player failed: %v", what, e.err)
			}
		}
		left := time.Until(deadline)
		if left <= 0 {
			t.Fatalf("no %s within %v; events: %s", what, timeout, describe(r.since(i)))
		}
		select {
		case <-r.signal:
		case <-time.After(min(left, 50*time.Millisecond)):
		}
	}
}

func describe(events []event) string {
	var b strings.Builder
	for _, e := range events {
		switch e.kind {
		case "frame":
			fmt.Fprintf(&b, " frame%d@%v", e.number, e.at.Round(time.Millisecond))
		case "failed":
			fmt.Fprintf(&b, " failed(%v)", e.err)
		default:
			b.WriteString(" " + e.kind)
		}
	}
	return b.String()
}

// waitReleased waits until every pipeline of v is released.
func waitReleased(t *testing.T, v *Video) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for v.Players() != 0 {
		if time.Now().After(deadline) {
			t.Fatalf("%d players still hold a pipeline", v.Players())
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// TestGStreamerStructLayouts checks the Go mirrors of GLib's and GStreamer's structures against their headers (SPEC §8.1
// rule 3), and the offsets of the fields that are read without a function against the library itself.
func TestGStreamerStructLayouts(t *testing.T) {
	layouttest.AssertLayout(t, "GValue", 24, map[string]uintptr{"gType": 0, "data": 8}, gValue{})
	layouttest.AssertLayout(t, "GError", 16, map[string]uintptr{"domain": 0, "code": 4, "message": 8}, gError{})
	layouttest.AssertLayout(t, "GstMapInfo", 104, map[string]uintptr{"memory": 0, "flags": 8, "data": 16, "size": 24,
		"maxsize": 32, "userData": 40}, mapInfo{})

	v := newTestVideo(t)
	l := v.lib
	for _, tt := range []struct {
		typ  uint32
		name string
	}{
		{messageEOS, "eos"}, {messageError, "error"}, {messageTag, "tag"}, {messageBuffering, "buffering"},
		{messageClockLost, "clock-lost"}, {messageElement, "element"}, {messageAsyncDone, "async-done"},
	} {
		if got := dl.GoString(l.messageTypeGetName(tt.typ)); got != tt.name {
			t.Errorf("the message type %#x is %q, want %q", tt.typ, got, tt.name)
		}
	}
	src := l.makeElement("fakesink")
	if src == 0 {
		t.Fatal("no fakesink")
	}
	defer l.objectUnref(src)
	msg := l.messageNewEOS(src)
	if got := messageType(msg); got != messageEOS {
		t.Errorf("the type read at offset %d of an EOS message is %#x, want %#x", messageTypeOffset, got, messageEOS)
	}
	if got := messageSrc(msg); got != src {
		t.Errorf("the source read at offset %d of a message is %#x, want %#x", messageSrcOffset, got, src)
	}
	l.miniObjectUnref(msg)
	buf := l.bufferNew()
	if got := bufferPTS(buf); got != clockTimeNone {
		t.Errorf("the PTS read at offset %d of a new buffer is %#x, want GST_CLOCK_TIME_NONE", bufferPTSOffset, got)
	}
	if pool := *(*uintptr)(dl.Pointer(buf + bufferPTSOffset - 8)); pool != 0 {
		t.Errorf("the pool before the PTS of a new buffer is %#x, want NULL", pool)
	}
	var info mapInfo
	if l.bufferMap(buf, unsafe.Pointer(&info), mapRead) != 0 {
		if info.size != 0 {
			t.Errorf("an empty buffer maps %d bytes", info.size)
		}
		l.bufferUnmap(buf, unsafe.Pointer(&info))
	}
	l.miniObjectUnref(buf)
}

// TestGStreamerPlaysAVideo plays each test video (-run PlaysAVideo): the size and the length, the first frame before Play,
// the numbers of the frames rise with the clock and none is far from its time, a seek lands on its frame, the end, and the
// loop that starts again without an end.
func TestGStreamerPlaysAVideo(t *testing.T) {
	v := newTestVideo(t)
	// The MPEG-2 video (step 84.6, for SPEC §34.3's table) needs a decoder that a system may not have: mpeg2dec (ugly) or
	// avdec_mpeg2video (libav).
	for _, vid := range append(slices.Clone(videotest.Videos), videotest.MPEG2) {
		t.Run(vid.Name, func(t *testing.T) {
			rec := newRecorder()
			p, err := v.Open(platform.VideoSource{Kind: platform.VideoSourceFile, URI: videotest.Path(vid.Name)}, rec)
			if err != nil {
				t.Fatalf("Open: %v", err)
			}
			defer func() {
				p.Close()
				waitReleased(t, v)
			}()
			ready := rec.waitFor(t, 0, "ready", 30*time.Second, func(e event) bool { return e.kind == "ready" || e.kind == "failed" })
			if appErr, ok := errors.FromError(ready.err); ok && vid == videotest.MPEG2 && appErr.Tag == platform.TagVideoUnsupported {
				t.Skipf("no MPEG-2 decoder: %v", appErr.Metadata["install"])
			} else if ready.kind == "failed" {
				t.Fatalf("the player failed: %v", ready.err)
			}
			if ready.info.Width != vid.Width || ready.info.Height != vid.Height {
				t.Errorf("the size is %dx%d, want %dx%d", ready.info.Width, ready.info.Height, vid.Width, vid.Height)
			}
			if d := ready.info.Duration - videotest.Duration; d < -50*time.Millisecond || d > 50*time.Millisecond {
				t.Errorf("the duration is %v, want about %v", ready.info.Duration, videotest.Duration)
			}
			first := rec.waitFor(t, 0, "the first frame", 10*time.Second, func(e event) bool { return e.kind == "frame" })
			if first.number != 0 {
				t.Errorf("the first frame shows %d, want 0", first.number)
			}

			// Playing: the numbers rise, each frame shows the number of its time, and the times follow the clock.
			mark := rec.count()
			p.Play()
			rec.waitFor(t, mark, "a frame past 0.8 s", 10*time.Second, func(e event) bool {
				return e.kind == "frame" && e.at >= 800*time.Millisecond
			})
			p.Pause()
			var frames []event
			for _, e := range rec.since(mark) {
				if e.kind == "frame" {
					frames = append(frames, e)
				}
			}
			// The appsink drops a frame that is late: a busy machine (the whole suite under the race detector) decodes
			// the 1080p videos at about half their rate, so they need fewer.
			minFrames := 12
			if vid.Width > 640 {
				minFrames = 6
			}
			if len(frames) < minFrames {
				t.Errorf("only %d frames in 0.8 s of playback, want at least %d: %s", len(frames), minFrames, describe(frames))
			}
			var wallZero time.Time
			for i, f := range frames {
				if f.number < 0 {
					t.Errorf("frame %d shows no number", i)
					continue
				}
				if want := float64(f.at) * videotest.FPS / float64(time.Second); math.Abs(float64(f.number)-want) > 0.5 {
					t.Errorf("the frame of %v shows %d, want %.0f", f.at, f.number, want)
				}
				if i > 0 && f.number <= frames[i-1].number {
					t.Errorf("frame %d shows %d after %d", i, f.number, frames[i-1].number)
				}
				if wallZero.IsZero() {
					wallZero = f.wall.Add(-f.at)
					continue
				}
				if late := f.wall.Sub(wallZero) - f.at; late < -150*time.Millisecond || late > 400*time.Millisecond {
					t.Errorf("the frame of %v came %v from its time", f.at, late)
				}
			}

			// A seek while paused lands on its frame: the middle of the frames 30, 45 and 12, once the frame of the pause came.
			time.Sleep(300 * time.Millisecond)
			for _, n := range []int{30, 45, 12} {
				at := (time.Duration(n)*time.Second + time.Second/2) / videotest.FPS
				mark = rec.count()
				p.SeekTo(at)
				want := videotest.FrameAt(at)
				f := rec.waitFor(t, mark, fmt.Sprintf("the frame of the seek to %v", at), 10*time.Second, func(e event) bool {
					return e.kind == "frame"
				})
				// The MPEG-2 file's second key frame is frame 32 (mpeg2video's GOP), and its decoding times are a frame early
				// (an edit list): qtdemux starts a seek to frame 30 at that key frame, so the decoder never gives 30 and 31.
				keyFrameOfMPEG2 := vid == videotest.MPEG2 && n == 30 && f.number == 32
				if f.number != want && !keyFrameOfMPEG2 {
					t.Errorf("the seek to %v shows %d, want %d; events: %s", at, f.number, want, describe(rec.since(mark)))
				}
				if p.Position() != at {
					t.Errorf("the position after the seek to %v is %v", at, p.Position())
				}
			}

			// The end.
			mark = rec.count()
			p.SeekTo(1800 * time.Millisecond)
			p.Play()
			rec.waitFor(t, mark, "the end", 10*time.Second, func(e event) bool { return e.kind == "ended" })
			last := -1
			for _, e := range rec.since(mark) {
				if e.kind == "frame" {
					last = e.number
				}
			}
			if last != videotest.Frames-1 {
				t.Errorf("the last frame before the end shows %d, want %d", last, videotest.Frames-1)
			}
			if p.Position() != ready.info.Duration {
				t.Errorf("the position at the end is %v, want %v", p.Position(), ready.info.Duration)
			}

			// The loop: past the end the frames start again, and no end is said.
			mark = rec.count()
			p.SetLooping(true)
			p.SeekTo(1700 * time.Millisecond)
			p.Play()
			rec.waitFor(t, mark, "a frame of the second time round", 10*time.Second, func(e event) bool {
				return e.kind == "frame" && e.number >= 0 && e.number < 10
			})
			p.Pause()
			for _, e := range rec.since(mark) {
				if e.kind == "ended" {
					t.Error("a looping video said that it ended")
				}
			}
		})
	}
}

// TestGStreamerPlaysAVideoAtTwiceTheSpeed: the frames' times run twice as fast as the clock.
func TestGStreamerPlaysAVideoAtTwiceTheSpeed(t *testing.T) {
	v := newTestVideo(t)
	rec := newRecorder()
	p, err := v.Open(platform.VideoSource{Kind: platform.VideoSourceFile, URI: videotest.Path(videotest.Videos[0].Name)}, rec)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer func() {
		p.Close()
		waitReleased(t, v)
	}()
	rec.waitFor(t, 0, "ready", 30*time.Second, func(e event) bool { return e.kind == "ready" })
	mark := rec.count()
	p.Play()
	p.SetSpeed(2)
	rec.waitFor(t, mark, "a frame past 1.5 s", 10*time.Second, func(e event) bool { return e.kind == "frame" && e.at >= 1500*time.Millisecond })
	var frames []event
	for _, e := range rec.since(mark) {
		if e.kind == "frame" && e.at >= 300*time.Millisecond {
			frames = append(frames, e)
		}
	}
	if len(frames) < 2 {
		t.Fatalf("too few frames: %s", describe(frames))
	}
	first, last := frames[0], frames[len(frames)-1]
	video, wall := last.at-first.at, last.wall.Sub(first.wall)
	if ratio := float64(video) / float64(wall); ratio < 1.6 || ratio > 2.5 {
		t.Errorf("%v of video took %v: a speed of %.2f, want 2", video, wall, ratio)
	}
}

// TestGStreamerPlaysAVideoFromAnAsset: an asset's bytes play from a temporary file, which is removed when the player closes.
func TestGStreamerPlaysAVideoFromAnAsset(t *testing.T) {
	v := newTestVideo(t)
	data, err := videotest.Files.ReadFile(videotest.Videos[1].Name)
	if err != nil {
		t.Fatal(err)
	}
	rec := newRecorder()
	p, err := v.Open(platform.VideoSource{Kind: platform.VideoSourceAsset, URI: "videos/" + videotest.Videos[1].Name, Data: data}, rec)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	tmp := p.(*player).tmpFile
	if !strings.HasSuffix(tmp, ".webm") {
		t.Errorf("the temporary file %q does not keep the asset's extension", tmp)
	}
	rec.waitFor(t, 0, "the first frame", 30*time.Second, func(e event) bool { return e.kind == "frame" && e.number == 0 })
	p.Close()
	waitReleased(t, v)
	if _, err := os.Stat(tmp); !os.IsNotExist(err) {
		t.Errorf("the temporary file %s is still there (%v)", tmp, err)
	}
}

// TestGStreamerPlaysAVideoFromAURLWithItsHeaders: a URL plays, and its request has the source's headers.
func TestGStreamerPlaysAVideoFromAURLWithItsHeaders(t *testing.T) {
	v := newTestVideo(t)
	if !v.lib.hasFactory("souphttpsrc") {
		t.Skip("GStreamer has no souphttpsrc")
	}
	data, err := videotest.Files.ReadFile(videotest.Videos[0].Name)
	if err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	var seen []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		seen = append(seen, r.Header.Get("X-Glutter-Test")+"|"+r.Header.Get("User-Agent"))
		mu.Unlock()
		http.ServeContent(w, r, "video.mp4", time.Time{}, strings.NewReader(string(data)))
	}))
	defer srv.Close()
	rec := newRecorder()
	p, err := v.Open(platform.VideoSource{Kind: platform.VideoSourceNetwork, URI: srv.URL + "/video.mp4",
		HTTPHeaders: map[string]string{"X-Glutter-Test": "yes", "User-Agent": "glutter-test"}}, rec)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	rec.waitFor(t, 0, "the first frame", 30*time.Second, func(e event) bool { return e.kind == "frame" && e.number == 0 })
	p.Close()
	waitReleased(t, v)
	if handleCount() != 0 {
		t.Errorf("%d players are still in the table of the callbacks", handleCount())
	}
	mu.Lock()
	defer mu.Unlock()
	if len(seen) == 0 {
		t.Fatal("the server got no request")
	}
	for _, s := range seen {
		if s != "yes|glutter-test" {
			t.Errorf("a request had the headers %q, want the test's header and user agent", s)
		}
	}
}

// TestGStreamerVideoErrors checks the route and the metadata of each error of the player.
func TestGStreamerVideoErrors(t *testing.T) {
	v := newTestVideo(t)
	dir := t.TempDir()
	for _, tt := range []struct {
		name  string
		src   platform.VideoSource
		async bool
		route string
		key   string
		value string
	}{
		{"no kind", platform.VideoSource{URI: "x"}, false, "Video.Open.VideoOpenFailed", "reason", "no source"},
		{"a relative path", platform.VideoSource{Kind: platform.VideoSourceFile, URI: "a/b.mp4"}, false,
			"Video.Open.VideoOpenFailed", "reason", "relative path"},
		{"a file that is not there", platform.VideoSource{Kind: platform.VideoSourceFile, URI: filepath.Join(dir, "none.mp4")}, false,
			"Video.Open.VideoOpenFailed", "reason", "the file cannot be read"},
		{"data that is no video", platform.VideoSource{Kind: platform.VideoSourceAsset, URI: "notes.mp4",
			Data: []byte(strings.Repeat("these are not the frames of a video\n", 200))}, true,
			"player.run->player.onMessage->player.busError.VideoOpenFailed", "platform", "linux"},
		{"a URL that does not answer", platform.VideoSource{Kind: platform.VideoSourceNetwork, URI: "http://127.0.0.1:9/none.mp4"}, true,
			"player.run->player.onMessage->player.busError.VideoOpenFailed", "source", "http://127.0.0.1:9/none.mp4"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			rec := newRecorder()
			p, err := v.Open(tt.src, rec)
			if tt.async {
				if err != nil {
					t.Fatalf("Open: %v", err)
				}
				e := rec.waitFor(t, 0, "failed", 30*time.Second, func(e event) bool { return e.kind == "failed" })
				err = e.err
				p.Close()
				waitReleased(t, v)
			} else if err == nil {
				p.Close()
				t.Fatal("Open did not fail")
			}
			appErr, ok := errors.FromError(err)
			if !ok {
				t.Fatalf("expected *errors.Error, got %T", err)
			}
			if !appErr.HasRoute(tt.route) {
				t.Errorf("unexpected failure path: %s", appErr.Route())
			}
			if got := fmt.Sprint(appErr.Metadata[tt.key]); got != tt.value {
				t.Errorf("the metadata %s is %q, want %q (%v)", tt.key, got, tt.value, appErr.Metadata)
			}
		})
	}
}

// TestGStreamerVideoWithoutTheLibrary: a GStreamer that cannot be loaded is VideoUnsupported, with what to install.
func TestGStreamerVideoWithoutTheLibrary(t *testing.T) {
	t.Setenv(LibraryEnv, filepath.Join(t.TempDir(), "libgstreamer-1.0.so.0"))
	v := New()
	_, err := v.Open(platform.VideoSource{Kind: platform.VideoSourceFile, URI: videotest.Path(videotest.Videos[0].Name)}, newRecorder())
	appErr, ok := errors.FromError(err)
	if !ok {
		t.Fatalf("expected *errors.Error, got %T (%v)", err, err)
	}
	if !appErr.HasRoute("loadLibrary.VideoUnsupported") || !strings.HasPrefix(appErr.Route(), "Video.Open->") {
		t.Errorf("unexpected failure path: %s", appErr.Route())
	}
	if install, _ := appErr.Metadata["install"].(string); !strings.Contains(install, "dnf install gstreamer1") ||
		!strings.Contains(install, "apt install") {
		t.Errorf("the metadata install is %q", install)
	}
}

// hiddenCodecEnv names the video that TestGStreamerVideoWithoutTheCodecChild opens; empty in a normal run.
const hiddenCodecEnv = "GLUTTER_GST_HIDDEN_CODEC_CHILD"

// TestGStreamerVideoWithoutTheCodecChild is the child of TestGStreamerVideoWithoutTheCodecIsUnsupported: GStreamer sees only
// the plugins that the parent left, and the child prints the tag and the metadata of the error. It does nothing in a normal run.
func TestGStreamerVideoWithoutTheCodecChild(t *testing.T) {
	name := os.Getenv(hiddenCodecEnv)
	if name == "" {
		t.Skip("run by TestGStreamerVideoWithoutTheCodecIsUnsupported")
	}
	v := newTestVideo(t)
	rec := newRecorder()
	p, err := v.Open(platform.VideoSource{Kind: platform.VideoSourceFile, URI: videotest.Path(name)}, rec)
	if err == nil {
		e := rec.waitFor(t, 0, "failed", 30*time.Second, func(e event) bool { return e.kind == "failed" })
		err = e.err
		p.Close()
		waitReleased(t, v)
	}
	appErr, ok := errors.FromError(err)
	if !ok {
		t.Fatalf("expected *errors.Error, got %T", err)
	}
	fmt.Printf("TAG %s\nROUTE %s\nCODEC %v\nINSTALL %v\n", appErr.Tag, appErr.Route(), appErr.Metadata["codec"], appErr.Metadata["install"])
}

// TestGStreamerVideoWithoutTheCodecIsUnsupported runs a child whose GStreamer has playbin but none of the decoders (only the
// plugins listed below, through GST_PLUGIN_SYSTEM_PATH_1_0 and a registry of its own): each test video of 320x240 is
// VideoUnsupported, its codec named and the packages to install given.
func TestGStreamerVideoWithoutTheCodecIsUnsupported(t *testing.T) {
	newTestVideo(t)
	var plugins string
	for _, dir := range []string{"/usr/lib64/gstreamer-1.0", "/usr/lib/x86_64-linux-gnu/gstreamer-1.0", "/usr/lib/aarch64-linux-gnu/gstreamer-1.0", "/usr/lib/gstreamer-1.0"} {
		if _, err := os.Stat(filepath.Join(dir, "libgstplayback.so")); err == nil {
			plugins = dir
			break
		}
	}
	if plugins == "" {
		t.Skip("the directory of GStreamer's plugins was not found")
	}
	kept := t.TempDir()
	for _, name := range []string{"coreelements", "playback", "typefindfunctions", "app", "videoconvertscale", "videoconvert",
		"videoscale", "audioconvert", "audioresample", "volume", "autodetect", "isomp4", "matroska", "pbtypes"} {
		file := filepath.Join(plugins, "libgst"+name+".so")
		if _, err := os.Stat(file); err == nil {
			if err := os.Symlink(file, filepath.Join(kept, filepath.Base(file))); err != nil {
				t.Fatal(err)
			}
		}
	}
	for _, tt := range []struct{ name, codec, install string }{
		{"count-320x240-h264.mp4", "H.264", "openh264"},
		{"count-320x240-vp9.webm", "VP9", "plugins-good"},
		{"count-320x240-av1.webm", "AV1", "plugins-bad"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			cmd := exec.Command(os.Args[0], "-test.run", "^TestGStreamerVideoWithoutTheCodecChild$", "-test.count=1", "-test.v")
			cmd.Env = append(os.Environ(), hiddenCodecEnv+"="+tt.name, "GST_PLUGIN_SYSTEM_PATH_1_0="+kept, "GST_PLUGIN_PATH_1_0=",
				"GST_REGISTRY="+filepath.Join(t.TempDir(), "registry.bin"))
			out, err := cmd.CombinedOutput()
			if err != nil {
				t.Fatalf("the child failed: %v\n%s", err, out)
			}
			s := string(out)
			if !strings.Contains(s, "TAG VideoUnsupported\n") {
				t.Fatalf("the error is not VideoUnsupported:\n%s", s)
			}
			if !strings.Contains(s, "ROUTE player.run->player.onMessage->player.busError.VideoUnsupported") {
				t.Errorf("unexpected failure path:\n%s", s)
			}
			codec, install := "", ""
			for _, line := range strings.Split(s, "\n") {
				if c, ok := strings.CutPrefix(line, "CODEC "); ok {
					codec = c
				}
				if i, ok := strings.CutPrefix(line, "INSTALL "); ok {
					install = i
				}
			}
			if !strings.Contains(codec, tt.codec) {
				t.Errorf("the codec is %q, want one that names %s", codec, tt.codec)
			}
			if !strings.Contains(install, tt.install) || !strings.Contains(install, "dnf install") || !strings.Contains(install, "apt install") {
				t.Errorf("the install is %q, want the dnf and apt packages with %s", install, tt.install)
			}
		})
	}
}

// TestGStreamerVideoPlayersAreReleased: players that are closed at once, while they open, release their pipelines and say
// nothing after Close.
func TestGStreamerVideoPlayersAreReleased(t *testing.T) {
	v := newTestVideo(t)
	var recs []*recorder
	var counts []int
	for range 8 {
		rec := newRecorder()
		p, err := v.Open(platform.VideoSource{Kind: platform.VideoSourceFile, URI: videotest.Path(videotest.Videos[0].Name)}, rec)
		if err != nil {
			t.Fatalf("Open: %v", err)
		}
		p.Play()
		p.Close()
		recs = append(recs, rec)
		counts = append(counts, rec.count())
	}
	waitReleased(t, v)
	time.Sleep(100 * time.Millisecond)
	for i, rec := range recs {
		if n := rec.count(); n != counts[i] {
			t.Errorf("player %d said %d things after Close: %s", i, n-counts[i], describe(rec.since(counts[i])))
		}
	}
}
