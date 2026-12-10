// Command video plays a video with package video, Flutter's video_player: the video is an asset of the app, played by the
// platform's own player, with a progress bar that seeks when it is tapped or dragged, a button that plays and pauses, and one
// that goes back to the start. Its videos in assets/ are the test videos of the toolkit, two seconds that count their frames in
// H.264, VP9 and AV1, at 320x240 and 1920x1080, made by go generate ./examples/video (which needs ffmpeg); the buttons at the
// top choose one. It uses package material, imported as m, and package video.
//
// Run it with:
//
//	go run ./examples/video                                  # Linux
//	go run ./cmd/glutter-web serve ./examples/video          # the web
//	go run ./cmd/glutter-android run ./examples/video        # Android
//	go run ./cmd/glutter-windows run ./examples/video        # Windows, or Wine
//
// The players (SPEC §34.3): GStreamer on Linux, which needs the plugin of the codec (dnf install gstreamer1-plugins-good
// gstreamer1-plugin-openh264, or apt install gstreamer1.0-plugins-good gstreamer1.0-libav); the browser's <video> element on
// the web; MediaPlayer on Android; Media Foundation on Windows. A codec that the platform cannot play shows the error and what
// to install.
//
// Environment: GLUTTER_VIDEO=<the file name of an asset> starts with that video (count-1920x1080-vp9.webm and the like; the
// measurements of docs/PERFORMANCE.md use it), GLUTTER_BACKEND=x11|wayland (Linux), GLUTTER_SCREENSHOT=<file.png>,
// GLUTTER_SCREENSHOT_AFTER=<duration>.
package main

import (
	"context"
	"embed"
	"fmt"
	"log"
	"os"
	"time"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/glutter/foundation"
	m "github.com/rm4n0s/glutter/material"
	"github.com/rm4n0s/glutter/video"
)

// assets are the videos of the app.
//
//go:embed assets
var assets embed.FS

// codec is one of the codecs of the videos.
type codec int

const (
	codecH264 codec = iota
	codecVP9
	codecAV1
)

// resolution is one of the sizes of the videos.
type resolution int

const (
	resolutionSmall resolution = iota
	resolutionHD
)

// videoAsset is the key of the asset of the video of a codec and a size.
func videoAsset(c codec, r resolution) string {
	size := "320x240"
	if r == resolutionHD {
		size = "1920x1080"
	}
	switch c {
	case codecVP9:
		return "assets/count-" + size + "-vp9.webm"
	case codecAV1:
		return "assets/count-" + size + "-av1.webm"
	default:
		return "assets/count-" + size + "-h264.mp4"
	}
}

// startVideo is the codec and the size of the video that GLUTTER_VIDEO names (the file name of one of the assets), or of the
// small H.264 video.
func startVideo(getenv func(string) string) (codec, resolution) {
	name := getenv("GLUTTER_VIDEO")
	for _, c := range []codec{codecH264, codecVP9, codecAV1} {
		for _, r := range []resolution{resolutionSmall, resolutionHD} {
			if "assets/"+name == videoAsset(c, r) {
				return c, r
			}
		}
	}
	return codecH264, resolutionSmall
}

func main() {
	err := m.RunApp(NewVideoApp(), m.RunAppOpts{
		AppID:  "dev.glutter.video",
		Assets: assets,
		Window: m.WindowConfig{Title: "Video", Size: m.Size{Width: 640, Height: 640}},
	})
	if err != nil {
		log.Fatal(err)
	}
}

// VideoApp is the Material app around the page.
type VideoApp struct{ m.StatelessWidget }

// NewVideoApp creates the app.
func NewVideoApp() *VideoApp { return &VideoApp{} }

// Build builds the app.
func (a *VideoApp) Build(m.BuildContext) m.Widget {
	return m.NewMaterialApp(m.MaterialAppOpts{
		Title:                      "Video",
		Theme:                      m.NewThemeData(m.ThemeDataOpts{ColorSchemeSeed: m.Some(m.Colors.DeepPurple.Primary)}),
		DebugShowCheckedModeBanner: m.Some(false),
		Home:                       NewVideoPage(),
	})
}

// VideoPage chooses a video and plays it.
type VideoPage struct{ m.StatefulWidget }

// NewVideoPage creates the page, which starts with the small H.264 video, or the one that GLUTTER_VIDEO names.
func NewVideoPage(opts ...m.WidgetOpts) *VideoPage {
	return &VideoPage{StatefulWidget: m.NewStatefulWidgetBase(opts...)}
}

// CreateState creates the state.
func (p *VideoPage) CreateState() m.State {
	c, r := startVideo(os.Getenv)
	return &pageState{codec: c, resolution: r}
}

type pageState struct {
	m.StateOf[*VideoPage]
	codec      codec
	resolution resolution
}

