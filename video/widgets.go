package video

import (
	"time"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/glutter/animation"
	"github.com/rm4n0s/glutter/foundation"
	"github.com/rm4n0s/glutter/gestures"
	"github.com/rm4n0s/glutter/internal/opts"
	"github.com/rm4n0s/glutter/material"
	"github.com/rm4n0s/glutter/painting"
	"github.com/rm4n0s/glutter/rendering"
	"github.com/rm4n0s/glutter/ui"
	"github.com/rm4n0s/glutter/widgets"
)

// VideoPlayerOpts are the optional parameters of NewVideoPlayer.
//
// video_player: lib/video_player.dart VideoPlayer.new
type VideoPlayerOpts struct {
	// Key is the key of the widget.
	Key foundation.Key
}

// VideoPlayer shows the frames of the controller's video: the newest frame of its player, as a texture layer that every
// renderer draws, turned by the value's RotationCorrection. It takes as much room as its parent gives; wrap it in an
// AspectRatio of the value's AspectRatio to keep the shape of the video. Before the player is open it shows nothing.
//
// video_player: lib/video_player.dart VideoPlayer
type VideoPlayer struct {
	widgets.StatefulWidget
	controller *VideoPlayerController
}

// NewVideoPlayer makes a widget that shows the frames of the controller's video.
//
// video_player: lib/video_player.dart VideoPlayer.new
func NewVideoPlayer(controller *VideoPlayerController, o ...VideoPlayerOpts) *VideoPlayer {
	return &VideoPlayer{StatefulWidget: widgets.NewStatefulWidgetBase(widgets.WidgetOpts{Key: opts.First(o).Key}), controller: controller}
}

// Controller is the controller whose video is shown.
//
// video_player: lib/video_player.dart VideoPlayer.controller
func (w *VideoPlayer) Controller() *VideoPlayerController { return w.controller }

// CreateState creates the state.
//
// video_player: lib/video_player.dart VideoPlayer.createState
func (w *VideoPlayer) CreateState() widgets.State { return &videoPlayerState{} }

type videoPlayerState struct {
	widgets.StateOf[*VideoPlayer]
	playerID int64
	handle   foundation.ListenerHandle
}

func (s *videoPlayerState) InitState() {
	s.playerID = s.Widget().controller.PlayerID()
	// The id is known once Initialize opened the player, which the controller tells its listeners.
	s.handle = s.Widget().controller.AddListener(s.controllerDidUpdateValue)
}

func (s *videoPlayerState) controllerDidUpdateValue() {
	if id := s.Widget().controller.PlayerID(); id != s.playerID {
		s.SetState(func() { s.playerID = id })
	}
}

func (s *videoPlayerState) DidUpdateWidget(old *VideoPlayer) {
	old.controller.RemoveListener(s.handle)
	s.playerID = s.Widget().controller.PlayerID()
	s.handle = s.Widget().controller.AddListener(s.controllerDidUpdateValue)
}

func (s *videoPlayerState) Dispose() { s.Widget().controller.RemoveListener(s.handle) }

func (s *videoPlayerState) Build(widgets.BuildContext) widgets.Widget {
	if s.playerID == UninitializedPlayerID {
		return widgets.NewContainer(nil)
	}
	var child widgets.Widget = widgets.NewTexture(s.playerID)
	if r := s.Widget().controller.Value().RotationCorrection; r != 0 {
		if foundation.DebugMode && r%90 != 0 {
			panic(errors.New(TagVideoRotationInvalid, "the rotation of the video is a multiple of 90 degrees", "rotation", r))
		}
		child = widgets.NewRotatedBox(r/90, child)
	}
	return child
}

// VideoProgressColors are the colors of a VideoProgressIndicator.
//
// video_player: lib/video_player.dart VideoProgressColors
type VideoProgressColors struct {
	// PlayedColor fills the part that played; the default is red at 70% opacity.
	PlayedColor ui.Color
	// BufferedColor fills the part that is loaded; the default is blue at 20% opacity.
	BufferedColor ui.Color
	// BackgroundColor is behind both, the length of the video; the default is gray at 50% opacity.
	BackgroundColor ui.Color
}

