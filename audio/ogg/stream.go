// Parts of this file are ported from stb_vorbis.c of stb (public domain or MIT, third_party/stb/LICENSE): the positions of the
// samples from the granule positions (the end of vorbis_decode_packet_rest: the discard of the first frames, the position from
// the page, the end of the last page), the length from the last page (stb_vorbis_stream_length_in_samples) and the seek by
// bisection on the pages (seek_to_sample_coarse). Changed: translated to Go over page.go and packets.go; the samples before
// the first granule position are kept until it says how many of them come before the start, which are dropped, as the
// specification says (stb_vorbis takes the first sample for the start); the seek starts from the page before the last one
// at or before the frame and decodes on, and reads from the start when that does not lead to the frame; chained files. The search
// of the last page and of a page by its granule position (findLastPage, findPage) is shared with the Opus streams of opus.go.

package ogg

import (
	"context"
	"io"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/glutter/audio"
)

// codecStream is the decoding of the logical stream of an Ogg file that is read: Vorbis (stream) or Opus (opusStream).
type codecStream interface {
	// read reads up to frames frames into out (or skips them when out is nil), and returns how many: fewer at the end.
	read(out []float32, frames int) (int, error)
	// frames is the number of frames of the file, -1 when it is not known.
	frames() (int64, error)
	// seekFrame makes the next read give a frame and returns the frame it gives.
	seekFrame(frame int64) (int64, error)
	// info is the format and the comment header of the first link.
	info() streamInfo
	// changed is the error of the end of the stream at a link of a chained file of another format, or nil.
	changed() error
	// source is the reader of the file.
	source() io.ReadSeeker
}

// streamInfo is what a codecStream says of itself.
type streamInfo struct {
	format  audio.Format
	vendor  string
	tags    Tags
	bitRate int
}

const (
	// seekLinear is the size of the range of bytes under which a seek reads the pages one after another (stb's 64K).
	seekLinear = 65536
	// lastPageSearch is how far before the end the last page is looked for (a page is at most 65,307 bytes).
	lastPageSearch = 65536
)

// channelOrders turns the channels of Vorbis (§4.3.9 of the specification) into SDL's order (audio.Format), for 1 to 8
// channels: the source channel of each output channel, -1 for a silent one. Three and five channels have no LFE, which SDL's
// layouts of three and five channels have, so they become 5.1 with the channels they lack silent.
var channelOrders = [maxChannels + 1][]int{
	1: {0},
	2: {0, 1},
	3: {0, 2, 1, -1, -1, -1}, // L C R -> 5.1
	4: {0, 1, 2, 3},
	5: {0, 2, 1, -1, 3, 4}, // FL C FR RL RR -> 5.1
	6: {0, 2, 1, 5, 3, 4},
	7: {0, 2, 1, 6, 5, 3, 4},
	8: {0, 2, 1, 7, 5, 6, 3, 4},
}

// stream decodes the Vorbis stream of an Ogg file.
type stream struct {
	src   io.ReadSeeker
	pages *pageReader
	pr    *packetReader
	v     *vorbis

	vendor string
	tags   Tags
	order  []int
	// outChannels is the number of channels given (6 for 3 and 5).
	outChannels int

	// streamStart is where the first page of the stream starts (its headers are read again for a seek to the start), and
	// firstAudioPage the page on which the first audio packet ends.
	streamStart    int64
	firstAudioPage int64
	// serial is the serial number of the first link (that of pr changes at each link of a chained file).
	serial uint32

	// The positions, as stb_vorbis keeps them: currentLoc is the position of the next sample when currentLocValid.
	currentLoc      int64
	currentLocValid bool
	discard         int
	firstDecode     bool
	// startKnown says that the first granule position was read; startPos is the position of the first frame given.
	startKnown bool
	startPos   int64
	trim       int64 // frames still to drop at the start

	// ready holds the interleaved frames decoded and not read: from readyStart, readyEnd of them.
	ready                []float32
	readyStart, readyEnd int

	// total is the position of the end (the granule position of the last page), -1 when not known or when the file is
	// chained; lastPage is where that page starts.
	total    int64
	lastPage int64
	chained  bool

	// formatChanged is the error of the end of the stream at a link of a chained file of another format; done says that the
	// end was reached.
	formatChanged error
	done          bool
	// pos is the frame that the next read gives.
	pos int64
}

