// Code ported from dr_mp3.h of dr_libs (public domain or MIT-0, third_party/dr_libs/LICENSE): the stream around the frame
// decoder (drmp3_init_internal with the tags at the end and at the start and the Xing, Info and LAME headers,
// drmp3_decode_next_frame_ex__callbacks, drmp3_read_pcm_frames_raw, drmp3_seek_to_start_of_stream). Changed: translated to Go over
// an io.ReadSeeker, with errors for a reader that fails; the Xing header is read from the frame's own header (dr_mp3 reads it from
// where the data of the call began, which is the same unless bytes were skipped before the first frame); a frame of another
// rate or channel count ends the stream; and the seek is ours (seekFrame): dr_mp3 has a table of seek points that a whole scan of
// the file makes, and this one is made of the frames as they are read.

package mp3

import (
	"context"
	"io"
	"sort"

	"github.com/rm4n0s/errors"
)

const (
	// minDataChunkSize is the least that is kept in the buffer when there is more: minimp3 asks for 16 KB at a time.
	minDataChunkSize = 16384
	dataChunkSize    = minDataChunkSize * 4
	// seekLeadingFrames is how many frames a seek decodes before the one asked for, enough to fill the bit reservoir (511
	// bytes) at 32 kbit/s, and markStride how many frames there are between two marks of the seek table.
	seekLeadingFrames = 16
	markStride        = 4
	// lameDecoderDelay is the delay of the decoder that LAME counts in the delay of its header (528 + 1, as dr_mp3 and ffmpeg).
	lameDecoderDelay = 528 + 1
)

// mark is a frame where decoding can begin again: off is where the read of the frame began in the file and pcm the index of
// its first sample, counted with the delay.
type mark struct {
	off, pcm int64
}

// stream reads the frames of an MP3 file and gives their samples, without the encoder's delay and padding (drmp3).
type stream struct {
	src io.ReadSeeker
	// ctx ends the reads while the header is read (nil after).
	ctx context.Context
	dec frameDecoder

	// data holds the bytes read and not yet decoded: size of them from consumed.
	data           []byte
	consumed, size int
	// cursor is the offset in the file after the last byte read, length the end of the frames (the tags at the end are not
	// read; -1 when not known), start the offset of the first frame of samples.
	cursor, length, start int64
	atEnd                 bool

	// pcm holds the samples of the frame decoded last: consumedInFrame frames of it read and remainingInFrame left.
	pcm                               [maxSamplesPerFrame]float32
	frameChannels, frameRate          int
	consumedInFrame, remainingInFrame int

	// format of the first frame.
	channels, rate int
	version        Version
	layer, bitrate int

	// current is the index of the next sample, counted with the delay; total is the number of samples of the file with the
	// delay and the padding (from the Xing or Info header; -1 when not known).
	current, delay, padding, total int64

	// marks is the seek table: one frame in markStride, in the order of the file, as far as it was read. outFrames counts the
	// frames of samples since the start while linear is true (it is false while a seek decodes the frames before a mark).
	marks     []mark
	outFrames int64
	linear    bool
}

