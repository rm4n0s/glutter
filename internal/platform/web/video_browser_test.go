//go:build glutter_browser

package web_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/glutter/internal/platform"
	"github.com/rm4n0s/glutter/internal/videotest"
	"github.com/rm4n0s/glutter/internal/webtest"
	"github.com/rm4n0s/glutter/internal/webtool"
)

// The video tests build internal/platform/web/videowebtest, which plays the test videos of internal/videotest with the web's
// player (step 84.3, SPEC §34.3, §34.5). The browsers get the setting that a user who allowed autoplay would have made (Chromium's
// autoplay policy, Firefox's media.autoplay.default), except in the test of the gesture. Their sound reaches no sound server: the
// harness starts them without the user's runtime directory.

var (
	videoOnce sync.Once
	videoDir  string
	videoErr  error
)

func videoSite(t *testing.T) string {
	t.Helper()
	videoOnce.Do(func() {
		if videoDir, videoErr = os.MkdirTemp("", "glutter-web-videotest-"); videoErr != nil {
			return
		}
		_, videoErr = webtool.Build(context.Background(), webtool.BuildOptions{
			Debug:   true,
			Package: "./internal/platform/web/videowebtest", Dir: webtest.ModuleRoot(t), OutDir: videoDir,
		})
	})
	if videoErr != nil {
		t.Fatalf("building the video test app for the web: %v", videoErr)
	}
	return videoDir
}

func cleanupVideoSite() {
	if videoDir != "" {
		_ = os.RemoveAll(videoDir) // a temporary directory: a leftover is harmless
	}
}

// videoResult mirrors what videowebtest posts.
type videoResult struct {
	Mode          string       `json:"mode"`
	FrameCallback bool         `json:"frameCallback"`
	Renderer      string       `json:"renderer"`
	Video         string       `json:"video"`
	Lines         []string     `json:"lines"`
	Tag           string       `json:"tag"`
	Error         string       `json:"error"`
	Codecs        []videoCodec `json:"codecs"`
	LeftElements  int          `json:"leftElements"`
	Errors        []videoError `json:"errors"`
	RefusedTag    string       `json:"refusedTag"`
	RefusedReason string       `json:"refusedReason"`
	MutedTag      string       `json:"mutedTag"`
	MutedFrames   int          `json:"mutedFrames"`
	MutedMs       int64        `json:"mutedMs"`
}

type videoError struct {
	Name   string `json:"name"`
	Tag    string `json:"tag"`
	Route  string `json:"route"`
	Reason string `json:"reason"`
	Codec  string `json:"codec"`
	Ready  bool   `json:"ready"`
	Frames int    `json:"frames"`
}

type videoCodec struct {
	Name       string `json:"name"`
	CanPlay    string `json:"canPlay"`
	Ready      bool   `json:"ready"`
	Width      int    `json:"width"`
	Height     int    `json:"height"`
	DurationMs int64  `json:"durationMs"`
	Frames     int    `json:"frames"`
	PositionMs int64  `json:"positionMs"`
	Tag        string `json:"tag"`
	Codec      string `json:"codec"`
	Reason     string `json:"reason"`
}

// runVideo runs a mode of videowebtest in the browser and returns what it posted. autoplay gives the browser the setting of a
// user who lets pages play sound.
func runVideo(t *testing.T, b webtest.Browser, query url.Values, autoplay bool) videoResult {
	t.Helper()
	dir := videoSite(t)
	if autoplay {
		t.Setenv(webtest.ExtraFlagsEnv, "--autoplay-policy=no-user-gesture-required")
		t.Setenv(webtest.FirefoxPrefsEnv, "media.autoplay.default=0;media.autoplay.blocking_policy=0")
	} else {
		t.Setenv(webtest.ExtraFlagsEnv, "")
		t.Setenv(webtest.FirefoxPrefsEnv, "")
	}
	srv := webtest.NewServer(dir)
	defer srv.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	res, err := webtest.Await(ctx, webtest.ShotOptions{Dir: dir, Server: srv, Browser: b, Width: 320, Height: 240, Query: query, Output: videoOutput()}, "video")
	if err != nil {
		if appErr, ok := errors.FromError(err); ok {
			t.Fatalf("Await in %s: %v\nmetadata: %v", b, err, appErr.Metadata)
		}
		t.Fatalf("Await in %s: %v", b, err)
	}
	var r videoResult
	if err := json.Unmarshal(res.Data, &r); err != nil {
		t.Fatalf("the result is not the video result: %v\n%s", err, res.Data)
	}
	return r
}