// VideoProgressColorsOpts are the optional parameters of NewVideoProgressColors.
//
// video_player: lib/video_player.dart VideoProgressColors.new
type VideoProgressColorsOpts struct {
	// PlayedColor fills the part that played; the default is red at 70% opacity.
	PlayedColor foundation.Opt[ui.Color]
	// BufferedColor fills the part that is loaded; the default is blue at 20% opacity.
	BufferedColor foundation.Opt[ui.Color]
	// BackgroundColor is behind both; the default is gray at 50% opacity.
	BackgroundColor foundation.Opt[ui.Color]
}

// NewVideoProgressColors makes the colors of a VideoProgressIndicator; each has a default.
//
// video_player: lib/video_player.dart VideoProgressColors.new
func NewVideoProgressColors(o ...VideoProgressColorsOpts) VideoProgressColors {
	co := opts.First(o)
	return VideoProgressColors{
		PlayedColor:     co.PlayedColor.OrElse(ui.NewColorFromRGBO(255, 0, 0, 0.7)),
		BufferedColor:   co.BufferedColor.OrElse(ui.NewColorFromRGBO(50, 50, 200, 0.2)),
		BackgroundColor: co.BackgroundColor.OrElse(ui.NewColorFromRGBO(200, 200, 200, 0.5)),
	}
}

// VideoScrubberOpts are the optional parameters of NewVideoScrubber.
//
// video_player: lib/video_player.dart VideoScrubber.new
type VideoScrubberOpts struct {
	// Key is the key of the widget.
	Key foundation.Key
}

// VideoScrubber seeks the controller's video where a tap or a horizontal drag is on its child: the left edge is the
// start and the right edge the end. A drag pauses a playing video and plays it again at the release, unless it ends at
// the end.
//
// video_player: lib/video_player.dart VideoScrubber
type VideoScrubber struct {
	widgets.StatefulWidget
	controller *VideoPlayerController
	child      widgets.Widget
}

// NewVideoScrubber makes a scrubber of the controller's video over the child.
//
// video_player: lib/video_player.dart VideoScrubber.new
func NewVideoScrubber(controller *VideoPlayerController, child widgets.Widget, o ...VideoScrubberOpts) *VideoScrubber {
	return &VideoScrubber{StatefulWidget: widgets.NewStatefulWidgetBase(widgets.WidgetOpts{Key: opts.First(o).Key}), controller: controller, child: child}
}

// Controller is the controller the scrubber seeks.
//
// video_player: lib/video_player.dart VideoScrubber.controller
func (w *VideoScrubber) Controller() *VideoPlayerController { return w.controller }

// Child is the widget inside the gesture detector.
//
// video_player: lib/video_player.dart VideoScrubber.child
func (w *VideoScrubber) Child() widgets.Widget { return w.child }

// CreateState creates the state.
//
// video_player: lib/video_player.dart VideoScrubber.createState
func (w *VideoScrubber) CreateState() widgets.State { return &videoScrubberState{} }

type videoScrubberState struct {
	widgets.StateOf[*VideoScrubber]
	controllerWasPlaying bool
}

func (s *videoScrubberState) seekToRelativePosition(bc widgets.BuildContext, globalPosition ui.Offset) {
	box, ok := bc.FindRenderObject().(rendering.Box)
	if !ok || box.Size().Width == 0 {
		return
	}
	c := s.Widget().controller
	relative := box.GlobalToLocal(globalPosition, nil).Dx / box.Size().Width
	c.SeekTo(time.Duration(float64(c.Value().Duration) * relative))
}

func (s *videoScrubberState) Build(bc widgets.BuildContext) widgets.Widget {
	c := s.Widget().controller
	return widgets.NewGestureDetector(s.Widget().child, widgets.GestureDetectorOpts{
		Behavior: rendering.HitTestBehaviorOpaque,
		OnHorizontalDragStart: func(gestures.DragStartDetails) {
			if !c.Value().IsInitialized {
				return
			}
			s.controllerWasPlaying = c.Value().IsPlaying
			if s.controllerWasPlaying {
				c.Pause()
			}
		},
		OnHorizontalDragUpdate: func(d gestures.DragUpdateDetails) {
			if !c.Value().IsInitialized {
				return
			}
			s.seekToRelativePosition(bc, d.GlobalPosition)
		},
		OnHorizontalDragEnd: func(gestures.DragEndDetails) {
			if s.controllerWasPlaying && c.Value().Position != c.Value().Duration {
				c.Play()
			}
		},
		OnTapDown: func(d gestures.TapDownDetails) {
			if !c.Value().IsInitialized {
				return
			}
			s.seekToRelativePosition(bc, d.GlobalPosition)
		},
	})
}