// newStream reads the start of an MP3 file: the tags at the end (to know where the frames end), an ID3v2 tag at the start, the
// first frame, and the Xing or Info header with LAME's delay and padding when the first frame is one (drmp3_init_internal).
func newStream(ctx context.Context, r io.ReadSeeker) (*stream, error) {
	s := &stream{src: r, ctx: ctx, length: -1, total: -1, linear: true, data: make([]byte, dataChunkSize)}
	if err := s.trailingTags(); err != nil {
		return nil, err
	}

	// An ID3v2 tag.
	var header [10]byte
	n, err := s.readAt(header[:], 0)
	if err != nil {
		return nil, err
	}
	if n < len(header) {
		return nil, errors.New(TagInvalid, "the file is too short", "reason", "fewer than 10 bytes", "bytes", n)
	}
	if header[0] == 'I' && header[1] == 'D' && header[2] == '3' {
		tagSize := int64(header[6]&0x7F)<<21 | int64(header[7]&0x7F)<<14 | int64(header[8]&0x7F)<<7 | int64(header[9]&0x7F)
		if header[5]&0x10 != 0 { // a footer
			tagSize += 10
		}
		s.start = 10 + tagSize
	}
	if err := s.seekTo(s.start); err != nil {
		return nil, err
	}

	// The first frame, which may be a Xing or Info header instead of samples.
	first, info, frame, err := s.decodeNextFrame()
	if err != nil {
		return nil, err
	}
	if first == 0 {
		return nil, errors.New(TagInvalid, "no MP3 frame", "reason", "no frame was found", "from", s.start)
	}
	s.setFormat(info, frame)
	if frames, bytes, vbr, ok := s.xing(frame); ok {
		// The header is not samples: the samples start after it, with a decoder that starts there.
		s.remainingInFrame = 0
		s.start = s.cursor - int64(s.size)
		s.dec.reset()
		s.marks, s.outFrames = s.marks[:0], 0
		// The format is that of the first frame of samples (LAME writes its header at a bit rate that holds it, which is not
		// that of the file), which the first read then takes.
		n, info, frame, err := s.decodeNextFrame()
		if err != nil {
			return nil, err
		}
		if n > 0 {
			s.setFormat(info, frame)
		}
		if frames >= 0 {
			s.total = frames * int64(first)
			if vbr && bytes > 0 && frames > 0 {
				// The average rate of a file whose frames have rates of their own.
				s.bitrate = int((bytes*8*int64(s.rate)/(frames*int64(first)) + 500) / 1000)
			}
		}
	}
	s.ctx = nil
	return s, nil
}

// setFormat takes the format of the file from a frame.
func (s *stream) setFormat(info frameInfo, frame []byte) {
	s.channels, s.rate, s.layer, s.bitrate = info.channels, info.sampleRate, info.layer, info.bitrateKbps
	switch {
	case hdrTestMPEG1(frame):
		s.version = Version1
	case hdrTestNotMPEG25(frame):
		s.version = Version2
	default:
		s.version = Version25
	}
}

// trailingTags finds the end of the frames: before an ID3v1 tag, an APE tag and a Lyrics3v2 tag at the end of the file, in a loop
// because a tag can be before another.
func (s *stream) trailingTags() error {
	end, err := s.src.Seek(0, io.SeekEnd)
	if err != nil {
		return errors.NewErr(TagReadFailed, err).SetMetadata("while", "the end of the file")
	}
	streamLen := end
	for {
		before := streamLen
		if streamLen > 128 {
			var id3 [3]byte
			if n, err := s.readAt(id3[:], streamLen-128); err != nil {
				return err
			} else if n == 3 && string(id3[:]) == "TAG" {
				streamLen -= 128
			}
		}
		if streamLen > 32 {
			var ape [32]byte
			if n, err := s.readAt(ape[:], streamLen-32); err != nil {
				return err
			} else if n == 32 && string(ape[:8]) == "APETAGEX" {
				version := uint32(ape[8]) | uint32(ape[9])<<8 | uint32(ape[10])<<16 | uint32(ape[11])<<24
				tagSize := uint32(ape[12]) | uint32(ape[13])<<8 | uint32(ape[14])<<16 | uint32(ape[15])<<24
				// The size has the footer and not the header of APEv2.
				total := int64(tagSize)
				if version >= 2000 && ape[23]&0x80 != 0 {
					total += 32
				}
				if tagSize >= 32 && total < streamLen {
					streamLen -= total
				}
			}
		}
		if streamLen > 15 {
			var footer [15]byte
			if n, err := s.readAt(footer[:], streamLen-15); err != nil {
				return err
			} else if n == 15 && string(footer[6:]) == "LYRICS200" {
				// The six digits are the size of the header and the fields, without the footer.
				tagSize, i := int64(0), 0
				for ; i < 6 && footer[i] >= '0' && footer[i] <= '9'; i++ {
					tagSize = tagSize*10 + int64(footer[i]-'0')
				}
				total := tagSize + 15
				if i == 6 && tagSize >= 11 && total < streamLen {
					var header [11]byte
					if n, err := s.readAt(header[:], streamLen-total); err != nil {
						return err
					} else if n == 11 && string(header[:]) == "LYRICSBEGIN" {
						streamLen -= total
					}
				}
			}
		}
		if streamLen == before {
			break
		}
	}
	s.length = streamLen
	return nil
}