// TestBrowserPlaysAVideoOfEachCodec opens each test video, and the MPEG-2 one, in Chromium and Firefox: those of the codecs that SPEC §34.3 says the
// browser plays are ready with their size and length, show frames and play; the others fail with VideoUnsupported, whose codec is
// the MIME type of the source. A closed player leaves no element in the page.
func TestBrowserPlaysAVideoOfEachCodec(t *testing.T) {
	webtest.EachBrowser(t, func(t *testing.T, b webtest.Browser) {
		r := runVideo(t, b, url.Values{"GLUTTER_VIDEO_MODE": {"codecs"}}, true)
		for _, c := range r.Codecs {
			t.Logf("%s: canPlayType %q ready %v %dx%d %d ms, %d frames, at %d ms; %s %s %s", c.Name, c.CanPlay, c.Ready, c.Width, c.Height,
				c.DurationMs, c.Frames, c.PositionMs, c.Tag, c.Codec, c.Reason)
		}
		t.Logf("requestVideoFrameCallback: %v", r.FrameCallback)
		if r.LeftElements != 0 {
			t.Errorf("%d <video> elements are left in the page after every player was closed", r.LeftElements)
		}
		videos := append(slices.Clone(videotest.Videos), videotest.MPEG2)
		if len(r.Codecs) != len(videos) {
			t.Fatalf("%d results for %d videos: %s", len(r.Codecs), len(videos), r.Error)
		}
		for i, vid := range videos {
			c := r.Codecs[i]
			if !browserPlaysCodec(b, vid.Codec) {
				if c.Ready || c.Tag != platform.TagVideoUnsupported || !strings.HasPrefix(vid.MIME, c.Codec) || c.Codec == "" {
					t.Errorf("%s: SPEC §34.3 says %s does not play %s, so VideoUnsupported with its MIME type; got ready %v, %s %q",
						vid.Name, b, vid.Codec, c.Ready, c.Tag, c.Codec)
				}
				continue
			}
			if !c.Ready {
				t.Errorf("%s: SPEC §34.3 says %s plays %s; it failed with %s (%s)", vid.Name, b, vid.Codec, c.Tag, c.Reason)
				continue
			}
			if c.Width != vid.Width || c.Height != vid.Height {
				t.Errorf("%s: the size is %dx%d, want %dx%d", vid.Name, c.Width, c.Height, vid.Width, vid.Height)
			}
			if d := c.DurationMs - videotest.Duration.Milliseconds(); d < -60 || d > 60 {
				t.Errorf("%s: the duration is %d ms, want about %d", vid.Name, c.DurationMs, videotest.Duration.Milliseconds())
			}
			if c.Frames < 3 || c.PositionMs < 200 {
				t.Errorf("%s: in half a second of playback it gave %d frames and reached %d ms", vid.Name, c.Frames, c.PositionMs)
			}
		}
	})
}

// browserCodecs is the table of SPEC §34.3: the codecs that each browser plays (Chromium 158 and Firefox 161 of Fedora 45, step
// 84.3; neither plays MPEG-2, step 84.6).
var browserCodecs = map[webtest.Browser]map[string]bool{
	webtest.Chromium: {"h264": true, "vp9": true, "av1": true},
	webtest.Firefox:  {"h264": true, "vp9": true, "av1": true},
}

// browserPlaysCodec says whether SPEC §34.3 has the browser play the codec.
func browserPlaysCodec(b webtest.Browser, codec string) bool { return browserCodecs[b][codec] }

// webVideoTolerance is how far the frames that a page draws may be from the element's position and from the clock: the frame is
// copied at the page's next animation frame, and WebGPU reads it back a frame or two later. LagMax is 6.5: in the full browser
// run, with the other packages' browsers beside it, Firefox's WebGPU once drew a 1080p H.264 frame 5.5 frames behind in the
// first 300 ms of playback.
var webVideoTolerance = videotest.Tolerance{LagMin: -1.5, LagMax: 6.5, EarlyMs: 150, LateMs: 400, MinDistinct: 15}

