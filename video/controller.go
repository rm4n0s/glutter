package video

import (
	"context"
	"net/url"
	"path/filepath"
	"sort"
	"sync"
	"time"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/glutter/foundation"
	"github.com/rm4n0s/glutter/internal/opts"
	"github.com/rm4n0s/glutter/internal/platform"
	"github.com/rm4n0s/glutter/ui"
	"github.com/rm4n0s/glutter/widgets"
)

// UninitializedPlayerID is the PlayerID of a controller whose player is not open yet.
//
// video_player: lib/video_player.dart VideoPlayerController.kUninitializedPlayerId
const UninitializedPlayerID int64 = -1

// VideoPlayerController controls the platform's player of one video and tells its state as a VideoPlayerValue (it is a
// foundation.ValueNotifier). A VideoPlayer widget shows its frames. Initialize opens the video; Dispose releases the
// player. Its methods are called on the UI thread; after Dispose they do nothing.
//
// The platform's player decodes the video and plays its sound (step 84.1, SPEC §34): which codecs play depends on the
// platform. Its frames reach the renderer as the frames of a texture layer, which every renderer draws.
//
// video_player: lib/video_player.dart VideoPlayerController
type VideoPlayerController struct {
	foundation.ValueNotifier[VideoPlayerValue]

	dataSource     string
	dataSourceType DataSourceType
	httpHeaders    map[string]string
	pkg            string
	options        VideoPlayerOptions

	captionFile    ClosedCaptionFile
	sortedCaptions []Caption

	binding  *widgets.WidgetsBinding
	observer *lifecycleObserver
	player   platform.VideoPlayer
	textures platform.VideoTextures
	playerID int64
	frame    *ui.Image
	sink     *sink

	initDone    chan error
	initialized bool // initDone was answered
	disposed    bool
	cancel      context.CancelFunc
}

// VideoPlayerControllerAssetOpts are the optional parameters of NewVideoPlayerControllerAsset.
//
// video_player: lib/video_player.dart VideoPlayerController.asset
type VideoPlayerControllerAssetOpts struct {
	// Package is the package the asset comes from; empty for an asset of the app. The key is then
	// packages/<Package>/<dataSource>.
	Package string
	// ClosedCaptionFile is the captions of the video, or nil.
	ClosedCaptionFile ClosedCaptionFile
	// VideoPlayerOptions are the options of the player.
	VideoPlayerOptions VideoPlayerOptions
}

// NewVideoPlayerControllerAsset makes a controller of the video that is the asset with the key, read from the app's
// asset bundle (RunAppOpts.Assets).
//
// Deviation: Flutter's closedCaptionFile is a Future; here it is the parsed file (SPEC §12.10).
//
// video_player: lib/video_player.dart VideoPlayerController.asset
func NewVideoPlayerControllerAsset(dataSource string, o ...VideoPlayerControllerAssetOpts) *VideoPlayerController {
	ao := opts.First(o)
	c := newController(dataSource, DataSourceTypeAsset, ao.ClosedCaptionFile, ao.VideoPlayerOptions)
	c.pkg = ao.Package
	return c
}

// VideoPlayerControllerNetworkURLOpts are the optional parameters of NewVideoPlayerControllerNetworkURL.
//
// video_player: lib/video_player.dart VideoPlayerController.networkUrl
type VideoPlayerControllerNetworkURLOpts struct {
	// ClosedCaptionFile is the captions of the video, or nil.
	ClosedCaptionFile ClosedCaptionFile
	// VideoPlayerOptions are the options of the player.
	VideoPlayerOptions VideoPlayerOptions
	// HTTPHeaders are the headers of the request of the URL.
	HTTPHeaders map[string]string
}

// NewVideoPlayerControllerNetworkURL makes a controller of the video at the URL.
//
// video_player: lib/video_player.dart VideoPlayerController.networkUrl
func NewVideoPlayerControllerNetworkURL(u *url.URL, o ...VideoPlayerControllerNetworkURLOpts) *VideoPlayerController {
	no := opts.First(o)
	c := newController(u.String(), DataSourceTypeNetwork, no.ClosedCaptionFile, no.VideoPlayerOptions)
	c.httpHeaders = no.HTTPHeaders
	return c
}