// xing reads a Xing or Info header in the first frame: the number of frames and of bytes it gives (-1 when it gives none), and
// the delay and padding of LAME's header after it. vbr says that it is a Xing header (of a file of variable bit rate; Info is
// the same header in a file of constant rate) and ok that the frame is such a header.
func (s *stream) xing(frame []byte) (frames, bytes int64, vbr, ok bool) {
	var bs bitStream
	bs.init(frame[hdrSize:], len(frame)-hdrSize)
	if hdrIsCRC(frame) {
		bs.getBits(16)
	}
	var gr [4]grInfo
	if l3ReadSideInfo(&bs, gr[:], frame) < 0 {
		return 0, 0, false, false
	}
	p := hdrSize + bs.pos/8
	if len(frame) < p+8 {
		return 0, 0, false, false
	}
	isXing, isInfo := string(frame[p:p+4]) == "Xing", string(frame[p:p+4]) == "Info"
	if !isXing && !isInfo {
		return 0, 0, false, false
	}
	flags := frame[p+7]
	p += 8
	frames, bytes = -1, -1
	be32 := func(b []byte) int64 { return int64(b[0])<<24 | int64(b[1])<<16 | int64(b[2])<<8 | int64(b[3]) }
	if flags&0x01 != 0 { // FRAMES
		if len(frame) < p+4 {
			return frames, bytes, isXing, false
		}
		frames = be32(frame[p:])
		p += 4
	}
	if flags&0x02 != 0 { // BYTES
		if len(frame) < p+4 {
			return frames, bytes, isXing, false
		}
		bytes = be32(frame[p:])
		p += 4
	}
	if flags&0x04 != 0 { // TOC
		if len(frame) < p+100 {
			return frames, bytes, isXing, false
		}
		p += 100
	}
	if flags&0x08 != 0 { // SCALE
		if len(frame) < p+4 {
			return frames, bytes, isXing, false
		}
		p += 4
	}
	// LAME's header: the delay and the padding of the encoder, 12 bits each, 21 bytes into it.
	if len(frame) < p+1 {
		return frames, bytes, isXing, false
	}
	if frame[p] != 0 {
		if len(frame) < p+36 {
			return frames, bytes, isXing, false
		}
		p += 21
		s.delay = (int64(frame[p])<<4 | int64(frame[p+1])>>4) + lameDecoderDelay
		s.padding = max(int64(frame[p+1]&0xF)<<8|int64(frame[p+2])-lameDecoderDelay, 0)
	}
	return frames, bytes, isXing, true
}

// readAt reads p at an offset of the file and returns how much of it there was.
func (s *stream) readAt(p []byte, off int64) (int, error) {
	if err := s.seekTo(off); err != nil {
		return 0, err
	}
	n, err := s.readFull(p)
	s.cursor += int64(n)
	return n, err
}

// seekTo moves the reader to an offset.
func (s *stream) seekTo(off int64) error {
	if _, err := s.src.Seek(off, io.SeekStart); err != nil {
		return errors.NewErr(TagReadFailed, err).SetMetadata("while", "a seek", "offset", off)
	}
	s.cursor = off
	return nil
}

// readFull reads p, or as much of it as the file has.
func (s *stream) readFull(p []byte) (int, error) {
	n := 0
	for n < len(p) {
		if s.ctx != nil {
			if err := s.ctx.Err(); err != nil {
				return n, errors.NewErr(TagReadFailed, err).SetMetadata("while", "the header")
			}
		}
		m, err := s.src.Read(p[n:])
		n += m
		if errors.Is(err, io.EOF) {
			return n, nil
		}
		if err != nil {
			return n, errors.NewErr(TagReadFailed, err).SetMetadata("while", "the frames", "offset", s.cursor+int64(n))
		}
		if m == 0 {
			// A reader that gives nothing and no error ends the file, as one that gives io.EOF.
			return n, nil
		}
	}
	return n, nil
}

