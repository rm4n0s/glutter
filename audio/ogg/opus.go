// The Ogg encapsulation of Opus, from RFC 7845: the identification header (OpusHead, §5.1) with its channel mapping families 0,
// 1 and 255, the comment header (OpusTags, §5.2), the granule positions of 48 kHz with the pre-skip and the end trimming (§4),
// and the seek with 80 ms of pre-roll (§6.1). The packets are decoded by audio/internal/opus, ported from libopus.

package ogg

import (
	"encoding/binary"
	"io"
	"strconv"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/glutter/audio"
	"github.com/rm4n0s/glutter/audio/internal/opus"
)

const (
	// opusRate is the rate of every Opus stream's granule positions and output.
	opusRate = 48000
	// opusPreRoll is the decoding that a seek does before the frame it seeks (RFC 7845 §6.1: 80 ms).
	opusPreRoll = opusRate * 80 / 1000
	// opusMaxPacket is the longest Opus packet: 120 ms.
	opusMaxPacket = opusRate * 120 / 1000
)

// opusHead is an Opus identification header (RFC 7845 §5.1).
type opusHead struct {
	channels int
	preSkip  int
	// rate is the rate of the encoder's input, which says nothing of the output; gain is the output gain in 1/256 dB.
	rate   int
	gain   int
	family int
	// streams, coupled and mapping are the channel mapping table (family 0 has one stream of its channels).
	streams, coupled int
	mapping          []byte
}

// parseOpusHead reads an OpusHead packet.
func parseOpusHead(p []byte) (opusHead, error) {
	var h opusHead
	if len(p) < 19 || string(p[:8]) != "OpusHead" {
		return h, errors.New(TagInvalid, "the Opus identification header is not one", "reason", "the OpusHead is shorter than 19 bytes",
			"bytes", len(p))
	}
	if p[8]>>4 != 0 {
		// RFC 7845 §5.1: a major version other than 0 is not compatible.
		return h, errors.New(TagCodecUnsupported, "the Opus version is not 0.x", "codec", "Opus version "+strconv.Itoa(int(p[8])))
	}
	h.channels = int(p[9])
	h.preSkip = int(binary.LittleEndian.Uint16(p[10:]))
	h.rate = int(binary.LittleEndian.Uint32(p[12:]))
	h.gain = int(int16(binary.LittleEndian.Uint16(p[16:])))
	h.family = int(p[18])
	if h.channels == 0 {
		return h, errors.New(TagInvalid, "the Opus identification header has no channel", "reason", "the OpusHead has no channel")
	}
	switch h.family {
	case 0:
		if h.channels > 2 {
			return h, errors.New(TagInvalid, "channel mapping family 0 has 1 or 2 channels",
				"reason", "family 0 has more than 2 channels", "channels", h.channels)
		}
		h.streams, h.coupled = 1, h.channels-1
		h.mapping = []byte{0, 1}[:h.channels]
		return h, nil
	case 1:
		if h.channels > 8 {
			return h, errors.New(TagInvalid, "channel mapping family 1 has 1 to 8 channels",
				"reason", "family 1 has more than 8 channels", "channels", h.channels)
		}
	case 255:
		if h.channels > maxChannels {
			return h, errors.New(TagCodecUnsupported, "the Opus stream has more channels than this package gives",
				"codec", "Opus of more than 8 channels", "channels", h.channels)
		}
	default:
		return h, errors.New(TagCodecUnsupported, "the channel mapping family of the Opus stream is not read",
			"codec", "Opus channel mapping family "+strconv.Itoa(h.family))
	}
	if len(p) < 21+h.channels {
		return h, errors.New(TagInvalid, "the Opus identification header is cut", "reason", "the OpusHead is cut",
			"bytes", len(p), "channels", h.channels)
	}
	h.streams, h.coupled = int(p[19]), int(p[20])
	if h.streams == 0 || h.coupled > h.streams || h.streams+h.coupled > 255 {
		return h, errors.New(TagInvalid, "the streams of the Opus identification header are not valid",
			"reason", "the streams of the OpusHead are not valid", "streams", h.streams, "coupled", h.coupled)
	}
	h.mapping = append([]byte(nil), p[21:21+h.channels]...)
	for c, m := range h.mapping {
		if int(m) >= h.streams+h.coupled && m != 255 {
			return h, errors.New(TagInvalid, "the channel mapping of the Opus stream names a channel that no stream has",
				"reason", "the channel mapping names a channel that no stream has", "channel", c, "mapping", int(m))
		}
	}
	return h, nil
}