// VideoProgressIndicatorOpts are the optional parameters of NewVideoProgressIndicator.
//
// video_player: lib/video_player.dart VideoProgressIndicator.new
type VideoProgressIndicatorOpts struct {
	// Key is the key of the widget.
	Key foundation.Key
	// Colors are the colors of the indicator; the zero value is NewVideoProgressColors().
	Colors foundation.Opt[VideoProgressColors]
	// Padding is around the indicator, and takes the gestures of the scrubbing too; the default is 5 at the top.
	Padding foundation.Opt[painting.EdgeInsets]
}

// VideoProgressIndicator shows how much of the controller's video played and how much is loaded, as two linear
// progress indicators one over the other, or an indeterminate one before the video is initialized. When allowScrubbing
// is true a tap or a drag on it seeks the video (VideoScrubber).
//
// video_player: lib/video_player.dart VideoProgressIndicator
type VideoProgressIndicator struct {
	widgets.StatefulWidget
	controller     *VideoPlayerController
	allowScrubbing bool
	colors         VideoProgressColors
	padding        painting.EdgeInsets
}

// NewVideoProgressIndicator makes an indicator of the controller's video; allowScrubbing says whether taps and drags
// on it seek the video.
//
// video_player: lib/video_player.dart VideoProgressIndicator.new
func NewVideoProgressIndicator(controller *VideoPlayerController, allowScrubbing bool, o ...VideoProgressIndicatorOpts) *VideoProgressIndicator {
	po := opts.First(o)
	return &VideoProgressIndicator{
		StatefulWidget: widgets.NewStatefulWidgetBase(widgets.WidgetOpts{Key: po.Key}),
		controller:     controller, allowScrubbing: allowScrubbing,
		colors:  po.Colors.OrElse(NewVideoProgressColors()),
		padding: po.Padding.OrElse(painting.EdgeInsets{Top: 5}),
	}
}

// Controller is the controller whose video the indicator shows.
//
// video_player: lib/video_player.dart VideoProgressIndicator.controller
func (w *VideoProgressIndicator) Controller() *VideoPlayerController { return w.controller }

// Colors are the colors of the indicator.
//
// video_player: lib/video_player.dart VideoProgressIndicator.colors
func (w *VideoProgressIndicator) Colors() VideoProgressColors { return w.colors }

// AllowScrubbing says whether taps and drags on the indicator seek the video.
//
// video_player: lib/video_player.dart VideoProgressIndicator.allowScrubbing
func (w *VideoProgressIndicator) AllowScrubbing() bool { return w.allowScrubbing }

// Padding is around the indicator.
//
// video_player: lib/video_player.dart VideoProgressIndicator.padding
func (w *VideoProgressIndicator) Padding() painting.EdgeInsets { return w.padding }

// CreateState creates the state.
//
// video_player: lib/video_player.dart VideoProgressIndicator.createState
func (w *VideoProgressIndicator) CreateState() widgets.State { return &videoProgressIndicatorState{} }

type videoProgressIndicatorState struct {
	widgets.StateOf[*VideoProgressIndicator]
	handle foundation.ListenerHandle
}

func (s *videoProgressIndicatorState) InitState() {
	s.handle = s.Widget().controller.AddListener(s.didUpdateControllerValue)
}

func (s *videoProgressIndicatorState) didUpdateControllerValue() {
	s.SetState(nil) // the build reads the controller's value
}

func (s *videoProgressIndicatorState) DidUpdateWidget(old *VideoProgressIndicator) {
	if old.controller != s.Widget().controller {
		old.controller.RemoveListener(s.handle)
		s.handle = s.Widget().controller.AddListener(s.didUpdateControllerValue)
	}
}

func (s *videoProgressIndicatorState) Dispose() { s.Widget().controller.RemoveListener(s.handle) }