// readClamped reads into p up to the end of the frames (drmp3__on_read_clamped).
func (s *stream) readClamped(p []byte) (int, error) {
	if s.length >= 0 {
		p = p[:max(min(int64(len(p)), s.length-s.cursor), 0)]
	}
	if len(p) == 0 {
		return 0, nil
	}
	n, err := s.readFull(p)
	s.cursor += int64(n)
	return n, err
}

// fill moves the bytes not yet decoded to the start of the buffer and reads after them, growing the buffer when it is full.
func (s *stream) fill() (int, error) {
	copy(s.data, s.data[s.consumed:s.consumed+s.size])
	s.consumed = 0
	if s.size == len(s.data) {
		grown := make([]byte, len(s.data)+dataChunkSize)
		copy(grown, s.data[:s.size])
		s.data = grown
	}
	n, err := s.readClamped(s.data[s.size:])
	s.size += n
	return n, err
}

// decodeNextFrame decodes the next frame of samples into pcm and returns the number of its frames (0 at the end of the file),
// what decodeFrame said of it, and its bytes (drmp3_decode_next_frame_ex__callbacks).
func (s *stream) decodeNextFrame() (int, frameInfo, []byte, error) {
	if s.atEnd {
		return 0, frameInfo{}, nil, nil
	}
	for {
		if s.size < minDataChunkSize {
			n, err := s.fill()
			if err != nil {
				return 0, frameInfo{}, nil, err
			}
			if n == 0 && s.size == 0 {
				s.atEnd = true
				return 0, frameInfo{}, nil, nil
			}
		}
		off := s.cursor - int64(s.size)
		frames, info := s.dec.decodeFrame(s.data[s.consumed:s.consumed+s.size], s.pcm[:])
		s.consumed += info.frameBytes
		s.size -= info.frameBytes
		if frames > 0 {
			frames = hdrFrameSamples(s.dec.header[:])
			s.consumedInFrame = 0
			s.remainingInFrame = frames
			s.frameChannels = info.channels
			s.frameRate = info.sampleRate
			s.addMark(off)
			return frames, info, s.data[s.consumed-info.frameBytes+info.skipped : s.consumed], nil
		}
		if info.frameBytes == 0 {
			// Not enough data for the frame.
			n, err := s.fill()
			if err != nil {
				return 0, frameInfo{}, nil, err
			}
			if n == 0 {
				s.atEnd = true
				return 0, frameInfo{}, nil, nil
			}
		}
	}
}

// addMark adds a frame of samples whose read began at off to the seek table, when it is the next one of the table.
func (s *stream) addMark(off int64) {
	if !s.linear {
		return
	}
	if s.outFrames%markStride == 0 && s.outFrames/markStride == int64(len(s.marks)) {
		s.marks = append(s.marks, mark{off: off, pcm: s.current})
	}
	s.outFrames++
}

// read reads up to frames frames of samples into out (or skips them when out is nil) and returns how many it read: fewer at the
// end of the file (drmp3_read_pcm_frames_raw).
func (s *stream) read(out []float32, frames int) (int, error) {
	total := 0
	for frames > 0 {
		// The encoder's delay is skipped.
		if s.current < s.delay {
			skip := int(min(int64(s.remainingInFrame), s.delay-s.current))
			s.current += int64(skip)
			s.consumedInFrame += skip
			s.remainingInFrame -= skip
		}
		take := min(s.remainingInFrame, frames)
		// And its padding.
		if s.total >= 0 && s.total > s.padding {
			end := s.total - s.padding
			if s.current >= end {
				break
			}
			take = int(min(int64(take), end-s.current))
		}
		if out != nil {
			copy(out[total*s.channels:(total+take)*s.channels], s.pcm[s.consumedInFrame*s.channels:])
		}
		s.current += int64(take)
		s.consumedInFrame += take
		s.remainingInFrame -= take
		total += take
		frames -= take
		if frames == 0 {
			break
		}
		if s.total >= 0 && s.total > s.padding && s.current >= s.total-s.padding {
			break
		}
		n, _, _, err := s.decodeNextFrame()
		if err != nil {
			return total, err
		}
		if n == 0 {
			break
		}
		if s.frameChannels != s.channels || s.frameRate != s.rate {
			// A frame of another format ends the file: its samples would not fit those before.
			s.remainingInFrame = 0
			s.atEnd = true
			break
		}
	}
	return total, nil
}

