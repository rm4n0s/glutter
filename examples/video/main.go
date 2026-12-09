// Command video plays a video with package video, Flutter's video_player: the video is an asset of the app, played by the
// platform's own player (GStreamer on the Linux desktop), with a progress bar that seeks when it is tapped or dragged, and a
// button that plays and pauses. Its videos in assets/ are the test videos of the toolkit, two seconds that count their frames,
// made by go generate ./examples/video (which needs ffmpeg). It uses package material, imported as m, and package video.
//
// Run it with: go run ./examples/video
//
// On Linux the video needs GStreamer with the plugin of its codec (dnf install gstreamer1-plugins-good
// gstreamer1-plugin-openh264, or apt install gstreamer1.0-plugins-good gstreamer1.0-libav); without it the page shows the error
// and what to install.
//
// Environment: GLUTTER_BACKEND=x11|wayland (Linux), GLUTTER_SCREENSHOT=<file.png>, GLUTTER_SCREENSHOT_AFTER=<duration>.
package main

import (
	"context"
	"embed"
	"fmt"
	"log"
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

// videoAsset is the key of the video that the page plays.
const videoAsset = "assets/count-320x240-h264.mp4"

func main() {
	err := m.RunApp(NewVideoApp(), m.RunAppOpts{
		AppID:  "dev.glutter.video",
		Assets: assets,
		Window: m.WindowConfig{Title: "Video", Size: m.Size{Width: 640, Height: 560}},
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
		Home:                       NewVideoPage(videoAsset),
	})
}

// VideoPage plays one video.
type VideoPage struct {
	m.StatefulWidget
	asset string
}

// NewVideoPage creates the page of the video that the asset key names.
func NewVideoPage(asset string, opts ...m.WidgetOpts) *VideoPage {
	return &VideoPage{StatefulWidget: m.NewStatefulWidgetBase(opts...), asset: asset}
}

// CreateState creates the state.
func (p *VideoPage) CreateState() m.State { return &videoState{} }

type videoState struct {
	m.StateOf[*VideoPage]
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

// clock writes a time as seconds with one decimal.
func clock(d time.Duration) string { return fmt.Sprintf("%.1f s", d.Seconds()) }

func (s *videoState) Build(bc m.BuildContext) m.Widget {
	v := s.controller.Value()
	var body m.Widget
	switch {
	case s.failure != "":
		body = m.NewPadding(m.NewEdgeInsetsAll(24), m.NewText(s.failure, m.TextOpts{TextAlign: m.TextAlignCenter}))
	case !v.IsInitialized:
		body = m.NewCircularProgressIndicator()
	default:
		icon := m.Icons.PlayArrow()
		if v.IsPlaying {
			icon = m.Icons.Pause()
		}
		body = m.NewConstrainedBox(m.NewBoxConstraints(m.BoxConstraintsOpts{MaxWidth: m.Some(480.0)}), m.NewPadding(m.NewEdgeInsetsAll(24), m.NewColumn([]m.Widget{
			m.NewAspectRatio(v.AspectRatio(), video.NewVideoPlayer(s.controller)),
			video.NewVideoProgressIndicator(s.controller, true, video.VideoProgressIndicatorOpts{
				Padding: m.Some(m.NewEdgeInsetsSymmetric(0, 12)),
			}),
			m.NewRow([]m.Widget{
				m.NewIconButton(s.toggle, m.NewIcon(icon), m.IconButtonOpts{Tooltip: "Play or pause"}),
				m.NewSizedBox(nil, m.SizedBoxOpts{Width: m.Some(16.0)}),
				m.NewText(clock(v.Position) + " / " + clock(v.Duration)),
			}, m.RowOpts{MainAxisAlignment: m.MainAxisAlignmentCenter}),
		}, m.ColumnOpts{MainAxisSize: m.MainAxisSizeMin})))
	}
	return m.NewScaffold(m.ScaffoldOpts{
		AppBar: m.NewAppBar(m.AppBarOpts{Title: m.NewText("Video")}),
		Body:   m.NewCenter(body),
	})
}