// opusStream decodes the Opus stream of an Ogg file.
type opusStream struct {
	src   io.ReadSeeker
	pages *pageReader
	pr    *packetReader
	dec   *opus.MultistreamDecoder
	head  opusHead

	vendor string
	tags   Tags
	// order is the decoder channel of each output channel in SDL's order (-1 for a silent one); outChannels is how many.
	order       []int
	outChannels int

	// streamStart is where the first page of the stream starts, firstAudioPage the page on which the first audio packet ends,
	// and serial the serial number of the first link.
	streamStart    int64
	firstAudioPage int64
	serial         uint32

	// out is the decoder's output of a packet; ready holds the interleaved frames decoded and not read: from readyStart,
	// readyEnd of them.
	out                  []float32
	ready                []float32
	readyStart, readyEnd int
	// lastDuration is the length of the last packet, which a packet of no bytes is concealed for; group counts the frames
	// decoded since the last page of granule position, which end ready.
	lastDuration int
	group        int

	// The positions, in granule positions. next is that of the frame after the last decoded, when nextKnown. linkStart says
	// that the next page of granule position is the first of a link, whose pre-skip is then dropped. dropBefore is the first
	// frame given: the frames decoded before it are dropped (the pre-skip, or the pre-roll of a seek). start is the granule
	// position of the first frame of the file, when startKnown; groupFirst that of the first frame that the last page gave.
	next       int64
	nextKnown  bool
	linkStart  bool
	dropBefore int64
	start      int64
	startKnown bool
	groupFirst int64

	// total is the granule position of the last page, -1 when not known, -2 when it cannot be found or the file is chained;
	// lastPage is where that page starts.
	total    int64
	lastPage int64
	chained  bool

	formatChanged error
	done          bool
	// pos is the frame that the next read gives.
	pos int64
}

// newOpusStream reads the headers of the Opus stream whose first page is at off, and decodes its first page of audio, whose
// granule position says where the samples start.
func newOpusStream(r io.ReadSeeker, pages *pageReader, off int64, serial uint32) (*opusStream, error) {
	s := &opusStream{src: r, pages: pages, streamStart: off, serial: serial, total: -1}
	s.pr = newPacketReader(pages, serial)
	if err := s.readHeaders(true); err != nil {
		return nil, err
	}
	return s, nil
}

// readHeaders reads OpusHead and OpusTags from pr and makes the decoder. The first time (first) it takes the format from them;
// after, as at the start of a link of a chained file, a header of another number of channels ends the stream with formatChanged.
func (s *opusStream) readHeaders(first bool) error {
	var hdr [2][]byte
	for i := range hdr {
		pk, ok, err := s.pr.next()
		if err != nil {
			return err
		}
		if !ok {
			return errors.New(TagInvalid, "the headers are cut", "reason", "the file ends in the Opus headers", "headers", i)
		}
		hdr[i] = append([]byte(nil), pk.data...) // the bytes of a packet are good until the next page is read
	}
	h, err := parseOpusHead(hdr[0])
	if err != nil {
		return err
	}
	order := channelOrders[h.channels]
	if h.family == 255 {
		order = identityOrders[h.channels]
	}
	if !first && len(order) != s.outChannels {
		s.formatChanged = errors.New(TagFormatChanged, "a link of the chained file has another format",
			"channels", len(order), "rate", opusRate, "wasChannels", s.outChannels, "wasRate", opusRate)
		s.done = true
		return nil
	}
	vendor, tags, err := parseComments(hdr[1], "OpusTags")
	if err != nil {
		return err
	}
	dec, err := opus.NewMultistreamDecoder(h.channels, h.streams, h.coupled, h.mapping)
	if err != nil {
		return err
	}
	dec.SetGain(h.gain)
	s.head, s.dec, s.order = h, dec, order
	if need := opusMaxPacket * h.channels; len(s.out) < need {
		s.out = make([]float32, need)
	}
	if first {
		s.vendor, s.tags = vendor, tags
		s.outChannels = len(order)
	}
	s.linkStart, s.nextKnown, s.lastDuration = true, false, 0
	return nil
}

// identityOrders give the channels of channel mapping family 255, which says nothing of where they are, in the file's order.
var identityOrders = [maxChannels + 1][]int{1: {0}, 2: {0, 1}, 3: {0, 1, 2}, 4: {0, 1, 2, 3}, 5: {0, 1, 2, 3, 4},
	6: {0, 1, 2, 3, 4, 5}, 7: {0, 1, 2, 3, 4, 5, 6}, 8: {0, 1, 2, 3, 4, 5, 6, 7}}