func (s *videoProgressIndicatorState) Build(widgets.BuildContext) widgets.Widget {
	w := s.Widget()
	v := w.controller.Value()
	colors := w.colors
	var indicator widgets.Widget
	if v.IsInitialized {
		duration := v.Duration.Milliseconds()
		position := v.Position.Milliseconds()
		maxBuffering := 0.0
		if duration != 0 {
			var end int64
			for _, r := range v.Buffered {
				end = max(end, r.End.Milliseconds())
			}
			maxBuffering = float64(end) / float64(duration)
		}
		played := 0.0
		if duration != 0 {
			played = float64(position) / float64(duration)
		}
		indicator = widgets.NewStack([]widgets.Widget{
			material.NewLinearProgressIndicator(material.LinearProgressIndicatorOpts{
				Value:           foundation.Some(maxBuffering),
				ValueColor:      animation.NewAlwaysStoppedAnimation(foundation.Some(colors.BufferedColor)),
				BackgroundColor: foundation.Some(colors.BackgroundColor),
			}),
			material.NewLinearProgressIndicator(material.LinearProgressIndicatorOpts{
				Value:           foundation.Some(played),
				ValueColor:      animation.NewAlwaysStoppedAnimation(foundation.Some(colors.PlayedColor)),
				BackgroundColor: foundation.Some(ui.NewColor(0x00000000)),
			}),
		}, widgets.StackOpts{Fit: rendering.StackFitPassthrough})
	} else {
		indicator = material.NewLinearProgressIndicator(material.LinearProgressIndicatorOpts{
			ValueColor:      animation.NewAlwaysStoppedAnimation(foundation.Some(colors.PlayedColor)),
			BackgroundColor: foundation.Some(colors.BackgroundColor),
		})
	}
	padded := widgets.NewPadding(w.padding, indicator)
	if w.allowScrubbing {
		return NewVideoScrubber(w.controller, padded)
	}
	return padded
}

// ClosedCaptionOpts are the optional parameters of NewClosedCaption.
//
// video_player: lib/video_player.dart ClosedCaption.new
type ClosedCaptionOpts struct {
	// Key is the key of the widget.
	Key foundation.Key
	// Text is the caption; empty shows nothing.
	Text string
	// TextStyle is the style of the text; nil is the DefaultTextStyle with a size of 36 and white.
	TextStyle *painting.TextStyle
}

// ClosedCaption shows a caption over a video: its text in a dark box at the bottom middle. Put it in a Stack over the
// VideoPlayer, with the text of the value's Caption.
//
// video_player: lib/video_player.dart ClosedCaption
type ClosedCaption struct {
	widgets.StatelessWidget
	text      string
	textStyle *painting.TextStyle
}

// NewClosedCaption makes a caption; without a Text it shows nothing.
//
// video_player: lib/video_player.dart ClosedCaption.new
func NewClosedCaption(o ...ClosedCaptionOpts) *ClosedCaption {
	co := opts.First(o)
	return &ClosedCaption{StatelessWidget: widgets.NewStatelessWidgetBase(widgets.WidgetOpts{Key: co.Key}), text: co.Text, textStyle: co.TextStyle}
}

// Text is the caption.
//
// video_player: lib/video_player.dart ClosedCaption.text
func (w *ClosedCaption) Text() string { return w.text }

// TextStyle is the style of the text, or nil for the default.
//
// video_player: lib/video_player.dart ClosedCaption.textStyle
func (w *ClosedCaption) TextStyle() *painting.TextStyle { return w.textStyle }

// Build builds the caption.
//
// video_player: lib/video_player.dart ClosedCaption.build
func (w *ClosedCaption) Build(bc widgets.BuildContext) widgets.Widget {
	if w.text == "" {
		return widgets.NewSizedBoxShrink(nil)
	}
	style := w.textStyle
	if style == nil {
		style = widgets.DefaultTextStyleOf(bc).Style().CopyWith(painting.TextStyleCopy{
			FontSize: foundation.Some(36.0), Color: foundation.Some(ui.NewColor(0xFFFFFFFF)),
		})
	}
	return widgets.NewAlign(
		widgets.NewPadding(painting.EdgeInsets{Bottom: 24},
			widgets.NewDecoratedBox(
				painting.NewBoxDecoration(painting.BoxDecorationOpts{
					Color:        foundation.Some(ui.NewColor(0xB8000000)),
					BorderRadius: painting.NewBorderRadiusCircular(2),
				}),
				widgets.NewPadding(painting.NewEdgeInsetsSymmetric(0, 2), widgets.NewText(w.text, widgets.TextOpts{Style: style})),
			),
		),
		widgets.AlignOpts{Alignment: painting.AlignmentBottomCenter},
	)
}