// newStream reads the start of an Ogg file: the first logical stream that is Vorbis or Opus, its headers, and the packets up to
// the first granule position (which says where the samples start).
func newStream(ctx context.Context, r io.ReadSeeker) (codecStream, error) {
	s := &stream{src: r, total: -1, firstDecode: true}
	s.pages = newPageReader(&ctxReadSeeker{ctx: ctx, r: r}, 0)
	if err := s.pages.seek(0); err != nil {
		return nil, err
	}
	// The pages with the first-page flag at the start of the file, one for each logical stream.
	codec := ""
	for {
		p, err := s.pages.next()
		if err != nil {
			return nil, err
		}
		if p == nil || p.flags&flagFirst == 0 {
			break
		}
		if len(p.body) >= 7 && string(p.body[:7]) == "\x01vorbis" {
			s.streamStart, s.serial = p.offset, p.serial
			s.pr = newPacketReader(s.pages, p.serial)
			if err := s.pages.seek(p.offset); err != nil {
				return nil, err
			}
			break
		}
		if len(p.body) >= 8 && string(p.body[:8]) == "OpusHead" {
			if err := s.pages.seek(p.offset); err != nil {
				return nil, err
			}
			o, err := newOpusStream(r, s.pages, p.offset, p.serial)
			if err != nil {
				return nil, err
			}
			o.pages.src = r
			if err := o.begin(); err != nil {
				return nil, err
			}
			return o, nil
		}
		if codec == "" {
			codec = codecOf(p.body)
		}
	}
	if s.pr == nil {
		if codec != "" {
			return nil, errors.New(TagCodecUnsupported, "the file holds no Vorbis stream", "codec", codec)
		}
		return nil, errors.New(TagInvalid, "no Ogg Vorbis or Opus stream", "reason", "no logical stream starts with a Vorbis or Opus header")
	}
	if err := s.readHeaders(true); err != nil {
		return nil, err
	}
	s.pages.src = r
	// The samples before the first granule position are kept: it says how many of them come before the start.
	for !s.startKnown && !s.done {
		if err := s.decodeNext(); err != nil {
			return nil, err
		}
	}
	return s, nil
}

// codecOf names the codec of the first packet of a logical stream, or "" for one that is not sound (video, a skeleton).
func codecOf(p []byte) string {
	switch {
	case len(p) >= 8 && string(p[:8]) == "OpusHead":
		return "Opus"
	case len(p) >= 5 && string(p[:5]) == "\x7fFLAC":
		return "FLAC"
	case len(p) >= 8 && string(p[:8]) == "Speex   ":
		return "Speex"
	case len(p) >= 7 && (string(p[:7]) == "\x80theora" || string(p[:7]) == "\x80kate\x00\x00"):
		return ""
	case len(p) >= 8 && string(p[:8]) == "fishead\x00":
		return ""
	}
	return "an unknown codec"
}

// linkCodec names the codec of the first page of a link of a chained file.
func linkCodec(b []byte) string {
	switch {
	case len(b) >= 7 && string(b[:7]) == "\x01vorbis":
		return "Vorbis"
	case len(b) >= 8 && string(b[:8]) == "OpusHead":
		return "Opus"
	}
	if c := codecOf(b); c != "" {
		return c
	}
	return "a stream that is not sound"
}

// readHeaders reads the three headers of the stream of pr. The first time (first) it takes the format from them; after, as at
// the start of a link of a chained file, a header of another format ends the stream with formatChanged.
func (s *stream) readHeaders(first bool) error {
	var hdr [3][]byte
	for i := range hdr {
		pk, ok, err := s.pr.next()
		if err != nil {
			return err
		}
		if !ok {
			return errors.New(TagInvalid, "the headers are cut", "reason", "the file ends in the Vorbis headers", "headers", i)
		}
		hdr[i] = append([]byte(nil), pk.data...) // the bytes of a packet are good until the next page is read
	}
	h, err := parseIdentification(hdr[0])
	if err != nil {
		return err
	}
	if !first && (h.channels != s.v.channels || h.rate != s.v.rate) {
		s.formatChanged = errors.New(TagFormatChanged, "a link of the chained file has another format",
			"channels", h.channels, "rate", h.rate, "wasChannels", s.v.channels, "wasRate", s.v.rate)
		s.done = true
		return nil
	}
	vendor, tags, err := parseComments(hdr[1], "\x03vorbis")
	if err != nil {
		return err
	}
	v, err := newVorbis(h, hdr[2])
	if err != nil {
		return err
	}
	s.v = v
	if first {
		s.vendor, s.tags = vendor, tags
		s.order = channelOrders[h.channels]
		s.outChannels = len(s.order)
	}
	return nil
}