// canvasVideoTolerance is the 2D canvas renderer's: it reads each frame back with getImageData and draws on the CPU, at about 18
// frames a second where step 84.3 measured it, so fewer of the video's frames are drawn.
var canvasVideoTolerance = videotest.Tolerance{LagMin: -1.5, LagMax: 5, EarlyMs: 150, LateMs: 400, MinDistinct: 8}

// firefoxHDVideoTolerance is Firefox's WebGPU with a 1080p video: headless Firefox composites in software (SWGL) and refuses the
// decoder's dma-buf frames, so each 1080p frame goes through the CPU and the page draws in bursts with gaps of 60 to 70 ms. Step
// 84.4 measured 8 to 14 of a second's frames drawn over ten runs, on main as on its branch, so fewer are asked for.
var firefoxHDVideoTolerance = videotest.Tolerance{LagMin: -1.5, LagMax: 6.5, EarlyMs: 150, LateMs: 400, MinDistinct: 6}

// TestBrowserPlaysAVideo plays each test video that the browser plays in Chromium and Firefox, with WebGPU and WebGL 2, as a
// texture layer that fills the page, and runs videotest.Script on the frames that the renderer drew (-run PlaysAVideo): the
// numbers rise with the clock and none is far from its time, a seek lands on its frame, the end shows the last frame, and the
// loop starts again. Chromium also plays one with the 2D canvas renderer, which reads the frames back as pixels. A browser
// without WebGPU (Firefox, where its build has none) skips that renderer, saying why.
func TestBrowserPlaysAVideo(t *testing.T) {
	webtest.EachBrowser(t, func(t *testing.T, b webtest.Browser) {
		renderers := []string{"webgpu", "webgl"}
		if b == webtest.Chromium {
			renderers = append(renderers, "soft")
		}
		for _, renderer := range renderers {
			t.Run(renderer, func(t *testing.T) {
				for _, vid := range videotest.Videos {
					if !browserPlaysCodec(b, vid.Codec) || renderer == "soft" && vid.Name != "count-320x240-vp9.webm" {
						continue
					}
					t.Run(vid.Name, func(t *testing.T) {
						r := runVideo(t, b, url.Values{"GLUTTER_VIDEO_MODE": {"play"}, "GLUTTER_RENDERER": {renderer},
							"GLUTTER_VIDEO_NAME": {vid.Name}}, true)
						checkPlayed(t, b, renderer, vid.Width, r)
					})
				}
			})
		}
	})
}

// checkPlayed reads the lines of a run of the mode "play"; width is the video's, or 0 when the test does not know it.
func checkPlayed(t *testing.T, b webtest.Browser, renderer string, width int, r videoResult) {
	t.Helper()
	if r.Tag != "" {
		if renderer == "webgpu" && b != webtest.Chromium && strings.Contains(r.Tag, "WebGPU") {
			t.Skipf("%s has no WebGPU in this environment (%s: %s)", b, r.Tag, r.Error)
		}
		t.Fatalf("the run ended with %s: %s\n%s", r.Tag, r.Error, strings.Join(r.Lines, "\n"))
	}
	tol := webVideoTolerance
	switch {
	case renderer == "soft":
		tol = canvasVideoTolerance
	case renderer == "webgpu" && b == webtest.Firefox && width > 640:
		tol = firefoxHDVideoTolerance
	}
	for _, p := range videotest.Problems(r.Lines, tol) {
		t.Error(p)
	}
	if t.Failed() || os.Getenv("GLUTTER_VIDEO_DEBUG") != "" {
		t.Logf("the app's lines:\n%s", strings.Join(r.Lines, "\n"))
	}
}