// begin reads up to the first page of audio with a granule position, which gives the start of the samples.
func (s *opusStream) begin() error {
	for !s.startKnown && !s.done {
		if err := s.decodeNext(); err != nil {
			return err
		}
	}
	return nil
}

// decodeNext decodes the packets up to the next one that ends a page with a granule position (or up to the end of the
// stream), puts their frames in ready, and gives them their positions (endGroup).
func (s *opusStream) decodeNext() error {
	for {
		pk, ok, err := s.pr.next()
		if err != nil {
			return err
		}
		if !ok {
			if s.pr.chain != nil && s.formatChanged == nil {
				s.endGroup(-1, false)
				if err := s.nextLink(); err != nil {
					return err
				}
				if s.done {
					return nil
				}
				continue
			}
			s.done = true
			s.endGroup(-1, false)
			return nil
		}
		if s.firstAudioPage == 0 {
			s.firstAudioPage = pk.pageOff
		}
		s.decodePacket(pk.data)
		if pk.granule >= 0 {
			s.endGroup(pk.granule, pk.eos)
			return nil
		}
	}
}

// decodePacket decodes a packet and appends its frames to ready in SDL's order. A packet of no bytes is concealed for the length
// of the last one (RFC 7845 §3: a lost packet), and so is one that the decoder refuses, for the length that its TOC byte says;
// one with no length is dropped.
func (s *opusStream) decodePacket(data []byte) {
	ch := s.head.channels
	n := s.lastDuration
	if len(data) > 0 {
		n = opus.PacketSamples(data)
	}
	if n <= 0 {
		return
	}
	got, err := s.dec.Decode(data, s.out[:n*ch])
	if err != nil {
		if got, err = s.dec.Decode(nil, s.out[:n*ch]); err != nil {
			return
		}
	}
	s.lastDuration = got
	s.grow(got)
	out := s.ready[s.readyEnd*s.outChannels : (s.readyEnd+got)*s.outChannels]
	oc := s.outChannels
	for c, from := range s.order {
		if from < 0 {
			for i := range got {
				out[i*oc+c] = 0
			}
			continue
		}
		for i := range got {
			out[i*oc+c] = s.out[i*ch+from]
		}
	}
	s.readyEnd += got
	s.group += got
}

