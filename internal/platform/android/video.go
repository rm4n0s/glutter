package android

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/glutter/internal/platform"
)

// The operations of the activity's command call for the video players (step 84.4), done by VideoPlayers.java on a thread of its
// own, in order (securestore.go has 35 to 38). A is the number of the player.
const (
	// opVideoOpen: B is the kind of the source (videoSourceAsset, ...), S its fields (openFields).
	opVideoOpen = 39
	opVideoPlay = 40
	// opVideoPause has no more; the Java side answers with the position (videoEventPosition).
	opVideoPause = 41
	// opVideoSeek: B is the time in microseconds.
	opVideoSeek = 42
	// opVideoLoop: B is 1 to loop, 0 not to.
	opVideoLoop = 43
	// opVideoVolume: B is the volume in millionths.
	opVideoVolume = 44
	// opVideoSpeed: B is the speed in millionths.
	opVideoSpeed = 45
	// opVideoClose: the Java side releases the player; no event of it comes after.
	opVideoClose = 46
)

// The kinds of a source of opVideoOpen.
const (
	videoSourceAsset   = 1
	videoSourceNetwork = 2
	videoSourceFile    = 3
)

// The kinds of Native.videoEvent: A, B and C are numbers, the text is UTF-8.
const (
	// videoEventReady: A and B are the width and the height, C the duration in milliseconds, the text the rotation in degrees.
	videoEventReady = 1
	// videoEventPlaying: A is 1 when it plays, 0 when it does not.
	videoEventPlaying = 2
	// videoEventBuffering: A is 1 when it waits for data, 0 when it has enough.
	videoEventBuffering = 3
	// videoEventBuffered: A is the percent of the video buffered, B the duration in milliseconds.
	videoEventBuffered = 4
	// videoEventEnded: the video ended, and does not loop.
	videoEventEnded = 5
	// videoEventUnsupported: the text is the MIME type of a track that the phone has no decoder for ("" for a source whose video
	// track the extractor did not know).
	videoEventUnsupported = 6
	// videoEventOpenFailed and videoEventPlaybackFailed: A and B are MediaPlayer's what and extra, the text a Java exception.
	videoEventOpenFailed     = 7
	videoEventPlaybackFailed = 8
	// videoEventPosition: A is the position in milliseconds (after a pause, a seek or the end).
	videoEventPosition = 9
)

// The codes of MediaPlayer's errors (what, and the extra of MEDIA_ERROR_UNKNOWN).
const (
	mediaErrorUnknown     = 1
	mediaErrorServerDied  = 100
	mediaErrorIO          = -1004
	mediaErrorMalformed   = -1007
	mediaErrorUnsupported = -1010
	mediaErrorTimedOut    = -110
)

// mediaErrorReason names a code of MediaPlayer's errors.
func mediaErrorReason(what, extra int64) string {
	for _, c := range []int64{extra, what} {
		switch c {
		case mediaErrorServerDied:
			return "the media server died"
		case mediaErrorIO:
			return "the source could not be read"
		case mediaErrorMalformed:
			return "the data is malformed"
		case mediaErrorUnsupported:
			return "the phone cannot play it"
		case mediaErrorTimedOut:
			return "the source timed out"
		}
	}
	return "MediaPlayer error " + strconv.FormatInt(what, 10) + " " + strconv.FormatInt(extra, 10)
}

// openFields is the text of opVideoOpen: fields, each a four-byte big-endian length and its bytes; the name and the bytes of an
// asset, the URL and the names and values of its headers (in order), or the path of a file.
func openFields(src platform.VideoSource) []byte {
	out := appendFields(nil, src.URI)
	switch src.Kind {
	case platform.VideoSourceAsset:
		out = binary.BigEndian.AppendUint32(out, uint32(len(src.Data)))
		out = append(out, src.Data...)
	case platform.VideoSourceNetwork:
		keys := make([]string, 0, len(src.HTTPHeaders))
		for k := range src.HTTPHeaders {
			keys = append(keys, k)
		}
		slices.Sort(keys)
		for _, k := range keys {
			out = appendFields(out, k, src.HTTPHeaders[k])
		}
	}
	return out
}