// TestBrowserPlaysAVideoAfterAGesture: in a browser with its default autoplay rule, a play with sound before any gesture of the
// user fails with VideoPlaybackFailed and the reason, and a video with the volume 0 plays.
func TestBrowserPlaysAVideoAfterAGesture(t *testing.T) {
	webtest.EachBrowser(t, func(t *testing.T, b webtest.Browser) {
		r := runVideo(t, b, url.Values{"GLUTTER_VIDEO_MODE": {"gesture"}}, false)
		t.Logf("%+v", r)
		if r.RefusedTag != platform.TagVideoPlaybackFailed || !strings.Contains(r.RefusedReason, "gesture") {
			t.Errorf("the play with sound gave %s (%q), want VideoPlaybackFailed with the reason of the gesture", r.RefusedTag, r.RefusedReason)
		}
		if r.MutedTag != "" || r.MutedFrames < 5 || r.MutedMs < 300 {
			t.Errorf("the muted video gave the error %q, %d frames and reached %d ms in 0.6 s", r.MutedTag, r.MutedFrames, r.MutedMs)
		}
	})
}

// TestBrowserPlaysAVideoOfAnotherOrigin: a source that fails gives its error with its route (bytes that are no video, a file, a
// URL that is not there), a video of another origin plays only when its server allows it (CORS), and one that it allows is
// drawn by WebGL 2 from the element as an asset is.
func TestBrowserPlaysAVideoOfAnotherOrigin(t *testing.T) {
	data, err := videotest.Files.ReadFile("count-320x240-vp9.webm")
	if err != nil {
		t.Fatal(err)
	}
	serve := func(cors bool) *httptest.Server {
		return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if cors {
				w.Header().Set("Access-Control-Allow-Origin", "*")
			}
			w.Header().Set("Content-Type", "video/webm")
			http.ServeContent(w, r, "count.webm", time.Time{}, bytes.NewReader(data))
		}))
	}
	withCORS, without := serve(true), serve(false)
	defer withCORS.Close()
	defer without.Close()
	webtest.EachBrowser(t, func(t *testing.T, b webtest.Browser) {
		r := runVideo(t, b, url.Values{"GLUTTER_VIDEO_MODE": {"errors"}, "GLUTTER_VIDEO_CORS": {withCORS.URL + "/count.webm"},
			"GLUTTER_VIDEO_NO_CORS": {without.URL + "/count.webm"}}, true)
		want := map[string]struct{ tag, route string }{
			"no video":                  {platform.TagVideoUnsupported, "videoPlayer.onEvent->videoPlayer.onError.VideoUnsupported"},
			"file":                      {platform.TagVideoOpenFailed, "Video.Open.VideoOpenFailed"},
			"missing":                   {platform.TagVideoOpenFailed, "videoPlayer.onEvent->videoPlayer.onError.VideoOpenFailed"},
			"other origin without CORS": {platform.TagVideoOpenFailed, "videoPlayer.onEvent->videoPlayer.onError.VideoOpenFailed"},
			"other origin with CORS":    {},
		}
		if len(r.Errors) != len(want) {
			t.Fatalf("%d results, want %d: %+v", len(r.Errors), len(want), r.Errors)
		}
		for _, e := range r.Errors {
			t.Logf("%+v", e)
			w := want[e.Name]
			switch {
			case e.Name == "other origin with CORS":
				if !e.Ready || e.Tag != "" || e.Frames < 3 {
					t.Errorf("%s: ready %v, %d frames, %s %s: a server that allows the page plays", e.Name, e.Ready, e.Frames, e.Tag, e.Reason)
				}
			case e.Ready:
				t.Errorf("%s: it opened, want an error", e.Name)
			case w.tag != "" && e.Tag != w.tag:
				t.Errorf("%s: the tag is %s, want %s", e.Name, e.Tag, w.tag)
			case !strings.Contains(e.Route, w.route):
				t.Errorf("%s: the route is %s, want ...%s...", e.Name, e.Route, w.route)
			}
		}
		if b == webtest.Chromium || b == webtest.Firefox {
			p := runVideo(t, b, url.Values{"GLUTTER_VIDEO_MODE": {"play"}, "GLUTTER_RENDERER": {"webgl"},
				"GLUTTER_VIDEO_URL": {withCORS.URL + "/count.webm"}}, true)
			checkPlayed(t, b, "webgl", 0, p)
		}
	})
}

// videoOutput is where the browser's output goes: the test's own output under GLUTTER_VIDEO_DEBUG, nowhere otherwise.
func videoOutput() io.Writer {
	if os.Getenv("GLUTTER_VIDEO_DEBUG") != "" {
		return os.Stderr
	}
	return nil
}
