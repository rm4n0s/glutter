package video

import (
	"strconv"
	"strings"
	"time"

	"github.com/rm4n0s/glutter/ui"
)

// DataSourceType says where the video of a controller comes from.
//
// video_player: video_player_platform_interface/lib/video_player_platform_interface.dart DataSourceType
type DataSourceType int

// The kinds of sources.
const (
	// DataSourceTypeUnspecified is the zero value.
	//
	// video_player: no counterpart
	DataSourceTypeUnspecified DataSourceType = iota
	// DataSourceTypeAsset is an asset of the app.
	//
	// video_player: video_player_platform_interface/lib/video_player_platform_interface.dart DataSourceType.asset
	DataSourceTypeAsset
	// DataSourceTypeNetwork is a URL.
	//
	// video_player: video_player_platform_interface/lib/video_player_platform_interface.dart DataSourceType.network
	DataSourceTypeNetwork
	// DataSourceTypeFile is a file.
	//
	// video_player: video_player_platform_interface/lib/video_player_platform_interface.dart DataSourceType.file
	DataSourceTypeFile
)

// String names the kind, as Dart does ("DataSourceType.asset").
//
// video_player: video_player_platform_interface/lib/video_player_platform_interface.dart DataSourceType
func (t DataSourceType) String() string {
	switch t {
	case DataSourceTypeAsset:
		return "DataSourceType.asset"
	case DataSourceTypeNetwork:
		return "DataSourceType.network"
	case DataSourceTypeFile:
		return "DataSourceType.file"
	}
	return "DataSourceType.unspecified"
}

// DurationRange is a part of a video, such as the part that is loaded.
//
// video_player: video_player_platform_interface/lib/video_player_platform_interface.dart DurationRange
type DurationRange struct {
	// Start is the start of the part.
	Start time.Duration
	// End is the end of the part.
	End time.Duration
}

// StartFraction is the start of the range as a fraction of the duration.
//
// video_player: video_player_platform_interface/lib/video_player_platform_interface.dart DurationRange.startFraction
func (r DurationRange) StartFraction(duration time.Duration) float64 {
	return float64(r.Start.Milliseconds()) / float64(duration.Milliseconds())
}

// EndFraction is the end of the range as a fraction of the duration.
//
// video_player: video_player_platform_interface/lib/video_player_platform_interface.dart DurationRange.endFraction
func (r DurationRange) EndFraction(duration time.Duration) float64 {
	return float64(r.End.Milliseconds()) / float64(duration.Milliseconds())
}

// String describes the range as Flutter does ("DurationRange(start: 0:00:00.000000, end: 0:00:01.000000)").
//
// video_player: video_player_platform_interface/lib/video_player_platform_interface.dart DurationRange.toString
func (r DurationRange) String() string {
	return "DurationRange(start: " + dartDuration(r.Start) + ", end: " + dartDuration(r.End) + ")"
}

// VideoPlayerOptions are the options of a controller's player.
//
// video_player: video_player_platform_interface/lib/video_player_platform_interface.dart VideoPlayerOptions
type VideoPlayerOptions struct {
	// AllowBackgroundPlayback, when true, lets the video play on while the app is paused (in the background); the
	// default is false, which pauses it then and plays it again when the app comes back.
	AllowBackgroundPlayback bool
	// MixWithOthers asks that the sound mixes with that of other apps instead of pausing them; the platforms of Glutter
	// always mix, so it changes nothing yet.
	MixWithOthers bool
}