// frames is the number of frames of samples of the file, from its Xing or Info header, or -1 (drmp3_get_pcm_frame_count).
func (s *stream) frames() int64 {
	if s.total < 0 {
		return -1
	}
	t := s.total
	if t >= s.delay {
		t -= s.delay
	}
	if t >= s.padding {
		t -= s.padding
	}
	return t
}

// position is the frame that the next read gives (drmp3_get_cursor_in_pcm_frames).
func (s *stream) position() int64 {
	return max(s.current-s.delay, 0)
}

// restart makes the next read begin at an offset of the file with a decoder that starts there.
func (s *stream) restart(off int64) error {
	if err := s.seekTo(off); err != nil {
		return err
	}
	s.consumedInFrame, s.remainingInFrame = 0, 0
	s.consumed, s.size = 0, 0
	s.atEnd = false
	s.dec.reset()
	return nil
}

// seekToStart makes the next read the first frame of samples (drmp3_seek_to_start_of_stream).
func (s *stream) seekToStart() error {
	if err := s.restart(s.start); err != nil {
		return err
	}
	s.current = 0
	s.outFrames = 0
	s.linear = true
	return nil
}

// skip reads and drops frames frames of samples, and returns how many there were.
func (s *stream) skip(frames int64) (int64, error) {
	done := int64(0)
	for done < frames {
		want := int(min(frames-done, 1<<30))
		n, err := s.read(nil, want)
		done += int64(n)
		if err != nil || n < want {
			return done, err
		}
	}
	return done, nil
}

// seekFrame makes the next read give a frame (counted without the delay) and returns the frame it gives, which is less at the
// end of the file. It goes on from where it is when that is before the frame and after the last mark before it; else it begins
// at the mark seekLeadingFrames frames before that mark, decodes the frames up to it (which fills the bit reservoir and the state
// of the filters as a read from the start does), and then reads to the frame. It begins at the start of the file when there is
// no such mark, or when the frames do not lead to the mark as they did.
func (s *stream) seekFrame(frame int64) (int64, error) {
	if frame == 0 {
		return 0, s.seekToStart()
	}
	target := frame + s.delay
	m := sort.Search(len(s.marks), func(i int) bool { return s.marks[i].pcm > target }) - 1
	pos := s.position()
	switch {
	case pos <= frame && (m < 0 || s.current >= s.marks[m].pcm):
		// From here.
	case m < seekLeadingFrames/markStride:
		if err := s.seekToStart(); err != nil {
			return 0, err
		}
	default:
		reached, err := s.warmUp(m-seekLeadingFrames/markStride, m)
		if err != nil {
			return 0, err
		}
		if !reached {
			if err := s.seekToStart(); err != nil {
				return 0, err
			}
		}
	}
	if _, err := s.skip(frame - s.position()); err != nil {
		return s.position(), err
	}
	return s.position(), nil
}

// warmUp begins reading at mark w and decodes the frames up to mark m, and says whether it reached it.
func (s *stream) warmUp(w, m int) (bool, error) {
	if err := s.restart(s.marks[w].off); err != nil {
		return false, err
	}
	s.linear = false
	defer func() { s.linear = true }()
	to := s.marks[m]
	for {
		off := s.cursor - int64(s.size)
		if off == to.off {
			s.current = to.pcm
			s.consumedInFrame, s.remainingInFrame = 0, 0
			s.outFrames = int64(m) * markStride
			return true, nil
		}
		if off > to.off {
			return false, nil
		}
		n, _, _, err := s.decodeNextFrame()
		if err != nil {
			return false, err
		}
		if n == 0 {
			return false, nil
		}
	}
}
