package fake

import (
	"slices"
	"sync"
	"time"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/glutter/internal/fakeclock"
	"github.com/rm4n0s/glutter/internal/platform"
	"github.com/rm4n0s/glutter/ui"
)

// VideoSpec describes a video of the fake platform. The zero value is a video of 2 seconds, 64x48 pixels, 10 frames a
// second.
//
// Flutter: no counterpart
type VideoSpec struct {
	// Width and Height are the size of the frames; the default is 64x48.
	Width, Height int
	// Duration is the length of the video; the default is 2 seconds.
	Duration time.Duration
	// FPS is the number of frames a second; the default is 10.
	FPS int
	// Rotation is the rotation the player reports, in degrees.
	Rotation int
	// OpenDelay is how long, on the clock, the player takes to open the source; 0 opens it at once.
	OpenDelay time.Duration
	// Codec names the codec in the error of a video that is Unsupported.
	Codec string
	// Unsupported makes the player fail to open the video with VideoUnsupported.
	Unsupported bool
	// FailAt, when above 0, makes the playback fail with VideoPlaybackFailed when it reaches that time.
	FailAt time.Duration
}

// withDefaults fills in the defaults.
func (s VideoSpec) withDefaults() VideoSpec {
	if s.Width <= 0 {
		s.Width = 64
	}
	if s.Height <= 0 {
		s.Height = 48
	}
	if s.Duration <= 0 {
		s.Duration = 2 * time.Second
	}
	if s.FPS <= 0 {
		s.FPS = 10
	}
	return s
}

// frames is the number of frames of the video.
func (s VideoSpec) frames() int {
	return max(1, int((s.Duration*time.Duration(s.FPS)+time.Second-1)/time.Second))
}

// frameAt is the number of the frame shown at the time.
func (s VideoSpec) frameAt(at time.Duration) int {
	return min(s.frames()-1, max(0, int(at*time.Duration(s.FPS)/time.Second)))
}

// frameTime is the time of the frame with the number.
func (s VideoSpec) frameTime(n int) time.Duration {
	return time.Duration(n) * time.Second / time.Duration(s.FPS)
}

// Video is the video player of the fake platform (step 84.1): its videos are added by a test with Add, keyed by their
// source's URI, and their frames are pictures made from numbers (VideoFrame), which come on the clock, so that a widget
// test steps through a video with the fake clock.
//
// Flutter: no counterpart (video_player_platform_interface VideoPlayerPlatform)
type Video struct {
	mu      sync.Mutex
	clock   fakeclock.Clock
	specs   map[string]VideoSpec
	players []*VideoPlayer
}

var _ platform.Video = (*Video)(nil)

// NewVideo makes a fake player whose frames come on the clock.
//
// Flutter: no counterpart
func NewVideo(clock fakeclock.Clock) *Video {
	return &Video{clock: clock, specs: map[string]VideoSpec{}}
}

// Platform implements platform.Video: "test".
func (v *Video) Platform() string { return "test" }

// Add makes the video with the URI (an asset's key, a URL or a path) one that the player opens.
//
// Flutter: no counterpart
func (v *Video) Add(uri string, spec VideoSpec) {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.specs[uri] = spec.withDefaults()
}

// Players returns the players that Open made, in order, with the keptClosed newest of the closed ones, so that a long
// test does not keep every player it opened.
//
// Flutter: no counterpart
func (v *Video) Players() []*VideoPlayer {
	v.mu.Lock()
	defer v.mu.Unlock()
	return slices.Clone(v.players)
}

// Open implements platform.Video. A source of no kind fails at once with VideoOpenFailed; a URI that Add did not add
// fails with VideoOpenFailed, and an Unsupported video with VideoUnsupported, through the sink, after the OpenDelay of
// its spec.
func (v *Video) Open(src platform.VideoSource, sink platform.VideoSink) (platform.VideoPlayer, error) {
	if src.Kind == platform.VideoSourceUnspecified {
		return nil, errors.New(platform.TagVideoOpenFailed, "the source has no kind", "platform", "test", "source", src.URI, "reason", "no kind")
	}
	v.mu.Lock()
	spec, known := v.specs[src.URI]
	p := &VideoPlayer{clock: v.clock, sink: sink, src: src, spec: spec, known: known, volume: 1, speed: 1, shown: -1}
	v.players = append(v.forgetClosedLocked(), p)
	v.mu.Unlock()
	if spec.OpenDelay > 0 {
		p.timer = v.clock.AfterFunc(spec.OpenDelay, p.open)
	} else {
		p.open()
	}
	return p, nil
}

// keptClosed is how many closed players Players keeps.
const keptClosed = 16

// forgetClosedLocked returns the players without the closed ones older than the keptClosed newest; v.mu is held.
func (v *Video) forgetClosedLocked() []*VideoPlayer {
	closed := 0
	for _, p := range v.players {
		if p.isClosed() {
			closed++
		}
	}
	if closed <= keptClosed {
		return v.players
	}
	kept := v.players[:0]
	for _, p := range v.players {
		if p.isClosed() && closed > keptClosed {
			closed--
			continue
		}
		kept = append(kept, p)
	}
	clear(v.players[len(kept):])
	return kept
}