// decodeNext decodes the next audio packet and puts its frames in ready (or ends the stream).
func (s *stream) decodeNext() error {
	for {
		pk, ok, err := s.pr.next()
		if err != nil {
			return err
		}
		if !ok {
			if s.pr.chain != nil && s.formatChanged == nil {
				if err := s.nextLink(); err != nil {
					return err
				}
				if s.done {
					return nil
				}
				continue
			}
			s.done = true
			if !s.startKnown {
				s.startKnown = true
			}
			return nil
		}
		w, audio := s.v.decodeInitial(pk.data)
		if !audio {
			continue
		}
		if s.firstAudioPage == 0 {
			s.firstAudioPage = pk.pageOff
		}
		s.v.decodePacketRest(w)
		left, n := s.positions(w, pk)
		frames := s.v.finishFrame(n, left, w.rightStart)
		s.put(left, frames)
		return nil
	}
}

// nextLink goes on to the next link of a chained file, whose first page the packet reader met: one of another codec ends the
// stream with formatChanged.
func (s *stream) nextLink() error {
	p := s.pr.chain
	s.chained = true
	s.total = -1
	if len(p.body) < 7 || string(p.body[:7]) != "\x01vorbis" {
		s.formatChanged = errors.New(TagFormatChanged, "a link of the chained file has another codec",
			"codec", linkCodec(p.body), "wasCodec", "Vorbis")
		s.done = true
		return nil
	}
	if err := s.pages.seek(p.offset); err != nil {
		return err
	}
	s.pr = newPacketReader(s.pages, p.serial)
	if err := s.readHeaders(false); err != nil {
		return err
	}
	if s.done {
		return nil
	}
	// The positions start again with the link.
	s.firstDecode = true
	s.currentLocValid = false
	s.discard = 0
	return nil
}

// positions keeps the positions of the samples for a packet just decoded and returns where its samples start and how long it
// is (the end of vorbis_decode_packet_rest).
func (s *stream) positions(w window, pk packet) (int, int) {
	v := s.v
	n := v.blocksize[v.modes[w.mode].blockflag]
	n2 := n >> 1
	left, length := w.leftStart, w.rightEnd
	switch {
	case s.firstDecode:
		// The first sample of the frames that are not discarded is taken for sample 0, until a page says otherwise.
		s.currentLoc = -int64(n2)
		s.discard = n - w.rightEnd
		s.currentLocValid = true
		s.firstDecode = false
	case s.discard != 0:
		if s.discard >= w.rightStart-left {
			s.discard -= w.rightStart - left
			left = w.rightStart
		} else {
			left += s.discard
			s.discard = 0
		}
	}
	if pk.granule >= 0 {
		if s.currentLocValid && pk.eos {
			// The last page: its granule position is where the samples end.
			end := pk.granule
			if end < s.currentLoc+int64(w.rightEnd-left) {
				s.startKnown = true
				if v.previousLength < 0 {
					return left, 0
				}
				if end < s.currentLoc {
					length = 0
				} else {
					length = int(end - s.currentLoc)
				}
				length += left
				length = min(length, w.rightEnd)
				// The position after the frames given (stb adds the length from the start of the block, which it does not use).
				s.currentLoc += int64(max(min(w.rightStart, length)-left, 0))
				return left, length
			}
		}
		loc := pk.granule - int64(n2-left)
		if !s.startKnown && s.currentLocValid {
			// The first granule position: the frames given so far start at currentLoc as counted, and at loc - currentLoc
			// from it in fact. Those before 0 are dropped.
			diff := loc - s.currentLoc
			if diff < 0 {
				s.trim = -diff
			} else {
				s.startPos = diff
			}
			s.startKnown = true
		}
		s.currentLoc = loc
		s.currentLocValid = true
	}
	if s.currentLocValid {
		s.currentLoc += int64(w.rightStart - left)
	}
	return left, length
}

