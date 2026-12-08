package ogg

// maxPacketSize is the most a packet may hold: far more than any Vorbis packet (a setup header of large codebooks is a few
// hundred KB), and a bound on what a file that lies can make the reader keep.
const maxPacketSize = 1 << 24

// packet is a packet of the logical stream that is read.
type packet struct {
	data []byte
	// granule is the granule position of the page when the packet is the last that ends on it, else -1.
	granule int64
	// eos says that the packet is the last of its stream (the last that ends on a page with the last-page flag).
	eos bool
	// pageOff is where the page on which the packet ends starts.
	pageOff int64
}

// packetReader puts the packets of one logical stream together from the pages: the pages of other streams are skipped, a
// packet that goes on across pages is joined, and a packet whose start or middle was lost (a page missing in the sequence, or a
// page that says it goes on a packet that the reader does not have) is dropped.
type packetReader struct {
	pages  *pageReader
	serial uint32
	// partial is a packet that the next page goes on; lastSeq is the sequence number of the last page of the stream.
	partial    []byte
	hasPartial bool
	lastSeq    uint32
	haveSeq    bool
	// sawData says that a page of the stream other than its first was read.
	sawData bool
	// queue holds the packets of the last page that are not read yet, from queued; their bytes are in data, which is used
	// again for the next page (a packet's bytes are good until the next page is read: the headers are copied).
	queue  []packet
	queued int
	data   []byte
	// chain is the first page of another logical stream (a chained file), when one was met; the stream ends there.
	chain *page
	// lost counts the packets that were dropped, for the tests.
	lost int
}

func newPacketReader(pages *pageReader, serial uint32) *packetReader {
	return &packetReader{pages: pages, serial: serial}
}

// restart forgets what was read, after a seek of the pages.
func (r *packetReader) restart() {
	r.partial, r.hasPartial, r.haveSeq, r.queue, r.queued, r.chain = r.partial[:0], false, false, r.queue[:0], 0, nil
	r.sawData = true // a restart is in the middle of the stream
}

// next returns the next packet, or ok false at the end of the stream (the end of the file, or a page of another stream with
// the first-page flag: the next link of a chained file, which chain then holds).
func (r *packetReader) next() (packet, bool, error) {
	for r.queued == len(r.queue) {
		if r.chain != nil {
			return packet{}, false, nil
		}
		p, err := r.pages.next()
		if err != nil {
			return packet{}, false, err
		}
		if p == nil {
			return packet{}, false, nil
		}
		if p.flags&flagFirst != 0 && r.sawData {
			// The first page of a logical stream after pages of this one that were not its first: the next link of a chained
			// file (whose serial number may be this one's). The first pages of the streams of a multiplexed file come before.
			c := *p // the page is the reader's
			r.chain = &c
			continue
		}
		if p.serial != r.serial {
			continue
		}
		r.addPage(p)
	}
	pk := r.queue[r.queued]
	r.queued++
	return pk, true, nil
}

// addPage splits a page of the stream into its packets; the queue is empty.
func (r *packetReader) addPage(p *page) {
	r.queue, r.queued, r.data = r.queue[:0], 0, r.data[:0]
	if r.haveSeq && p.sequence != r.lastSeq+1 {
		// A page was lost: the packet it went on is not whole.
		r.dropPartial()
	}
	r.lastSeq, r.haveSeq = p.sequence, true
	if p.flags&flagFirst == 0 {
		r.sawData = true
	}
	continued := p.flags&flagContinued != 0
	if !continued {
		r.dropPartial()
	}
	skip := continued && !r.hasPartial // the end of a packet whose start was not read
	start := 0
	off := 0
	for i, s := range p.segments {
		off += int(s)
		if s == 255 && i < len(p.segments)-1 {
			continue
		}
		if s == 255 {
			// The packet goes on on the next page.
			if !skip {
				r.appendPartial(p.body[start:off])
			}
			break
		}
		data := p.body[start:off]
		start = off
		if skip {
			skip = false
			r.lost++
			continue
		}
		from := len(r.data)
		if r.hasPartial {
			r.appendPartial(data)
			r.data = append(r.data, r.partial...)
			r.partial, r.hasPartial = r.partial[:0], false
		} else {
			r.data = append(r.data, data...)
		}
		r.queue = append(r.queue, packet{data: r.data[from:len(r.data):len(r.data)], granule: -1, pageOff: p.offset})
	}
	if len(r.queue) > 0 {
		// The packets point into data, which may have moved as it grew.
		off := 0
		for i := range r.queue {
			n := len(r.queue[i].data)
			r.queue[i].data = r.data[off : off+n : off+n]
			off += n
		}
		last := &r.queue[len(r.queue)-1]
		last.granule = p.granule
		last.eos = p.flags&flagLast != 0
	}
}

func (r *packetReader) appendPartial(b []byte) {
	if len(r.partial)+len(b) > maxPacketSize {
		r.dropPartial()
		return
	}
	r.partial = append(r.partial, b...)
	r.hasPartial = true
}

func (r *packetReader) dropPartial() {
	if r.hasPartial {
		r.lost++
	}
	r.partial, r.hasPartial = r.partial[:0], false
}