// VideoPlayerValue is the state of a controller: the duration, the position, the size, what is loaded, and whether the
// video plays, loops, waits for data, has ended or failed. It is a value: the controller makes a new one for each change.
//
// Deviation: Flutter's preventsDisplaySleepDuringVideoPlayback (iOS and macOS only) is not ported (SPEC §12.10).
//
// video_player: lib/video_player.dart VideoPlayerValue
type VideoPlayerValue struct {
	// Duration is the length of the video; meaningful once IsInitialized.
	Duration time.Duration
	// Size is the size of the frames, in pixels.
	Size ui.Size
	// Position is the time of the playback.
	Position time.Duration
	// Caption is the caption of the position; CaptionNone when there is none.
	Caption Caption
	// CaptionOffset moves the time at which the caption of the position is read: a positive offset shows captions from
	// later in the video.
	CaptionOffset time.Duration
	// Buffered are the parts of the video that are loaded.
	Buffered []DurationRange
	// IsInitialized says that the video is open and ready to play.
	IsInitialized bool
	// IsPlaying says that the video plays; false when it is paused.
	IsPlaying bool
	// IsLooping says that the video starts again at its end.
	IsLooping bool
	// IsBuffering says that the player waits for data.
	IsBuffering bool
	// Volume is the volume of the sound, from 0 to 1; the controller starts at 1.
	Volume float64
	// PlaybackSpeed is the speed of the playback; the controller starts at 1.
	PlaybackSpeed float64
	// RotationCorrection is how many degrees, clockwise, the frames are turned to be shown upright.
	RotationCorrection int
	// ErrorDescription describes the error of the player; empty when HasError is false.
	ErrorDescription string
	// Err is the error of the player, with its tag (VideoOpenFailed, VideoUnsupported, VideoPlaybackFailed); nil when
	// there is none.
	Err error
	// IsCompleted says that the video played to its end. It turns false when the position changes or the video plays;
	// a video that loops never completes.
	IsCompleted bool
}

// NewVideoPlayerValueUninitialized is the value of a video that is not loaded yet.
//
// video_player: lib/video_player.dart VideoPlayerValue.uninitialized
func NewVideoPlayerValueUninitialized() VideoPlayerValue {
	return VideoPlayerValue{Volume: 1, PlaybackSpeed: 1}
}

// NewVideoPlayerValueErroneous is the value of a video whose player failed with the error.
//
// video_player: lib/video_player.dart VideoPlayerValue.erroneous
func NewVideoPlayerValueErroneous(err error) VideoPlayerValue {
	v := NewVideoPlayerValueUninitialized()
	v.Err = err
	if err != nil {
		v.ErrorDescription = err.Error()
	}
	return v
}

// HasError reports whether the player failed; ErrorDescription and Err then say how.
//
// video_player: lib/video_player.dart VideoPlayerValue.hasError
func (v VideoPlayerValue) HasError() bool { return v.Err != nil || v.ErrorDescription != "" }

// AspectRatio is the width of the frames over their height; 1 before the video is initialized, or when a side is 0 or
// the ratio is not above 0.
//
// video_player: lib/video_player.dart VideoPlayerValue.aspectRatio
func (v VideoPlayerValue) AspectRatio() float64 {
	if !v.IsInitialized || v.Size.Width == 0 || v.Size.Height == 0 {
		return 1
	}
	r := v.Size.Width / v.Size.Height
	if r <= 0 {
		return 1
	}
	return r
}

// String describes the value as Flutter does.
//
// video_player: lib/video_player.dart VideoPlayerValue.toString
func (v VideoPlayerValue) String() string {
	buffered := make([]string, len(v.Buffered))
	for i, r := range v.Buffered {
		buffered[i] = r.String()
	}
	errText := "null"
	if v.HasError() {
		errText = v.ErrorDescription
	}
	return "VideoPlayerValue(duration: " + dartDuration(v.Duration) +
		", size: Size(" + dartDouble(v.Size.Width) + ", " + dartDouble(v.Size.Height) + ")" +
		", position: " + dartDuration(v.Position) +
		", caption: " + v.Caption.String() +
		", captionOffset: " + dartDuration(v.CaptionOffset) +
		", buffered: [" + strings.Join(buffered, ", ") + "]" +
		", isInitialized: " + strconv.FormatBool(v.IsInitialized) +
		", isPlaying: " + strconv.FormatBool(v.IsPlaying) +
		", isLooping: " + strconv.FormatBool(v.IsLooping) +
		", isBuffering: " + strconv.FormatBool(v.IsBuffering) +
		", volume: " + dartDouble(v.Volume) +
		", playbackSpeed: " + dartDouble(v.PlaybackSpeed) +
		", errorDescription: " + errText +
		", isCompleted: " + strconv.FormatBool(v.IsCompleted) + ")"
}

// dartDouble formats a float as Dart's double.toString does for the values of a video: "1.0", "0.5".
func dartDouble(f float64) string {
	s := strconv.FormatFloat(f, 'f', -1, 64)
	if !strings.ContainsAny(s, ".eEn") {
		s += ".0"
	}
	return s
}
