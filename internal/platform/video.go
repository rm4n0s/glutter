package platform

import (
	"time"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/glutter/ui"
)

// Video is the video player of a platform (step 84.1, SPEC §34): each platform's own player decodes, since a decoder of
// H.264, VP9 or AV1 in plain Go is not realistic, and it plays the sound too, which keeps it in step with the picture.
// Package video is its only user. Open may be called from any goroutine.
//
// Flutter: no counterpart (video_player_platform_interface VideoPlayerPlatform)
type Video interface {
	// Platform names the platform in the metadata of the errors: "linux", "windows", "android", "web" or "test".
	Platform() string
	// Open makes a player of the source and starts to load it; it does not wait for the source. The player calls the
	// sink, from any goroutine: Ready once the source is open, then the frames and the other events, or Failed. It
	// plays nothing until Play. An error that Open returns is one that it knows at once (a kind of source the platform
	// does not play).
	Open(src VideoSource, sink VideoSink) (VideoPlayer, error)
}

// VideoSourceKind says where a video comes from.
//
// Flutter: no counterpart (video_player_platform_interface DataSourceType)
type VideoSourceKind int

// The kinds of sources.
const (
	// VideoSourceUnspecified is the zero value; Open fails with VideoOpenFailed for it.
	//
	// Flutter: no counterpart
	VideoSourceUnspecified VideoSourceKind = iota
	// VideoSourceAsset is an asset of the app: VideoSource.URI is its key and VideoSource.Data its bytes.
	//
	// Flutter: no counterpart (DataSourceType.asset)
	VideoSourceAsset
	// VideoSourceNetwork is a URL.
	//
	// Flutter: no counterpart (DataSourceType.network)
	VideoSourceNetwork
	// VideoSourceFile is a file: VideoSource.URI is its absolute path.
	//
	// Flutter: no counterpart (DataSourceType.file)
	VideoSourceFile
)

// VideoSource is what a player opens.
//
// Flutter: no counterpart (video_player_platform_interface DataSource)
type VideoSource struct {
	// Kind says where the video comes from.
	Kind VideoSourceKind
	// URI is the key of an asset, the URL, or the absolute path of a file.
	URI string
	// Data are the bytes of an asset, which package video reads from the app's asset bundle; nil for another kind.
	Data []byte
	// HTTPHeaders are the headers of the request of a URL.
	HTTPHeaders map[string]string
}

// VideoInfo is what a player knows once its source is open.
//
// Flutter: no counterpart (the initialized VideoEvent)
type VideoInfo struct {
	// Width and Height are the size of the frames, in pixels.
	Width, Height int
	// Duration is the length of the video; 0 for a live stream.
	Duration time.Duration
	// Rotation is how many degrees, clockwise, a frame is turned to be shown upright: 0, 90, 180 or 270.
	Rotation int
}

// VideoRange is a part of a video that is loaded.
//
// Flutter: no counterpart (video_player_platform_interface DurationRange)
type VideoRange struct {
	// Start and End are the times of the part.
	Start, End time.Duration
}

// VideoSink is what a player tells. Its methods may be called from any goroutine, but one at a time and in order; package
// video hands each to the UI thread. No method is called after VideoPlayer.Close returns.
//
// Flutter: no counterpart (the stream of VideoEvents)
type VideoSink interface {
	// Ready says that the source is open.
	Ready(info VideoInfo)
	// Frame gives a new frame: premultiplied RGBA pixels (a video's are opaque) and the time of the video it shows. The
	// player does not change the image after this. A player that keeps its frames (VideoHostFrames) gives nil.
	Frame(frame *ui.Image, at time.Duration)
	// Playing says that the player started or stopped playing by itself (a browser that does not let a page play).
	Playing(playing bool)
	// Buffering says that the player started or stopped waiting for data.
	Buffering(buffering bool)
	// Buffered gives the parts of the source that are loaded.
	Buffered(ranges []VideoRange)
	// Ended says that the playback reached the end. A player that loops starts again instead, and does not say so.
	Ended()
	// Failed says that the player cannot open the source, or cannot go on: an error with the tag VideoOpenFailed,
	// VideoUnsupported or VideoPlaybackFailed.
	Failed(err error)
}