// VideoPlayerControllerFileOpts are the optional parameters of NewVideoPlayerControllerFile.
//
// video_player: lib/video_player.dart VideoPlayerController.file
type VideoPlayerControllerFileOpts struct {
	// ClosedCaptionFile is the captions of the video, or nil.
	ClosedCaptionFile ClosedCaptionFile
	// VideoPlayerOptions are the options of the player.
	VideoPlayerOptions VideoPlayerOptions
	// HTTPHeaders are the headers of the requests of a playlist (an HLS file) that names URLs.
	HTTPHeaders map[string]string
}

// NewVideoPlayerControllerFile makes a controller of the video in the file at the path; a relative path is made absolute.
//
// Deviation: Flutter takes a dart:io File and its data source is a file:// URI; here the path is the data source (SPEC
// §12.10).
//
// video_player: lib/video_player.dart VideoPlayerController.file
func NewVideoPlayerControllerFile(path string, o ...VideoPlayerControllerFileOpts) *VideoPlayerController {
	fo := opts.First(o)
	if abs, err := filepath.Abs(path); err == nil {
		path = abs
	}
	c := newController(path, DataSourceTypeFile, fo.ClosedCaptionFile, fo.VideoPlayerOptions)
	c.httpHeaders = fo.HTTPHeaders
	return c
}

func newController(dataSource string, kind DataSourceType, captions ClosedCaptionFile, o VideoPlayerOptions) *VideoPlayerController {
	c := &VideoPlayerController{dataSource: dataSource, dataSourceType: kind, captionFile: captions, options: o, playerID: UninitializedPlayerID}
	c.ValueNotifier = *foundation.NewValueNotifier(NewVideoPlayerValueUninitialized())
	return c
}

// DataSource is the key of the asset, the URL, or the absolute path of the file.
//
// video_player: lib/video_player.dart VideoPlayerController.dataSource
func (c *VideoPlayerController) DataSource() string { return c.dataSource }

// DataSourceType says where the video comes from.
//
// video_player: lib/video_player.dart VideoPlayerController.dataSourceType
func (c *VideoPlayerController) DataSourceType() DataSourceType { return c.dataSourceType }

// HTTPHeaders are the headers of the request of the data source; empty for an asset.
//
// video_player: lib/video_player.dart VideoPlayerController.httpHeaders
func (c *VideoPlayerController) HTTPHeaders() map[string]string { return c.httpHeaders }

// Package is the package of an asset; empty for an asset of the app and for the other sources.
//
// video_player: lib/video_player.dart VideoPlayerController.package
func (c *VideoPlayerController) Package() string { return c.pkg }

// VideoPlayerOptions are the options of the player.
//
// video_player: lib/video_player.dart VideoPlayerController.videoPlayerOptions
func (c *VideoPlayerController) VideoPlayerOptions() VideoPlayerOptions { return c.options }

// PlayerID is the id of the controller's player, which is the id of the texture of its frames; UninitializedPlayerID
// until Initialize opens the player.
//
// video_player: lib/video_player.dart VideoPlayerController.playerId
func (c *VideoPlayerController) PlayerID() int64 { return c.playerID }

// Initialize opens the video and returns a channel that gets nil once the video is ready to play (the value is then
// initialized), or the error of the player (the value then has it): VideoOpenFailed, VideoUnsupported (with the codec),
// or the error of the asset bundle (AssetNotFound). bc gives the platform's player and the app's asset bundle. The
// channel gets one value; the controller's value tells the same, so it may be ignored.
//
// Deviation: Flutter's initialize takes no argument and returns a Future; Go has no global platform, and futures are
// channels (SPEC §12.6, §12.10).
//
// video_player: lib/video_player.dart VideoPlayerController.initialize
func (c *VideoPlayerController) Initialize(bc widgets.BuildContext) <-chan error {
	done := make(chan error, 1)
	if c.disposed || c.initDone != nil {
		done <- nil
		return done
	}
	c.initDone = done
	b := widgets.WidgetsBindingOf(bc)
	c.binding = b
	if !c.options.AllowBackgroundPlayback {
		c.observer = &lifecycleObserver{c: c}
		b.AddObserver(c.observer)
	}
	c.applyCaptionFile()
	var svc platform.Video
	var host platform.VideoHost
	if b.PlatformDispatcher().HostAs(&host) {
		svc, c.textures = host.Video(), host.VideoTextures()
	}
	if svc == nil {
		c.fail(errors.New(TagVideoUnsupported, "the app has no video player: it runs without an engine", "platform", "none", "codec", ""))
		return done
	}
	src := platform.VideoSource{URI: c.dataSource, HTTPHeaders: c.httpHeaders}
	switch c.dataSourceType {
	case DataSourceTypeAsset:
		src.Kind = platform.VideoSourceAsset
		if c.pkg != "" {
			src.URI = "packages/" + c.pkg + "/" + c.dataSource
		}
		bundle := b.Painting().AssetBundle()
		if bundle == nil {
			c.fail(errors.New(TagVideoOpenFailed, "the app has no asset bundle: give RunAppOpts.Assets", "platform", svc.Platform(), "source", src.URI, "reason", "no assets"))
			return done
		}
		ctx, cancel := context.WithCancel(context.Background())
		c.cancel = cancel
		var data []byte
		load := errors.Async(func() error {
			var err error
			data, err = bundle.Load(ctx, src.URI)
			return err
		})
		go func() {
			err := load()
			b.Post(func() {
				if c.disposed {
					return
				}
				if err != nil {
					c.fail(err)
					return
				}
				src.Data = data
				c.open(svc, src)
			})
		}()
	case DataSourceTypeNetwork:
		src.Kind = platform.VideoSourceNetwork
		c.open(svc, src)
	default:
		src.Kind = platform.VideoSourceFile
		c.open(svc, src)
	}
	return done
}

