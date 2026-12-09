package main

import (
	"bytes"
	"context"
	"embed"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/glutter/audio"
	"github.com/rm4n0s/glutter/audio/mp3"
	"github.com/rm4n0s/glutter/audio/ogg"
	"github.com/rm4n0s/glutter/audio/wav"
)

// trackFS holds the tracks of the player, which internal/gentracks makes from numbers (go generate): they are public domain.
//
//go:embed tracks/*
var trackFS embed.FS

// track is a sound file that the player can play.
type track struct {
	// name is what the list shows: the title of an Ogg file, else the file's name.
	name string
	// kind is "MP3", "Ogg Vorbis", "Ogg Opus" or "WAV".
	kind string
	data []byte
}

// builtInTracks are the tracks that the program carries, in the order of the list.
func builtInTracks() ([]track, error) {
	var out []track
	for _, file := range []string{"morning-loop.ogg", "city-lights.mp3", "bells.wav"} {
		t, err := readTrack(file)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, nil
}

// readTrack reads a track that the program carries.
func readTrack(file string) (track, error) {
	data, err := trackFS.ReadFile("tracks/" + file)
	if err != nil {
		return track{}, errors.NewErr(tagTrackMissing, err).SetMetadata("file", file)
	}
	return newTrack(file, data), nil
}

// readTrackFile reads a track from a file of the file system.
func readTrackFile(path string) (track, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return track{}, errors.NewErr(tagReadFailed, err).SetMetadata("path", path)
	}
	return newTrack(path, data), nil
}

// newTrack makes the track of a file's bytes: its kind is found from its first bytes, its name from an Ogg file's TITLE or the
// file's name.
func newTrack(path string, data []byte) track {
	t := track{name: strings.TrimSuffix(filepath.Base(path), filepath.Ext(path)), kind: kindOf(data), data: data}
	if t.kind == kindOgg || t.kind == kindOpus {
		if a, err := ogg.NewDecoder(context.Background(), bytes.NewReader(data)); err == nil {
			if title := a.Tags().Get("TITLE"); title != "" {
				t.name = title
			}
		}
	}
	return t
}

// The kinds of file that the player reads.
const (
	kindMP3     = "MP3"
	kindOgg     = "Ogg Vorbis"
	kindOpus    = "Ogg Opus"
	kindWAV     = "WAV"
	kindUnknown = "unknown"
)

// kindOf finds the kind of a file from its first bytes: an ID3 tag or a frame's sync word, the capture pattern of an Ogg page (Opus
// when the packet of the first page is an OpusHead), or a RIFF header of a WAVE file.
func kindOf(data []byte) string {
	switch {
	case len(data) >= 12 && string(data[:4]) == "RIFF" && string(data[8:12]) == "WAVE":
		return kindWAV
	case len(data) >= 4 && string(data[:4]) == "OggS":
		if len(data) > 26 {
			if body := 27 + int(data[26]); len(data) >= body+8 && string(data[body:body+8]) == "OpusHead" {
				return kindOpus
			}
		}
		return kindOgg
	case len(data) >= 3 && string(data[:3]) == "ID3":
		return kindMP3
	case len(data) >= 2 && data[0] == 0xFF && data[1]&0xE0 == 0xE0:
		return kindMP3
	}
	return kindUnknown
}

// loop is the part of a track that a loop plays again: from start, length frames (0: to the end).
type loop struct{ start, length int64 }

// openTrack makes a decoder of a track and reads the loop that an Ogg file's LOOPSTART and LOOPLENGTH give. It fails with the
// decoder's error, or with AudioPlayerUnknownKind for a file of no kind the player reads.
func openTrack(ctx context.Context, t track) (audio.Decoder, loop, error) {
	r := bytes.NewReader(t.data)
	switch t.kind {
	case kindMP3:
		d, err := mp3.NewDecoder(ctx, r)
		if err != nil {
			return nil, loop{}, err
		}
		return d, loop{}, nil
	case kindOgg, kindOpus:
		d, err := ogg.NewDecoder(ctx, r)
		if err != nil {
			return nil, loop{}, err
		}
		var l loop
		l.start, _ = strconv.ParseInt(d.Tags().Get("LOOPSTART"), 10, 64)
		l.length, _ = strconv.ParseInt(d.Tags().Get("LOOPLENGTH"), 10, 64)
		if l.start < 0 || (d.Frames() >= 0 && l.start >= d.Frames()) {
			l = loop{}
		}
		return d, l, nil
	case kindWAV:
		d, err := wav.NewDecoder(ctx, r)
		if err != nil {
			return nil, loop{}, err
		}
		return d, loop{}, nil
	}
	return nil, loop{}, errors.New(tagUnknownKind, "the file is not an MP3, an Ogg Vorbis, an Ogg Opus or a WAV file", "track", t.name)
}

// ringFrames is how many frames the tap keeps: more than the stream decodes ahead (a quarter of a second) and the window of the
// spectrum, at 48 kHz.
const ringFrames = 1 << 15

// tap is a decoder that keeps the last frames it gave, mixed to one channel and indexed by their frame in the sound, so that the
// player can show what is played (Stream.Position says which frame that is). Its Read runs on the stream's goroutine; window runs
// on the UI thread; the ring is behind a mutex, and neither allocates.
type tap struct {
	audio.Decoder
	limit int64 // the end of the loop, where the stream goes back to its start; 0: none

	mu   sync.Mutex
	ring []float32
	next int64 // the frame of the sound that the next Read gives
	end  int64 // one after the last frame put in the ring
	eof  bool
}

func newTap(d audio.Decoder) *tap { return &tap{Decoder: d, ring: make([]float32, ringFrames)} }

func (t *tap) Read(out []float32) (int, error) {
	ch := t.Format().Channels
	if t.limit > 0 {
		// A loop shorter than the sound: the decoder gives io.EOF at the loop's end, which makes the stream seek back.
		t.mu.Lock()
		left := t.limit - t.next
		t.mu.Unlock()
		if left <= 0 {
			return 0, io.EOF
		}
		out = out[:min(int64(len(out)/ch), left)*int64(ch)]
	}
	n, err := t.Decoder.Read(out)
	t.mu.Lock()
	for i := 0; i < n; i++ {
		var v float32
		for c := 0; c < ch; c++ {
			v += out[i*ch+c]
		}
		t.ring[(t.next+int64(i))&(ringFrames-1)] = v / float32(ch)
	}
	t.next += int64(n)
	t.end = t.next
	if errors.Is(err, io.EOF) {
		t.eof = true
	}
	if t.limit > 0 && t.next >= t.limit && err == nil {
		err = io.EOF
	}
	t.mu.Unlock()
	return n, err
}

func (t *tap) SeekFrame(frame int64) error {
	if err := t.Decoder.SeekFrame(frame); err != nil {
		return err
	}
	t.mu.Lock()
	t.next, t.eof = frame, false
	t.mu.Unlock()
	return nil
}

// window copies the frames before the frame at into out (the oldest first), with zeros for those that the ring does not hold.
func (t *tap) window(at int64, out []float32) {
	t.mu.Lock()
	defer t.mu.Unlock()
	from := at - int64(len(out))
	for i := range out {
		f := from + int64(i)
		if f < 0 || f >= t.end || t.end-f > ringFrames {
			out[i] = 0
			continue
		}
		out[i] = t.ring[f&(ringFrames-1)]
	}
}

// ended says that the decoder gave its last frame (a sound that does not loop).
func (t *tap) ended() bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.eof
}

const (
	tagTrackMissing = "AudioPlayerTrackMissing"
	tagUnknownKind  = "AudioPlayerUnknownKind"
)