// VideoPlayer is a player that Video.Open made. Its methods are called on the UI thread and do not block.
//
// Flutter: no counterpart (the player id of VideoPlayerPlatform and its methods)
type VideoPlayer interface {
	// Play starts or goes on playing.
	Play()
	// Pause stops playing; the frame shown stays.
	Pause()
	// SeekTo goes to the time, which is within the video.
	SeekTo(at time.Duration)
	// SetLooping says whether the playback starts again at the end.
	SetLooping(looping bool)
	// SetVolume sets the volume of the sound, from 0 (silent) to 1.
	SetVolume(volume float64)
	// SetSpeed sets the speed of the playback, above 0 (1 is the normal speed).
	SetSpeed(speed float64)
	// Position is the time of the playback now.
	Position() time.Duration
	// Close stops the player and releases what it holds; the sink is not called after Close returns.
	Close()
}

// VideoTextures is where package video registers its players as sources of frames: the renderer draws the newest frame
// of a source where a texture layer names its id (SPEC §27.4, §34). The engine's texture registry is one. It is used on
// the UI thread.
//
// Flutter: no counterpart (TextureRegistry of the embedder)
type VideoTextures interface {
	// RegisterFrames adds a source and returns its texture id: frame returns its newest frame, or nil while it has none.
	RegisterFrames(frame func() *ui.Image) int64
	// UnregisterFrames removes the source.
	UnregisterFrames(id int64)
	// MarkFrameAvailable says that the source has a new frame, and reports whether the id is registered.
	MarkFrameAvailable(id int64) bool
}

// VideoHostFrames is a VideoPlayer whose frames stay in the platform (the web's <video> element, step 84.3; AVFoundation's
// CVPixelBuffers, step 88.1): its sink's Frame gets nil for each new frame, and a GPU renderer copies the frame from the
// platform's handle into its texture, or wraps the handle as its texture (Metal), so that it never passes through Go. It is
// used on the UI thread.
//
// Flutter: no counterpart
type VideoHostFrames interface {
	// HostFrame returns the newest frame as a handle that the platform's GPU renderers copy from or wrap (on the web the
	// js.Value of the element, on macOS and iOS a corevideo.PixelBuffer, lent until the next call) and its size; ok is
	// false while there is none.
	HostFrame() (handle any, width, height int, ok bool)
	// FramePixels returns the newest frame as pixels, for a renderer that cannot take the handle (the 2D canvas); nil
	// while there is none. It reads the frame back, so only such a renderer calls it.
	FramePixels() *ui.Image
}

// VideoHostTextures is a VideoTextures that also takes the sources of a VideoHostFrames player (the engine's texture
// registry).
//
// Flutter: no counterpart
type VideoHostTextures interface {
	// RegisterHostFrames adds a source whose frames the platform keeps and returns its texture id: host gives the
	// handle of the newest frame and its size, frame its pixels.
	RegisterHostFrames(frame func() *ui.Image, host func() (handle any, width, height int, ok bool)) int64
}

// VideoHost is implemented by the host of the dispatcher (the engine) and found through ui.PlatformDispatcher.HostAs: it
// gives the video player of the platform and the registry of the frames.
//
// Flutter: no counterpart
type VideoHost interface {
	// Video returns the video player of the platform; nil when there is none.
	Video() Video
	// VideoTextures returns the registry of the sources of frames; nil when the renderer draws none.
	VideoTextures() VideoTextures
}

// UnavailableVideo is the Video of a platform that has no video player: Open fails with VideoUnsupported.
//
// Flutter: no counterpart
type UnavailableVideo struct {
	// Name names the platform, as Video.Platform does.
	Name string
}

// Platform implements Video.
func (u UnavailableVideo) Platform() string { return u.Name }

// Open implements Video: it fails with VideoUnsupported.
func (u UnavailableVideo) Open(VideoSource, VideoSink) (VideoPlayer, error) {
	return nil, errors.New(TagVideoUnsupported, "the platform has no video player", "platform", u.Name, "codec", "")
}

// The tags of the errors of a video player.
const (
	// TagVideoOpenFailed is the tag of the error of a source that cannot be opened: a file or an asset that is not there,
	// a URL that does not answer, data that is no video (the metadata "platform", "source" and "reason").
	//
	// Flutter: no counterpart
	TagVideoOpenFailed = "VideoOpenFailed"
	// TagVideoUnsupported is the tag of the error of a video that the platform cannot play: its codec or container is not
	// one the player has (the metadata "platform" and "codec", and "install" with what to install where that helps), or
	// the platform has no player.
	//
	// Flutter: no counterpart
	TagVideoUnsupported = "VideoUnsupported"
	// TagVideoPlaybackFailed is the tag of the error of a playback that cannot go on: the decoder failed, the network
	// ended, the browser does not let the page play sound (the metadata "platform" and "reason").
	//
	// Flutter: no counterpart
	TagVideoPlaybackFailed = "VideoPlaybackFailed"
)