// open asks the platform for a player of the source and registers its frames.
func (c *VideoPlayerController) open(svc platform.Video, src platform.VideoSource) {
	c.sink = &sink{c: c, post: c.binding.Post}
	p, err := svc.Open(src, c.sink)
	if err != nil {
		c.sink.close()
		c.fail(err)
		return
	}
	c.player = p
	if c.textures != nil {
		hf, keeps := p.(platform.VideoHostFrames)
		ht, takes := c.textures.(platform.VideoHostTextures)
		if keeps && takes {
			c.playerID = ht.RegisterHostFrames(hf.FramePixels, hf.HostFrame)
		} else {
			c.playerID = c.textures.RegisterFrames(c.currentFrame)
		}
		c.NotifyListeners()
	}
}

// currentFrame is the newest frame of the player, which the renderer draws.
func (c *VideoPlayerController) currentFrame() *ui.Image { return c.frame }

// fail makes the value erroneous and answers Initialize with the error, if it has not been answered.
func (c *VideoPlayerController) fail(err error) {
	c.SetValue(NewVideoPlayerValueErroneous(err))
	c.answerInit(err)
}

// answerInit answers Initialize once.
func (c *VideoPlayerController) answerInit(err error) {
	if c.initialized || c.initDone == nil {
		return
	}
	c.initialized = true
	c.initDone <- err
}

// Dispose stops the player, releases it and its frames, and disposes the notifier. A second call does nothing.
//
// video_player: lib/video_player.dart VideoPlayerController.dispose
func (c *VideoPlayerController) Dispose() {
	if c.disposed {
		return
	}
	c.disposed = true
	if c.cancel != nil {
		c.cancel()
	}
	if c.sink != nil {
		c.sink.close()
	}
	if c.player != nil {
		c.player.Close()
		c.player = nil
	}
	if c.textures != nil && c.playerID != UninitializedPlayerID {
		c.textures.UnregisterFrames(c.playerID)
	}
	c.frame = nil
	if c.observer != nil {
		c.binding.RemoveObserver(c.observer)
		c.observer = nil
	}
	c.ValueNotifier.Dispose()
}

// isDisposedOrNotInitialized is true when the player cannot be asked anything.
func (c *VideoPlayerController) isDisposedOrNotInitialized() bool {
	return c.disposed || !c.Value().IsInitialized || c.player == nil
}

// setValue changes the value unless the controller is disposed.
func (c *VideoPlayerController) setValue(v VideoPlayerValue) {
	if !c.disposed {
		c.SetValue(v)
	}
}

// Play starts playing; a video at its end plays from the start.
//
// video_player: lib/video_player.dart VideoPlayerController.play
func (c *VideoPlayerController) Play() {
	if c.disposed {
		return
	}
	if v := c.Value(); v.Position == v.Duration {
		c.SeekTo(0)
	}
	v := c.Value()
	v.IsPlaying = true
	c.setValue(v)
	c.applyPlayPause()
}

// SetLooping says whether the video starts again at its end.
//
// video_player: lib/video_player.dart VideoPlayerController.setLooping
func (c *VideoPlayerController) SetLooping(looping bool) {
	if c.disposed {
		return
	}
	v := c.Value()
	v.IsLooping = looping
	c.setValue(v)
	c.applyLooping()
}