// Video is the video player of an Android app: a MediaPlayer for each video, which decodes it and plays its sound, with its
// picture going to an ImageReader whose images Go converts into frames (VideoPlayers.java, SPEC §34.3).
//
// Flutter: no counterpart (video_player_android AndroidVideoPlayer)
type Video struct {
	b *bridge
	h host
}

var _ platform.Video = (*Video)(nil)

// Platform implements platform.Video.
func (v *Video) Platform() string { return "android" }

// Open implements platform.Video.
func (v *Video) Open(src platform.VideoSource, sink platform.VideoSink) (platform.VideoPlayer, error) {
	var kind int64
	switch src.Kind {
	case platform.VideoSourceAsset:
		kind = videoSourceAsset
	case platform.VideoSourceNetwork:
		kind = videoSourceNetwork
	case platform.VideoSourceFile:
		kind = videoSourceFile
		if !filepath.IsAbs(src.URI) {
			return nil, errors.New(platform.TagVideoOpenFailed, "the path of the video is not absolute", "platform", "android",
				"reason", "relative path", "path", src.URI)
		}
		if _, err := os.Stat(src.URI); err != nil {
			return nil, errors.NewErr(platform.TagVideoOpenFailed, err).SetMetadata("platform", "android", "path", src.URI)
		}
	default:
		return nil, errors.New(platform.TagVideoOpenFailed, "the source has no kind", "platform", "android", "reason", "source")
	}
	p := &videoPlayer{v: v, sink: sink, bt709: true}
	p.id = v.b.addVideoPlayer(p)
	v.h.Command(command{Op: opVideoOpen, A: int64(p.id), B: kind, S: string(openFields(src))})
	return p, nil
}

// videoPlayers is the table of the players of the process, which the events of the Java side find by number.
type videoPlayers struct {
	mu      sync.Mutex
	next    int
	players map[int]*videoPlayer
}

func (b *bridge) addVideoPlayer(p *videoPlayer) int {
	b.videos.mu.Lock()
	defer b.videos.mu.Unlock()
	if b.videos.players == nil {
		b.videos.players = map[int]*videoPlayer{}
	}
	b.videos.next++
	b.videos.players[b.videos.next] = p
	return b.videos.next
}

func (b *bridge) removeVideoPlayer(id int) {
	b.videos.mu.Lock()
	defer b.videos.mu.Unlock()
	delete(b.videos.players, id)
}

func (b *bridge) videoPlayer(id int) *videoPlayer {
	b.videos.mu.Lock()
	defer b.videos.mu.Unlock()
	return b.videos.players[id]
}

// videoEvent is Native.videoEvent, on the thread of the players.
func (b *bridge) videoEvent(id, kind int, x, y, z int64, text string) {
	if p := b.videoPlayer(id); p != nil {
		p.onEvent(kind, x, y, z, text)
	}
}

// videoFrame is Native.videoFrame, on the thread of the players: the planes are the image's, valid during the call only.
func (b *bridge) videoFrame(id int, at time.Duration, planes yuvPlanes) {
	p := b.videoPlayer(id)
	if p == nil {
		return
	}
	img := planes.rgba(p.colors())
	if img == nil {
		return
	}
	p.setPosition(at, -1)
	p.tell(func(s platform.VideoSink) { s.Frame(img, at) })
}

// videoPlayer is one video of Video.
type videoPlayer struct {
	v    *Video
	id   int
	sink platform.VideoSink

	mu     sync.Mutex // the sink's calls with closed
	closed bool
	opened bool
	bt709  bool

	posMu    sync.Mutex
	position time.Duration
	seeks    int64
}

var _ platform.VideoPlayer = (*videoPlayer)(nil)

// tell calls fn with the sink unless the player is closed, one call at a time.
func (p *videoPlayer) tell(fn func(platform.VideoSink)) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.closed {
		fn(p.sink)
	}
}

func (p *videoPlayer) colors() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.bt709
}

// send gives the Java side a command of this player unless it is closed.
func (p *videoPlayer) send(op int, b int64) {
	p.mu.Lock()
	closed := p.closed
	p.mu.Unlock()
	if !closed {
		p.v.h.Command(command{Op: op, A: int64(p.id), B: b})
	}
}

// Play implements platform.VideoPlayer.
func (p *videoPlayer) Play() { p.send(opVideoPlay, 0) }

