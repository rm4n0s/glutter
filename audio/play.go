package audio

import (
	"io"
	"sync"
	"time"

	"github.com/rm4n0s/errors"
)

// Decoder is a source of sound that is decoded as it is asked for: a file of music is minutes of samples, too many to hold whole
// on a phone or in a page, so Device.Play reads a decoder a little ahead of the device instead. The packages audio/wav,
// audio/mp3 and audio/ogg make decoders; an app may write its own.
//
// Read, SeekFrame and Close are called on a goroutine of the stream that plays the decoder, one call at a time, never on the UI
// thread.
//
// Flutter: no counterpart
type Decoder interface {
	// Format returns the format of the samples that Read gives. It does not change.
	Format() Format
	// Read decodes the next frames into out, interleaved float32 samples from -1 to 1, and returns how many frames it wrote: whole
	// frames, at most len(out)/Channels, and at least one unless it returns an error. At the end it returns io.EOF (with the last
	// frames or with none).
	Read(out []float32) (frames int, err error)
	// SeekFrame makes the next Read begin at a frame, counted from 0. (A method named Seek would have to be io.Seeker's.)
	SeekFrame(frame int64) error
	// Frames returns the number of frames of the sound, or -1 when it is not known.
	Frames() int64
	// Close lets go of what the decoder holds (a file it reads, for one).
	Close() error
}

// PlayOpts are the options of Device.Play.
//
// Flutter: no counterpart
type PlayOpts struct {
	// Ahead is how much sound the stream keeps decoded ahead of the device; the default is a quarter of a second. Less keeps less
	// memory and plays a change sooner; more bears a slower goroutine. It is at least 20 ms.
	Ahead time.Duration
	// Loop plays the sound again from LoopStart each time it ends, with no gap.
	Loop bool
	// LoopStart is the frame that a loop begins again at; 0 is the start of the sound.
	LoopStart int64
	// StartFrame is the frame of the decoder that the sound starts at: Play's goroutine seeks the decoder there before it reads,
	// and an error of that seek goes to OnError like any other error of the decoder. 0 starts where the decoder is, which for a
	// decoder just made is its first frame. Stream.Position counts from it.
	StartFrame int64
	// OnError is called on the UI thread with an error of the decoder, after which the stream plays what it has and gets no more;
	// nil reports the error to the binding's error reporter.
	OnError func(err error)
}

// The limits of PlayOpts.Ahead.
const (
	defaultAhead = 250 * time.Millisecond
	minAhead     = 20 * time.Millisecond
	// readFrames is the most frames that one Read of a decoder is asked for.
	readFrames = 4096
)

// Play plays a decoder on a playback device: it makes a stream of the decoder's format, and a goroutine of the stream reads the
// decoder ahead of the device (PlayOpts.Ahead) and puts what it reads. The stream has the gain, the speed and Clear of any stream,
// and no Put. The stream owns the decoder: it closes it when the sound ends (a sound that does not loop) or fails, or when the
// stream or its device is closed; Close of the stream returns once the goroutine has ended. A steady playback allocates nothing.
// It panics with AudioFormatUnsupported when the decoder's format is outside the limits or the device records, and with
// MultipleOptions when more than one PlayOpts is given.
//
// Flutter: no counterpart
func (d *Device) Play(dec Decoder, opts ...PlayOpts) *Stream {
	if len(opts) > 1 {
		panic(errors.New(tagMultipleOptions, "Play takes at most one PlayOpts", "count", len(opts)))
	}
	var o PlayOpts
	if len(opts) == 1 {
		o = opts[0]
	}
	format := dec.Format()
	if !format.Valid() || d.kind != Playback {
		panic(errors.New(TagFormatUnsupported, "a decoder is played on a playback device, in a format with a rate from 1000 to 768000 and 1 to 8 channels", "rate", format.Rate, "channels", format.Channels, "kind", d.kind.String()))
	}
	ahead := o.Ahead
	if ahead == 0 {
		ahead = defaultAhead
	}
	ahead = max(ahead, minAhead)
	p := &player{
		dec:   dec,
		opts:  o,
		ahead: max(format.Frames(ahead), 1),
		wake:  make(chan struct{}, 1),
		stop:  make(chan struct{}),
		done:  make(chan struct{}),
		buf:   make([]float32, min(format.Frames(ahead), readFrames)*format.Channels+format.Channels),
	}
	st := d.addStreamWith(format, nil, p)
	st.mu.Lock()
	st.mark(o.StartFrame)
	st.mu.Unlock()
	work := errors.Async(func() error { return st.play() })
	go func() {
		defer close(p.done)
		if err := work(); err != nil {
			report := o.OnError
			if report == nil {
				report = d.sys.report
			}
			if report != nil {
				d.sys.post(func() { report(err) })
			}
		}
	}()
	return st
}