// Pause stops playing.
//
// video_player: lib/video_player.dart VideoPlayerController.pause
func (c *VideoPlayerController) Pause() {
	if c.disposed {
		return
	}
	v := c.Value()
	v.IsPlaying = false
	c.setValue(v)
	c.applyPlayPause()
}

func (c *VideoPlayerController) applyLooping() {
	if c.isDisposedOrNotInitialized() {
		return
	}
	c.player.SetLooping(c.Value().IsLooping)
}

func (c *VideoPlayerController) applyPlayPause() {
	if c.isDisposedOrNotInitialized() {
		return
	}
	if c.Value().IsPlaying {
		c.player.Play()
		// The speed is applied when the video plays, never while it is paused.
		c.applyPlaybackSpeed()
	} else {
		c.player.Pause()
	}
}

func (c *VideoPlayerController) applyVolume() {
	if c.isDisposedOrNotInitialized() {
		return
	}
	c.player.SetVolume(c.Value().Volume)
}

func (c *VideoPlayerController) applyPlaybackSpeed() {
	if c.isDisposedOrNotInitialized() || !c.Value().IsPlaying {
		return
	}
	c.player.SetSpeed(c.Value().PlaybackSpeed)
}

// Position is the time of the playback now, as the player tells it; ok is false when the controller is disposed or its
// player is not open.
//
// Deviation: Flutter's position is a Future of a nullable Duration; here it is read at once (SPEC §12.10).
//
// video_player: lib/video_player.dart VideoPlayerController.position
func (c *VideoPlayerController) Position() (position time.Duration, ok bool) {
	if c.disposed || c.player == nil {
		return 0, false
	}
	return c.player.Position(), true
}

// SeekTo goes to the time, clamped to the video; the next Play goes on from there. Before the video is initialized it
// does nothing.
//
// video_player: lib/video_player.dart VideoPlayerController.seekTo
func (c *VideoPlayerController) SeekTo(position time.Duration) {
	if c.isDisposedOrNotInitialized() {
		return
	}
	position = min(max(position, 0), c.Value().Duration)
	c.player.SeekTo(position)
	c.updatePosition(position)
}

// SetVolume sets the volume of the sound, clamped to 0 (silent) to 1, on a linear scale.
//
// video_player: lib/video_player.dart VideoPlayerController.setVolume
func (c *VideoPlayerController) SetVolume(volume float64) {
	if c.disposed {
		return
	}
	v := c.Value()
	v.Volume = min(max(volume, 0), 1)
	c.setValue(v)
	c.applyVolume()
}

// SetPlaybackSpeed sets the speed of the playback; it must be above 0, and it panics with VideoPlaybackSpeedInvalid
// otherwise (pause instead). Which speeds a platform plays well differs: a browser mutes the sound far from 1.
//
// video_player: lib/video_player.dart VideoPlayerController.setPlaybackSpeed
func (c *VideoPlayerController) SetPlaybackSpeed(speed float64) {
	if !(speed > 0) {
		panic(errors.New(TagVideoPlaybackSpeedInvalid, "the playback speed must be above 0; pause the video instead of a speed of 0", "speed", speed))
	}
	if c.disposed {
		return
	}
	v := c.Value()
	v.PlaybackSpeed = speed
	c.setValue(v)
	c.applyPlaybackSpeed()
}

// SetCaptionOffset sets the offset of the time at which the caption of the position is read: a positive offset shows
// the captions of later in the video, a negative one those of earlier.
//
// video_player: lib/video_player.dart VideoPlayerController.setCaptionOffset
func (c *VideoPlayerController) SetCaptionOffset(offset time.Duration) {
	if c.disposed {
		return
	}
	v := c.Value()
	v.CaptionOffset = offset
	v.Caption = c.captionAt(v.Position, offset)
	c.setValue(v)
}

// ClosedCaptionFile is the captions of the video, or nil.
//
// video_player: lib/video_player.dart VideoPlayerController.closedCaptionFile
func (c *VideoPlayerController) ClosedCaptionFile() ClosedCaptionFile { return c.captionFile }

// SetClosedCaptionFile sets the captions of the video; nil removes them.
//
// video_player: lib/video_player.dart VideoPlayerController.setClosedCaptionFile
func (c *VideoPlayerController) SetClosedCaptionFile(file ClosedCaptionFile) {
	if c.disposed {
		return
	}
	c.captionFile, c.sortedCaptions = file, nil
	c.applyCaptionFile()
}