// Pause implements platform.VideoPlayer.
func (p *videoPlayer) Pause() { p.send(opVideoPause, 0) }

// SeekTo implements platform.VideoPlayer.
func (p *videoPlayer) SeekTo(at time.Duration) {
	p.posMu.Lock()
	p.seeks++
	p.position = at
	p.posMu.Unlock()
	p.send(opVideoSeek, at.Microseconds())
}

// SetLooping implements platform.VideoPlayer.
func (p *videoPlayer) SetLooping(looping bool) {
	var b int64
	if looping {
		b = 1
	}
	p.send(opVideoLoop, b)
}

// SetVolume implements platform.VideoPlayer.
func (p *videoPlayer) SetVolume(volume float64) {
	p.send(opVideoVolume, int64(min(max(volume, 0), 1)*1e6))
}

// SetSpeed implements platform.VideoPlayer.
func (p *videoPlayer) SetSpeed(speed float64) {
	if speed > 0 {
		p.send(opVideoSpeed, int64(speed*1e6))
	}
}

// Position implements platform.VideoPlayer: the position of the last frame, pause, seek or end.
func (p *videoPlayer) Position() time.Duration {
	p.posMu.Lock()
	defer p.posMu.Unlock()
	return p.position
}

// setPosition keeps a position of the Java side, unless a seek came after seeks was read (-1: the seeks now).
func (p *videoPlayer) setPosition(at time.Duration, seeks int64) {
	p.posMu.Lock()
	defer p.posMu.Unlock()
	if seeks < 0 || p.seeks == seeks {
		p.position = at
	}
}

// Close implements platform.VideoPlayer: the sink is not called after it returns, and the Java side releases the player.
func (p *videoPlayer) Close() {
	p.mu.Lock()
	if p.closed {
		p.mu.Unlock()
		return
	}
	p.closed = true
	p.mu.Unlock()
	p.v.b.removeVideoPlayer(p.id)
	p.v.h.Command(command{Op: opVideoClose, A: int64(p.id)})
}

// onEvent is an event of the Java side.
func (p *videoPlayer) onEvent(kind int, x, y, z int64, text string) {
	switch kind {
	case videoEventReady:
		rotation, _ := strconv.Atoi(text)
		info := platform.VideoInfo{Width: int(x), Height: int(y), Duration: time.Duration(z) * time.Millisecond, Rotation: rotation}
		p.mu.Lock()
		p.opened = true
		// The test videos and most others are BT.601 below 720 lines and BT.709 from there (what MediaCodec gives its images).
		p.bt709 = info.Height >= 720
		p.mu.Unlock()
		p.tell(func(s platform.VideoSink) { s.Ready(info) })
	case videoEventPlaying:
		p.tell(func(s platform.VideoSink) { s.Playing(x != 0) })
	case videoEventBuffering:
		p.tell(func(s platform.VideoSink) { s.Buffering(x != 0) })
	case videoEventBuffered:
		end := time.Duration(y) * time.Millisecond * time.Duration(min(max(x, 0), 100)) / 100
		p.tell(func(s platform.VideoSink) { s.Buffered([]platform.VideoRange{{Start: 0, End: end}}) })
	case videoEventEnded:
		p.tell(func(s platform.VideoSink) { s.Ended() })
	case videoEventPosition:
		p.posMu.Lock()
		seeks := p.seeks
		p.posMu.Unlock()
		p.setPosition(time.Duration(x)*time.Millisecond, seeks)
	case videoEventUnsupported:
		err := errors.New(platform.TagVideoUnsupported, "the phone has no decoder of the video", "platform", "android", "codec", text)
		p.tell(func(s platform.VideoSink) { s.Failed(err) })
	case videoEventOpenFailed:
		reason := text
		if reason == "" {
			reason = mediaErrorReason(x, y)
		}
		err := errors.New(platform.TagVideoOpenFailed, "the video could not be opened", "platform", "android", "reason", reason,
			"what", x, "extra", y)
		p.tell(func(s platform.VideoSink) { s.Failed(err) })
	case videoEventPlaybackFailed:
		err := errors.New(platform.TagVideoPlaybackFailed, "the video could not be played", "platform", "android",
			"reason", mediaErrorReason(x, y), "what", x, "extra", y)
		p.tell(func(s platform.VideoSink) { s.Failed(err) })
	}
}