// put appends the frames of the channel buffers from left to ready, in SDL's order, without those that come before the
// start: first those given before the start was known, which are in ready, then those of this packet.
func (s *stream) put(left, frames int) {
	s.trimReady()
	if s.trim > 0 && frames > 0 {
		drop := int(min(int64(frames), s.trim))
		s.trim -= int64(drop)
		left += drop
		frames -= drop
	}
	if frames <= 0 {
		return
	}
	if s.readyStart == s.readyEnd {
		s.readyStart, s.readyEnd = 0, 0
	}
	ch := s.outChannels
	if need := (s.readyEnd + frames) * ch; need > len(s.ready) {
		kept := s.ready[s.readyStart*ch : s.readyEnd*ch]
		if (s.readyEnd-s.readyStart+frames)*ch <= len(s.ready) {
			copy(s.ready, kept)
		} else {
			grown := make([]float32, max(need, 2*len(s.ready)))
			copy(grown, kept)
			s.ready = grown
		}
		s.readyEnd -= s.readyStart
		s.readyStart = 0
	}
	out := s.ready[s.readyEnd*ch : (s.readyEnd+frames)*ch]
	for c, from := range s.order {
		if from < 0 {
			for i := 0; i < frames; i++ {
				out[i*ch+c] = 0
			}
			continue
		}
		src := s.v.channelBuffers[from][left : left+frames]
		for i, x := range src {
			out[i*ch+c] = x
		}
	}
	s.readyEnd += frames
}

// trimReady drops from ready the frames that come before the start.
func (s *stream) trimReady() {
	if s.trim > 0 && s.readyEnd > s.readyStart {
		drop := int(min(int64(s.readyEnd-s.readyStart), s.trim))
		s.readyStart += drop
		s.trim -= int64(drop)
	}
}

// read reads up to frames frames into out (or skips them when out is nil), and returns how many: fewer at the end.
func (s *stream) read(out []float32, frames int) (int, error) {
	total := 0
	ch := s.outChannels
	for total < frames {
		if s.readyEnd > s.readyStart {
			n := min(frames-total, s.readyEnd-s.readyStart)
			if out != nil {
				copy(out[total*ch:(total+n)*ch], s.ready[s.readyStart*ch:(s.readyStart+n)*ch])
			}
			s.readyStart += n
			total += n
			continue
		}
		if s.done {
			break
		}
		if err := s.decodeNext(); err != nil {
			s.pos += int64(total)
			return total, err
		}
	}
	s.pos += int64(total)
	return total, nil
}

// frames is the number of frames of the file: the granule position of the last page less the start, -1 when the last page
// cannot be found or the file is chained (stb_vorbis_stream_length_in_samples).
func (s *stream) frames() (int64, error) {
	switch {
	case s.chained || s.total == -2:
		return -1, nil
	case s.total >= 0:
		return max(s.total-s.startPos, 0), nil
	}
	last, err := findLastPage(s.src, s.firstAudioPage, s.serial)
	if err != nil {
		return 0, err
	}
	if err := s.pages.resync(); err != nil {
		return 0, err
	}
	if last == nil || last.serial != s.serial {
		// No last page of the stream, or another stream after it: a chained file.
		s.total = -2
		if last != nil {
			s.chained = true
		}
		return -1, nil
	}
	s.total, s.lastPage = last.granule, last.offset
	return max(s.total-s.startPos, 0), nil
}

// restart forgets the decoded frames and makes the next page read the one at off, with a decoder that starts there and
// positions that a page will give.
func (s *stream) restart(off int64) error {
	if err := s.pages.seek(off); err != nil {
		return err
	}
	s.pr.restart()
	s.v.previousLength = 0
	s.readyStart, s.readyEnd = 0, 0
	s.done = false
	s.discard = 0
	s.trim = 0
	s.firstDecode = false
	s.currentLocValid = false
	return nil
}

// seekToStart makes the next read the first frame of the file.
func (s *stream) seekToStart() error {
	if err := s.pages.seek(s.streamStart); err != nil {
		return err
	}
	s.pr = newPacketReader(s.pages, s.serial)
	s.formatChanged = nil
	if err := s.readHeaders(true); err != nil {
		return err
	}
	s.readyStart, s.readyEnd = 0, 0
	s.done = false
	s.firstDecode = true
	s.currentLocValid = false
	s.discard = 0
	s.startKnown = false
	s.startPos, s.trim = 0, 0
	s.pos = 0
	for !s.startKnown && !s.done {
		if err := s.decodeNext(); err != nil {
			return err
		}
	}
	return nil
}

// skip reads and drops frames.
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