// player is what a stream made by Play keeps of its decoder.
type player struct {
	dec  Decoder
	opts PlayOpts
	// ahead is PlayOpts.Ahead in frames of the decoder's format: the goroutine fills the stream to it, and the audio thread wakes
	// the goroutine when less than half of it is left.
	ahead int
	// wake is sent to by the audio thread, without waiting; stop is closed by Close; done is closed when the goroutine has ended.
	wake, stop, done chan struct{}
	stopOnce         sync.Once
	// buf is where Read writes, made once.
	buf []float32
}

// end stops the goroutine of a stream made by Play and waits for it. It is called without the lock of the stream.
func (p *player) end() {
	p.stopOnce.Do(func() { close(p.stop) })
	<-p.done
}

// play is the goroutine of a stream made by Play: it reads the decoder into the stream until the sound ends, the decoder fails or
// the stream is closed, and closes the decoder.
func (st *Stream) play() error {
	err := st.feed()
	if cerr := st.player.dec.Close(); err == nil {
		err = cerr
	}
	return err
}

// feed keeps the stream filled from the decoder; it returns nil when the sound ends or the stream is closed.
func (st *Stream) feed() error {
	p, ch := st.player, st.format.Channels
	if p.opts.StartFrame > 0 {
		if err := p.dec.SeekFrame(p.opts.StartFrame); err != nil {
			return err
		}
	}
	// read says whether a frame was read since the start or the last seek of a loop, so that a loop over no frames ends.
	read := false
	for {
		for {
			st.mu.Lock()
			closed, room := st.closed, p.ahead-st.conv.QueuedFrames()
			st.mu.Unlock()
			if closed {
				return nil
			}
			if room <= 0 {
				break
			}
			n, err := p.dec.Read(p.buf[:min(room, len(p.buf)/ch)*ch])
			if n > 0 {
				read = true
				st.mu.Lock()
				if !st.closed {
					st.queue(p.buf[:n*ch])
				}
				st.mu.Unlock()
			}
			switch {
			case err == nil && n == 0:
				return errors.New(TagDecoderStalled, "Read of the decoder returned no frames and no error")
			case err == nil:
				continue
			case !errors.Is(err, io.EOF):
				return err
			case !p.opts.Loop:
				st.Flush()
				return nil
			case !read:
				return errors.New(TagLoopEmpty, "the loop of the sound has no frames", "loopStart", p.opts.LoopStart, "frames", p.dec.Frames())
			}
			if err := p.dec.SeekFrame(p.opts.LoopStart); err != nil {
				return err
			}
			st.mu.Lock()
			st.mark(p.opts.LoopStart)
			st.mu.Unlock()
			read = false
		}
		select {
		case <-p.wake:
		case <-p.stop:
			return nil
		}
	}
}

// The tags of the errors of Play.
const (
	// TagDecoderStalled is the tag of the error of a decoder whose Read returned no frames and no error, which would make the
	// stream ask it again and again.
	//
	// Flutter: no counterpart
	TagDecoderStalled = "AudioDecoderStalled"
	// TagLoopEmpty is the tag of the error of a stream that loops over no frames: PlayOpts.LoopStart is at or past the end of the
	// sound, or the decoder gives nothing.
	//
	// Flutter: no counterpart
	TagLoopEmpty = "AudioLoopEmpty"
)