// applyCaptionFile sorts the captions by their start and sets the caption of the position.
func (c *VideoPlayerController) applyCaptionFile() {
	v := c.Value()
	if c.captionFile == nil {
		c.sortedCaptions = nil
		v.Caption = CaptionNone
		c.setValue(v)
		return
	}
	if c.sortedCaptions == nil {
		c.sortedCaptions = append([]Caption{}, c.captionFile.Captions()...)
		sort.SliceStable(c.sortedCaptions, func(i, j int) bool { return c.sortedCaptions[i].Start < c.sortedCaptions[j].Start })
	}
	v.Caption = c.captionAt(v.Position, v.CaptionOffset)
	c.setValue(v)
}

// captionAt is the caption shown at the position moved by the offset: a binary search of the sorted captions for one
// whose start and end include the time.
func (c *VideoPlayerController) captionAt(position, offset time.Duration) Caption {
	if c.captionFile == nil || c.sortedCaptions == nil {
		return CaptionNone
	}
	at := position + offset
	lo, hi := 0, len(c.sortedCaptions)-1
	for lo <= hi {
		mid := (lo + hi) / 2
		cand := c.sortedCaptions[mid]
		switch {
		case at < cand.Start:
			hi = mid - 1
		case at > cand.End:
			lo = mid + 1
		default:
			return cand
		}
	}
	return CaptionNone
}

// updatePosition sets the position, clamped to the duration (a player may tell a time a little past it), and the
// caption and the completion that follow from it.
func (c *VideoPlayerController) updatePosition(position time.Duration) {
	if c.disposed {
		return
	}
	v := c.Value()
	position = min(position, v.Duration)
	v.Position = position
	v.Caption = c.captionAt(position, v.CaptionOffset)
	v.IsCompleted = position == v.Duration
	c.setValue(v)
}

// The events of the player, on the UI thread.

func (c *VideoPlayerController) onReady(info platform.VideoInfo) {
	v := c.Value()
	v.Duration = info.Duration
	v.Size = ui.Size{Width: float64(info.Width), Height: float64(info.Height)}
	v.RotationCorrection = info.Rotation
	v.IsInitialized = true
	v.ErrorDescription, v.Err = "", nil
	v.IsCompleted = false
	c.setValue(v)
	c.answerInit(nil)
	c.applyLooping()
	c.applyVolume()
	c.applyPlayPause()
}

func (c *VideoPlayerController) onFrame(frame *ui.Image, at time.Duration) {
	if frame != nil { // nil: a player that keeps its frames (platform.VideoHostFrames) has a new one
		c.frame = frame
	}
	if c.textures != nil && c.playerID != UninitializedPlayerID {
		c.textures.MarkFrameAvailable(c.playerID)
		c.binding.Scheduler().ScheduleFrame()
	}
	if c.Value().IsPlaying {
		c.updatePosition(at)
	}
}

func (c *VideoPlayerController) onEnded() {
	// The player stops and stays on the last frame; the value is at the end.
	c.Pause()
	c.SeekTo(c.Value().Duration)
	v := c.Value()
	v.IsCompleted = true
	c.setValue(v)
}

func (c *VideoPlayerController) onPlaying(playing bool) {
	v := c.Value()
	v.IsPlaying = playing
	if playing {
		v.IsCompleted = false
	}
	c.setValue(v)
}

func (c *VideoPlayerController) onBuffering(buffering bool) {
	v := c.Value()
	v.IsBuffering = buffering
	c.setValue(v)
}

func (c *VideoPlayerController) onBuffered(ranges []platform.VideoRange) {
	v := c.Value()
	v.Buffered = make([]DurationRange, len(ranges))
	for i, r := range ranges {
		v.Buffered[i] = DurationRange{Start: r.Start, End: r.End}
	}
	c.setValue(v)
}

// String describes the controller.
//
// video_player: no counterpart
func (c *VideoPlayerController) String() string {
	return "VideoPlayerController(" + c.dataSourceType.String() + ", " + c.dataSource + ")"
}

// lifecycleObserver pauses the video while the app is paused and plays it again when the app comes back.
//
// video_player: lib/video_player.dart _VideoAppLifeCycleObserver
type lifecycleObserver struct {
	widgets.WidgetsBindingObserverBase
	c          *VideoPlayerController
	wasPlaying bool
}