// seekFrame makes the next read give a frame and returns the frame it gives, which is less at the end of the file. A frame a
// little after the next one is read on to; else a file whose last page is known is searched by bisection on the granule
// positions of its pages (bisect), and any other is read from the start.
func (s *stream) seekFrame(frame int64) (int64, error) {
	total, err := s.frames()
	if err != nil {
		return s.pos, err
	}
	if frame >= s.pos && frame-s.pos <= int64(4*s.v.blocksize1) {
		_, err := s.skip(frame - s.pos)
		return s.pos, err
	}
	if total >= 0 {
		ok, err := s.bisect(s.startPos + frame)
		if err != nil {
			return s.pos, err
		}
		if ok {
			return s.pos, nil
		}
	}
	if err := s.seekToStart(); err != nil {
		return s.pos, err
	}
	_, err = s.skip(frame)
	return s.pos, err
}

// bisect finds the last page of the stream whose granule position is at or before target (findPage), and decodes from the
// page before it (whose packets end with the one that the next packets overlap) up to target. It says whether it got there; it
// does not when the page is the first audio page or when the positions known from the pages come after target.
func (s *stream) bisect(target int64) (bool, error) {
	best, bestPrev, err := findPage(s.pages, s.serial, s.firstAudioPage, s.lastPage, target)
	if err != nil {
		return false, err
	}
	if best <= s.firstAudioPage || bestPrev < 0 {
		return false, nil
	}
	if err := s.restart(bestPrev); err != nil {
		return false, err
	}
	for {
		s.readyStart, s.readyEnd = 0, 0
		if s.done {
			return false, nil
		}
		if err := s.decodeNext(); err != nil {
			return false, err
		}
		if !s.currentLocValid {
			continue
		}
		n := s.readyEnd - s.readyStart
		end := s.currentLoc
		start := end - int64(n)
		if end <= target {
			continue
		}
		if start > target {
			return false, nil
		}
		s.readyStart += int(target - start)
		s.pos = target - s.startPos
		return true, nil
	}
}

func (s *stream) info() streamInfo {
	return streamInfo{
		format:  audio.Format{Rate: s.v.rate, Channels: s.outChannels},
		vendor:  s.vendor,
		tags:    s.tags,
		bitRate: max(int(s.v.bitrateNominal), 0) / 1000,
	}
}

func (s *stream) changed() error        { return s.formatChanged }
func (s *stream) source() io.ReadSeeker { return s.src }

// findLastPage finds the last page of a file, from the page at or after from that starts in the last 64 KB: the last page that
// has a granule position or is of a stream other than serial's. It is nil when there is none.
func findLastPage(src io.ReadSeeker, from int64, serial uint32) (*page, error) {
	end, err := src.Seek(0, io.SeekEnd)
	if err != nil {
		return nil, errors.NewErr(TagReadFailed, err).SetMetadata("while", "the end of the file")
	}
	pages := newPageReader(src, 0)
	if err := pages.seek(max(end-lastPageSearch, from)); err != nil {
		return nil, err
	}
	var last *page
	for {
		p, err := pages.next()
		if err != nil {
			return nil, err
		}
		if p == nil {
			return last, nil
		}
		if p.granule >= 0 || p.serial != serial {
			l := *p // the page is the reader's
			last = &l
		}
	}
}

// findPage finds the last page of serial's stream from lo to hi whose granule position is at or before target, by bisection on
// the byte offsets until the range is under 64 KB and then page by page. It returns where that page starts and where the page of
// the stream before it starts, -1 for one that is not found.
func findPage(pages *pageReader, serial uint32, lo, hi, target int64) (best, bestPrev int64, err error) {
	from := lo
	for hi-lo > seekLinear {
		mid := lo + (hi-lo)/2
		if err := pages.seek(mid); err != nil {
			return -1, -1, err
		}
		var found *page
		for {
			p, err := pages.next()
			if err != nil {
				return -1, -1, err
			}
			if p == nil || p.offset >= hi {
				break
			}
			if p.serial == serial && p.granule >= 0 {
				found = p
				break
			}
		}
		switch {
		case found == nil:
			hi = mid
		case found.granule <= target:
			lo = found.offset
		default:
			hi = found.offset
		}
	}
	if err := pages.seek(max(lo-seekLinear, from)); err != nil {
		return -1, -1, err
	}
	best, bestPrev, prev := int64(-1), int64(-1), int64(-1)
	for {
		p, err := pages.next()
		if err != nil {
			return -1, -1, err
		}
		if p == nil || p.offset > hi {
			break
		}
		if p.serial != serial {
			continue
		}
		if p.granule > target {
			break
		}
		if p.granule >= 0 {
			best, bestPrev = p.offset, prev
		}
		prev = p.offset
	}
	return best, bestPrev, nil
}