// OpenPlayers is the number of players that are not closed.
//
// Flutter: no counterpart
func (v *Video) OpenPlayers() int {
	v.mu.Lock()
	defer v.mu.Unlock()
	n := 0
	for _, p := range v.players {
		if !p.isClosed() {
			n++
		}
	}
	return n
}

// VideoPlayer is a player of the fake platform. A test reads what the app asked of it.
//
// Flutter: no counterpart
type VideoPlayer struct {
	mu    sync.Mutex
	clock fakeclock.Clock
	sink  platform.VideoSink
	src   platform.VideoSource
	spec  VideoSpec
	known bool

	ready, playing, looping, closed, failed bool
	volume, speed                           float64
	// base is the position when the playback last started or moved, since the clock's time.
	base  time.Duration
	since time.Time
	// shown is the number of the last frame given to the sink; -1 before the first.
	shown int
	timer fakeclock.Timer
	// plays counts the calls of Play, seeks the calls of SeekTo.
	plays, seeks int
}

// open reports the source open, with its first frame, or its error.
func (p *VideoPlayer) open() {
	if err := p.openSource(); err != nil {
		p.mu.Lock()
		closed := p.closed
		p.failed = true
		p.mu.Unlock()
		if !closed {
			p.sink.Failed(err)
		}
		return
	}
	p.mu.Lock()
	if p.closed {
		p.mu.Unlock()
		return
	}
	p.ready = true
	s := p.spec
	p.mu.Unlock()
	p.sink.Ready(platform.VideoInfo{Width: s.Width, Height: s.Height, Duration: s.Duration, Rotation: s.Rotation})
	p.show(0, true)
}

// openSource returns the error of a source that cannot be opened.
func (p *VideoPlayer) openSource() error {
	if !p.known {
		return errors.New(platform.TagVideoOpenFailed, "the test platform has no such video", "platform", "test", "source", p.src.URI, "reason", "not added")
	}
	if p.spec.Unsupported {
		return errors.New(platform.TagVideoUnsupported, "the test platform does not play the codec", "platform", "test", "codec", p.spec.Codec)
	}
	return nil
}

// positionLocked is the position now; p.mu is held.
func (p *VideoPlayer) positionLocked() time.Duration {
	if !p.playing {
		return p.base
	}
	return p.base + time.Duration(float64(p.clock.Now().Sub(p.since))*p.speed)
}

// show gives the sink the frame of the time, unless it is the frame shown last and force is false.
func (p *VideoPlayer) show(at time.Duration, force bool) {
	p.mu.Lock()
	n := p.spec.frameAt(at)
	if p.closed || (!force && n == p.shown) {
		p.mu.Unlock()
		return
	}
	p.shown = n
	s := p.spec
	p.mu.Unlock()
	p.sink.Frame(VideoFrame(n, s.Width, s.Height), s.frameTime(n))
}

// tick runs at the time of the next frame of a playback: it shows the frame, loops or ends at the end, fails at FailAt,
// and waits for the frame after.
func (p *VideoPlayer) tick() {
	p.mu.Lock()
	if p.closed || !p.playing {
		p.mu.Unlock()
		return
	}
	pos := p.positionLocked()
	s := p.spec
	if s.FailAt > 0 && pos >= s.FailAt {
		p.playing, p.failed, p.base = false, true, s.FailAt
		p.mu.Unlock()
		p.sink.Failed(errors.New(platform.TagVideoPlaybackFailed, "the test video fails here", "platform", "test", "reason", "FailAt", "at", s.FailAt.String()))
		return
	}
	ended := false
	if pos >= s.Duration {
		if p.looping {
			pos %= s.Duration
			p.base, p.since = pos, p.clock.Now()
		} else {
			pos, ended = s.Duration, true
			p.playing, p.base = false, s.Duration
		}
	}
	p.mu.Unlock()
	p.show(pos, false)
	if ended {
		p.sink.Ended()
		return
	}
	p.schedule()
}

// schedule waits for the time of the next frame of the playback.
func (p *VideoPlayer) schedule() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.timer != nil {
		p.timer.Stop()
		p.timer = nil
	}
	if p.closed || !p.playing {
		return
	}
	pos := p.positionLocked()
	next := min(p.spec.frameTime(p.spec.frameAt(pos)+1), p.spec.Duration)
	if p.spec.FailAt > 0 && p.spec.FailAt > pos {
		next = min(next, p.spec.FailAt)
	}
	wait := max(time.Duration(float64(next-pos)/p.speed), time.Nanosecond)
	p.timer = p.clock.AfterFunc(wait, p.tick)
}

// Play implements platform.VideoPlayer.
func (p *VideoPlayer) Play() {
	p.mu.Lock()
	p.plays++
	if p.closed || p.failed || !p.ready || p.playing {
		p.mu.Unlock()
		return
	}
	if p.base >= p.spec.Duration {
		p.base = 0
	}
	p.playing, p.since = true, p.clock.Now()
	pos := p.base
	p.mu.Unlock()
	p.show(pos, false)
	p.schedule()
}