// DidChangeAppLifecycleState implements widgets.WidgetsBindingObserver.
func (o *lifecycleObserver) DidChangeAppLifecycleState(state ui.AppLifecycleState) {
	switch state {
	case ui.AppLifecycleStatePaused:
		o.wasPlaying = o.c.Value().IsPlaying
		o.c.Pause()
	case ui.AppLifecycleStateResumed:
		if o.wasPlaying {
			o.c.Play()
		}
	}
}

// sink hands the events of the player to the UI thread, in order, and drops a frame that a newer one replaces before the
// UI thread took it, so that a slow frame does not queue the video's frames.
type sink struct {
	c    *VideoPlayerController
	post func(func())

	mu      sync.Mutex
	queue   []func()
	frame   *ui.Image // the frame of the last event in the queue, when it is a frame
	frameAt time.Duration
	lastIsF bool
	closed  bool
}

// close drops what is queued; nothing is handed over after it.
func (s *sink) close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.closed, s.queue = true, nil
}

// add queues an event and asks the UI thread to run the queue when it was empty.
func (s *sink) add(fn func()) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return
	}
	s.lastIsF = false
	s.enqueueLocked(fn)
}

func (s *sink) enqueueLocked(fn func()) {
	s.queue = append(s.queue, fn)
	if len(s.queue) == 1 {
		s.post(s.drain)
	}
}

// drain runs the queued events on the UI thread.
func (s *sink) drain() {
	s.mu.Lock()
	queue := s.queue
	s.queue, s.lastIsF = nil, false
	closed := s.closed
	s.mu.Unlock()
	for _, fn := range queue {
		if closed || s.c.disposed {
			return
		}
		fn()
	}
}

// Ready implements platform.VideoSink.
func (s *sink) Ready(info platform.VideoInfo) { s.add(func() { s.c.onReady(info) }) }

// Frame implements platform.VideoSink: a frame that comes right after another one that is still queued replaces it.
func (s *sink) Frame(frame *ui.Image, at time.Duration) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return
	}
	s.frame, s.frameAt = frame, at
	if s.lastIsF {
		return // the queued frame event reads the newest frame
	}
	s.lastIsF = true
	s.enqueueLocked(func() {
		s.mu.Lock()
		f, t := s.frame, s.frameAt
		s.mu.Unlock()
		s.c.onFrame(f, t)
	})
}

// Playing implements platform.VideoSink.
func (s *sink) Playing(playing bool) { s.add(func() { s.c.onPlaying(playing) }) }

// Buffering implements platform.VideoSink.
func (s *sink) Buffering(buffering bool) { s.add(func() { s.c.onBuffering(buffering) }) }

// Buffered implements platform.VideoSink.
func (s *sink) Buffered(ranges []platform.VideoRange) { s.add(func() { s.c.onBuffered(ranges) }) }

// Ended implements platform.VideoSink.
func (s *sink) Ended() { s.add(s.c.onEnded) }

// Failed implements platform.VideoSink.
func (s *sink) Failed(err error) { s.add(func() { s.c.fail(err) }) }

// The tags of the errors of package video.
const (
	// TagVideoOpenFailed is the tag of the error of a video that cannot be opened: a file or an asset that is not there,
	// a URL that does not answer, data that is no video (the metadata "platform", "source" and "reason").
	//
	// video_player: no counterpart
	TagVideoOpenFailed = platform.TagVideoOpenFailed
	// TagVideoUnsupported is the tag of the error of a video that the platform cannot play: its codec or container is
	// not one the platform's player has (the metadata "platform" and "codec", and "install" with what to install where
	// that helps), or the app has no player.
	//
	// video_player: no counterpart
	TagVideoUnsupported = platform.TagVideoUnsupported
	// TagVideoPlaybackFailed is the tag of the error of a playback that cannot go on (the metadata "platform" and
	// "reason").
	//
	// video_player: no counterpart
	TagVideoPlaybackFailed = platform.TagVideoPlaybackFailed
	// TagVideoPlaybackSpeedInvalid is the tag of the panic of SetPlaybackSpeed with a speed that is not above 0 (Flutter's
	// ArgumentError, a programmer error).
	//
	// video_player: no counterpart
	TagVideoPlaybackSpeedInvalid = "VideoPlaybackSpeedInvalid"
	// TagVideoRotationInvalid is the tag of the panic of a VideoPlayer, in debug builds, whose value's RotationCorrection
	// is not a multiple of 90 (a player that tells a wrong rotation).
	//
	// video_player: no counterpart
	TagVideoRotationInvalid = "VideoRotationInvalid"
)