func (s *pageState) Build(bc m.BuildContext) m.Widget {
	asset := videoAsset(s.codec, s.resolution)
	codecs := m.NewSegmentedButton([]m.ButtonSegment[codec]{
		{Value: codecH264, Label: m.NewText("H.264")},
		{Value: codecVP9, Label: m.NewText("VP9")},
		{Value: codecAV1, Label: m.NewText("AV1")},
	}, []codec{s.codec}, func(selected []codec) {
		if len(selected) > 0 {
			s.SetState(func() { s.codec = selected[0] })
		}
	})
	sizes := m.NewSegmentedButton([]m.ButtonSegment[resolution]{
		{Value: resolutionSmall, Label: m.NewText("320x240")},
		{Value: resolutionHD, Label: m.NewText("1080p")},
	}, []resolution{s.resolution}, func(selected []resolution) {
		if len(selected) > 0 {
			s.SetState(func() { s.resolution = selected[0] })
		}
	})
	return m.NewScaffold(m.ScaffoldOpts{
		AppBar: m.NewAppBar(m.AppBarOpts{Title: m.NewText("Video")}),
		Body: m.NewColumn([]m.Widget{
			m.NewPadding(m.NewEdgeInsetsAll(16), m.NewWrap([]m.Widget{codecs, sizes}, m.WrapOpts{
				Spacing: 16, RunSpacing: 8, Alignment: m.WrapAlignmentCenter,
			})),
			// The key makes a new view, with a new controller, for each video.
			m.NewExpanded(m.NewCenter(NewVideoView(asset, m.WidgetOpts{Key: m.NewValueKey(asset)}))),
		}),
	})
}

// VideoView plays one video.
type VideoView struct {
	m.StatefulWidget
	asset string
}

// NewVideoView creates the view of the video that the asset key names.
func NewVideoView(asset string, opts ...m.WidgetOpts) *VideoView {
	return &VideoView{StatefulWidget: m.NewStatefulWidgetBase(opts...), asset: asset}
}

// CreateState creates the state.
func (v *VideoView) CreateState() m.State { return &videoState{} }

type videoState struct {
	m.StateOf[*VideoView]
	controller *video.VideoPlayerController
	listener   foundation.ListenerHandle
	failure    string
}

func (s *videoState) InitState() {
	s.controller = video.NewVideoPlayerControllerAsset(s.Widget().asset)
	s.listener = s.controller.AddListener(func() { s.SetState(nil) })
	done := s.controller.Initialize(s.Context())
	s.GoErr(func(ctx context.Context) error {
		select {
		case err := <-done:
			return err
		case <-ctx.Done():
			return nil
		}
	}, func(err error) {
		if err != nil {
			msg := err.Error()
			if appErr, ok := errors.FromError(err); ok && appErr.Tag == video.TagVideoUnsupported {
				msg = fmt.Sprintf("%s (%v). Install: %v", appErr.Message, appErr.Metadata["codec"], appErr.Metadata["install"])
			}
			s.SetState(func() { s.failure = msg })
			return
		}
		s.controller.SetLooping(true)
		s.controller.Play()
	})
}

func (s *videoState) Dispose() {
	s.controller.RemoveListener(s.listener)
	s.controller.Dispose()
}

// toggle plays a paused video and pauses a playing one.
func (s *videoState) toggle() {
	if s.controller.Value().IsPlaying {
		s.controller.Pause()
	} else {
		s.controller.Play()
	}
}

// restart goes back to the start of the video.
func (s *videoState) restart() { s.controller.SeekTo(0) }

// clock writes a time as seconds with one decimal.
func clock(d time.Duration) string { return fmt.Sprintf("%.1f s", d.Seconds()) }

func (s *videoState) Build(bc m.BuildContext) m.Widget {
	v := s.controller.Value()
	switch {
	case s.failure != "":
		return m.NewPadding(m.NewEdgeInsetsAll(24), m.NewText(s.failure, m.TextOpts{TextAlign: m.TextAlignCenter}))
	case !v.IsInitialized:
		return m.NewCircularProgressIndicator()
	}
	icon := m.Icons.PlayArrow()
	if v.IsPlaying {
		icon = m.Icons.Pause()
	}
	return m.NewConstrainedBox(m.NewBoxConstraints(m.BoxConstraintsOpts{MaxWidth: m.Some(480.0)}), m.NewPadding(m.NewEdgeInsetsSymmetric(24, 0), m.NewColumn([]m.Widget{
		m.NewFlexible(m.NewAspectRatio(v.AspectRatio(), video.NewVideoPlayer(s.controller))),
		video.NewVideoProgressIndicator(s.controller, true, video.VideoProgressIndicatorOpts{
			Padding: m.Some(m.NewEdgeInsetsSymmetric(0, 12)),
		}),
		m.NewRow([]m.Widget{
			m.NewIconButton(s.restart, m.NewIcon(m.Icons.SkipPrevious()), m.IconButtonOpts{Tooltip: "Back to the start"}),
			m.NewIconButton(s.toggle, m.NewIcon(icon), m.IconButtonOpts{Tooltip: "Play or pause"}),
			m.NewSizedBox(nil, m.SizedBoxOpts{Width: m.Some(16.0)}),
			m.NewText(clock(v.Position) + " / " + clock(v.Duration)),
		}, m.RowOpts{MainAxisAlignment: m.MainAxisAlignmentCenter}),
	}, m.ColumnOpts{MainAxisSize: m.MainAxisSizeMin})))
}