// Pause implements platform.VideoPlayer.
func (p *VideoPlayer) Pause() {
	p.mu.Lock()
	if p.playing {
		p.base, p.playing = p.positionLocked(), false
	}
	if p.timer != nil {
		p.timer.Stop()
		p.timer = nil
	}
	p.mu.Unlock()
}

// SeekTo implements platform.VideoPlayer: it shows the frame of the time at once.
func (p *VideoPlayer) SeekTo(at time.Duration) {
	p.mu.Lock()
	p.seeks++
	if p.closed || !p.ready {
		p.mu.Unlock()
		return
	}
	p.base, p.since = min(max(at, 0), p.spec.Duration), p.clock.Now()
	pos := p.base
	p.mu.Unlock()
	p.show(pos, true)
	p.schedule()
}

// SetLooping implements platform.VideoPlayer.
func (p *VideoPlayer) SetLooping(looping bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.looping = looping
}

// SetVolume implements platform.VideoPlayer.
func (p *VideoPlayer) SetVolume(volume float64) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.volume = volume
}

// SetSpeed implements platform.VideoPlayer.
func (p *VideoPlayer) SetSpeed(speed float64) {
	p.mu.Lock()
	if p.playing {
		p.base, p.since = p.positionLocked(), p.clock.Now()
	}
	p.speed = speed
	p.mu.Unlock()
	p.schedule()
}

// Position implements platform.VideoPlayer.
func (p *VideoPlayer) Position() time.Duration {
	p.mu.Lock()
	defer p.mu.Unlock()
	return min(p.positionLocked(), p.spec.Duration)
}

// isClosed reports whether Close was called.
func (p *VideoPlayer) isClosed() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.closed
}

// Close implements platform.VideoPlayer.
func (p *VideoPlayer) Close() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.closed, p.playing = true, false
	if p.timer != nil {
		p.timer.Stop()
		p.timer = nil
	}
}

// VideoPlayerState is what a test reads of a fake player.
//
// Flutter: no counterpart
type VideoPlayerState struct {
	// Source is what the player opened.
	Source platform.VideoSource
	// Ready, Playing, Looping and Closed are the player's state.
	Ready, Playing, Looping, Closed bool
	// Volume and Speed are the last ones set.
	Volume, Speed float64
	// Position is the time of the playback now.
	Position time.Duration
	// Plays and Seeks count the calls of Play and SeekTo.
	Plays, Seeks int
}

// State returns the player's state.
//
// Flutter: no counterpart
func (p *VideoPlayer) State() VideoPlayerState {
	p.mu.Lock()
	defer p.mu.Unlock()
	return VideoPlayerState{
		Source: p.src, Ready: p.ready, Playing: p.playing, Looping: p.looping, Closed: p.closed,
		Volume: p.volume, Speed: p.speed, Position: min(p.positionLocked(), p.spec.Duration), Plays: p.plays, Seeks: p.seeks,
	}
}

// videoFrameBits is the number of squares that show the number of a frame.
const videoFrameBits = 8

// VideoFrame is the frame with the number n of a fake video, width x height pixels: its color comes from the number,
// and the top quarter shows the number's 8 bits, highest first, as squares, white for 1 and black for 0, which
// VideoFrameNumber reads back.
//
// Flutter: no counterpart
func VideoFrame(n, width, height int) *ui.Image {
	pix := make([]byte, 4*width*height)
	// A color for each number, apart from its neighbors.
	r, g, b := byte(60+(n*53)%160), byte(60+(n*97)%160), byte(60+(n*29)%160)
	band := max(1, height/4)
	for y := range height {
		for x := range width {
			i := 4 * (y*width + x)
			c := [3]byte{r, g, b}
			if y < band {
				bit := x * videoFrameBits / width
				if n>>(videoFrameBits-1-bit)&1 == 1 {
					c = [3]byte{255, 255, 255}
				} else {
					c = [3]byte{0, 0, 0}
				}
			}
			pix[i], pix[i+1], pix[i+2], pix[i+3] = c[0], c[1], c[2], 255
		}
	}
	return ui.NewImageFromRGBA(pix, width, height)
}

// VideoFrameNumber reads the number of a frame of VideoFrame from the pixels of the frame as they were drawn into the
// rectangle (x, y, width, height) of an RGBA image of stride bytes a row: the middle of each square of the top quarter.
// ok is false when a square is neither near white nor near black.
//
// Flutter: no counterpart
func VideoFrameNumber(pix []byte, stride, x, y, width, height int) (n int, ok bool) {
	band := max(1, height/4)
	cy := y + band/2
	for bit := range videoFrameBits {
		cx := x + (2*bit+1)*width/(2*videoFrameBits)
		i := cy*stride + 4*cx
		if i+2 >= len(pix) || i < 0 {
			return 0, false
		}
		v := (int(pix[i]) + int(pix[i+1]) + int(pix[i+2])) / 3
		switch {
		case v > 200:
			n = n<<1 | 1
		case v < 55:
			n <<= 1
		default:
			return 0, false
		}
	}
	return n, true
}