// grow makes room in ready for frames more frames after readyEnd.
func (s *opusStream) grow(frames int) {
	ch := s.outChannels
	if s.readyStart == s.readyEnd && s.readyStart > 0 {
		s.readyStart, s.readyEnd = 0, 0
	}
	need := (s.readyEnd + frames) * ch
	if need <= len(s.ready) {
		return
	}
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

// endGroup gives positions to the frames decoded since the last page of granule position, which end ready: those of a page
// whose granule position is granule (-1 for the frames at the end of a stream that no granule position follows), the last of
// its stream when eos. It drops the frames before dropBefore and, on the last page, those after its granule position (RFC 7845
// §4.4).
func (s *opusStream) endGroup(granule int64, eos bool) {
	n := int64(s.group)
	from := s.readyEnd - s.group
	s.group = 0
	var first int64
	switch {
	case granule >= 0 && eos && s.nextKnown:
		// The granule position of the last page is where the samples end, which may be before the end of its packets (§4.4).
		first = s.next
	case granule >= 0:
		first = granule - n
		if first < 0 {
			// The page's granule position is less than its samples: the end trimming of a stream of one page (§4.4), or a stream
			// that lies, which starts at 0.
			first = 0
		}
	case s.nextKnown:
		first = s.next
	default:
		first = 0
	}
	if s.linkStart {
		s.linkStart = false
		s.dropBefore = first + int64(s.head.preSkip)
		if !s.startKnown {
			s.start, s.startKnown = s.dropBefore, true
		}
	}
	s.next, s.nextKnown = first+n, true
	keep := n
	if eos && granule >= 0 && first+keep > granule {
		keep = max(granule-first, 0)
	}
	drop := min(max(s.dropBefore-first, 0), keep)
	s.groupFirst = first + drop
	ch := s.outChannels
	if drop > 0 {
		copy(s.ready[from*ch:], s.ready[(from+int(drop))*ch:(from+int(keep))*ch])
	}
	s.readyEnd = from + int(keep-drop)
}

// nextLink goes on to the next link of a chained file, whose first page the packet reader met: one of another codec or of other
// channels ends the stream with formatChanged.
func (s *opusStream) nextLink() error {
	p := s.pr.chain
	s.chained = true
	s.total = -2
	if len(p.body) < 8 || string(p.body[:8]) != "OpusHead" {
		s.formatChanged = errors.New(TagFormatChanged, "a link of the chained file has another codec",
			"codec", linkCodec(p.body), "wasCodec", "Opus")
		s.done = true
		return nil
	}
	if err := s.pages.seek(p.offset); err != nil {
		return err
	}
	s.pr = newPacketReader(s.pages, p.serial)
	return s.readHeaders(false)
}

// read reads up to frames frames into out (or skips them when out is nil), and returns how many: fewer at the end.
func (s *opusStream) read(out []float32, frames int) (int, error) {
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
// cannot be found or the file is chained.
func (s *opusStream) frames() (int64, error) {
	switch {
	case s.chained || s.total == -2:
		return -1, nil
	case s.total >= 0:
		return max(s.total-s.start, 0), nil
	}
	last, err := findLastPage(s.src, s.firstAudioPage, s.serial)
	if err != nil {
		return 0, err
	}
	if err := s.pages.resync(); err != nil {
		return 0, err
	}
	if last == nil || last.serial != s.serial {
		s.total = -2
		if last != nil {
			s.chained = true
		}
		return -1, nil
	}
	s.total, s.lastPage = last.granule, last.offset
	return max(s.total-s.start, 0), nil
}

// skip reads and drops frames.
func (s *opusStream) skip(frames int64) (int64, error) {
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
func (s *opusStream) seekFrame(frame int64) (int64, error) {
	total, err := s.frames()
	if err != nil {
		return s.pos, err
	}
	if frame >= s.pos && frame-s.pos <= 2*opusMaxPacket {
		_, err := s.skip(frame - s.pos)
		return s.pos, err
	}
	if total >= 0 && frame >= opusPreRoll {
		ok, err := s.bisect(s.start + frame)
		if err != nil {
			return s.pos, err
		}
		if ok {
			s.pos = frame
			return s.pos, nil
		}
	}
	if err := s.seekToStart(); err != nil {
		return s.pos, err
	}
	_, err = s.skip(frame)
	return s.pos, err
}

// bisect finds the last page whose granule position is at least 80 ms before target (RFC 7845 §6.1), decodes from the packet
// after it with a decoder that starts there, and drops the frames before target. It says whether it got there; it does not
// when no such page is found after the first audio page, or when packets are missing before target.
func (s *opusStream) bisect(target int64) (bool, error) {
	best, _, err := findPage(s.pages, s.serial, s.firstAudioPage, s.lastPage, target-opusPreRoll)
	if err != nil {
		return false, err
	}
	if best < s.firstAudioPage {
		return false, nil
	}
	if err := s.pages.seek(best); err != nil {
		return false, err
	}
	s.pr.restart()
	// The packets of the page found end where its granule position is: the next packet starts there.
	var at int64 = -1
	for at < 0 {
		pk, ok, err := s.pr.next()
		if err != nil {
			return false, err
		}
		if !ok {
			return false, nil
		}
		if pk.pageOff == best && pk.granule >= 0 {
			at = pk.granule
		}
	}
	s.dec.Reset()
	s.readyStart, s.readyEnd, s.group = 0, 0, 0
	s.done = false
	s.next, s.nextKnown = at, true
	s.dropBefore = target
	s.lastDuration = 0
	for s.readyEnd == s.readyStart && !s.done {
		if err := s.decodeNext(); err != nil {
			return false, err
		}
	}
	return s.readyEnd > s.readyStart && s.groupFirst == target, nil
}

// seekToStart makes the next read the first frame of the file.
func (s *opusStream) seekToStart() error {
	if err := s.pages.seek(s.streamStart); err != nil {
		return err
	}
	s.pr = newPacketReader(s.pages, s.serial)
	s.formatChanged = nil
	if err := s.readHeaders(true); err != nil {
		return err
	}
	s.readyStart, s.readyEnd, s.group = 0, 0, 0
	s.done = false
	s.startKnown = false
	s.pos = 0
	return s.begin()
}

func (s *opusStream) info() streamInfo {
	// Opus has no nominal bit rate.
	return streamInfo{format: audio.Format{Rate: opusRate, Channels: s.outChannels}, vendor: s.vendor, tags: s.tags}
}

func (s *opusStream) changed() error        { return s.formatChanged }
func (s *opusStream) source() io.ReadSeeker { return s.src }
