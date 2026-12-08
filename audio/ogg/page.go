package ogg

import (
	"encoding/binary"
	"io"

	"github.com/rm4n0s/errors"
)

// The Ogg encapsulation of RFC 3533: pages of up to 255 segments of up to 255 bytes, each with a header that has a capture
// pattern, flags, a granule position, a serial number, a sequence number and a CRC; packets are the runs of segments up to
// one shorter than 255, and may go on from a page to the next.

const (
	pageHeaderSize = 27
	maxPageSize    = pageHeaderSize + 255 + 255*255

	flagContinued = 0x01
	flagFirst     = 0x02
	flagLast      = 0x04
)

// crcTable is the table of the CRC of Ogg (the polynomial 0x04c11db7, not reflected, from 0), as stb_vorbis's crc32_init makes
// it.
var crcTable = func() (t [256]uint32) {
	for i := range t {
		s := uint32(i) << 24
		for range 8 {
			if s >= 1<<31 {
				s = s<<1 ^ 0x04c11db7
			} else {
				s <<= 1
			}
		}
		t[i] = s
	}
	return t
}()

func crcUpdate(crc uint32, b []byte) uint32 {
	for _, c := range b {
		crc = crc<<8 ^ crcTable[byte(crc>>24)^c]
	}
	return crc
}

// page is a page of an Ogg stream.
type page struct {
	// offset is where the page starts in the file, size how long it is.
	offset   int64
	size     int
	flags    byte
	granule  int64 // -1 when no packet ends on the page
	serial   uint32
	sequence uint32
	// segments is the lacing values, body the data they describe: both in the buffer of the reader, good until its next read.
	segments []byte
	body     []byte
}

// pageReader reads the pages of a file: it keeps a buffer of the file, finds the next capture pattern and checks the CRC
// of each page; a page whose CRC is wrong is skipped (the search goes on after its capture pattern).
type pageReader struct {
	src io.ReadSeeker
	// buf holds the bytes of the file from bufOff, n of them.
	buf    []byte
	bufOff int64
	n      int
	// pos is the offset of the next byte to look at; end is the end of the file (-1 when not known) and eof says that the
	// reader gave all it has.
	pos int64
	eof bool
	// cur is the page that next returned last.
	cur page
	// skipped counts the bytes that were not part of a valid page, for the tests.
	skipped int64
}

func newPageReader(src io.ReadSeeker, off int64) *pageReader {
	return &pageReader{src: src, buf: make([]byte, 2*maxPageSize), bufOff: off, pos: off}
}

// seek makes the next page the first one at or after off.
func (r *pageReader) seek(off int64) error {
	if off >= r.bufOff && off <= r.bufOff+int64(r.n) {
		r.pos = off
		return nil
	}
	if _, err := r.src.Seek(off, io.SeekStart); err != nil {
		return errors.NewErr(TagReadFailed, err).SetMetadata("while", "a seek", "offset", off)
	}
	r.bufOff, r.n, r.pos, r.eof = off, 0, off, false
	return nil
}

// fill makes at least want bytes from pos available in the buffer, or as many as the file has; it returns how many there are.
func (r *pageReader) fill(want int) (int, error) {
	have := int(r.bufOff + int64(r.n) - r.pos)
	if have >= want || r.eof {
		return have, nil
	}
	// Move what is left to the start of the buffer, and read after it.
	start := int(r.pos - r.bufOff)
	copy(r.buf, r.buf[start:r.n])
	r.n -= start
	r.bufOff = r.pos
	for r.n < want && !r.eof {
		m, err := r.src.Read(r.buf[r.n:])
		r.n += m
		if errors.Is(err, io.EOF) || (m == 0 && err == nil) {
			r.eof = true
			break
		}
		if err != nil {
			return r.n, errors.NewErr(TagReadFailed, err).SetMetadata("while", "a page", "offset", r.bufOff+int64(r.n))
		}
	}
	return r.n, nil
}

// next reads the next valid page; it returns nil at the end of the file. The page is the reader's, good until its next read.
func (r *pageReader) next() (*page, error) {
	for {
		have, err := r.fill(pageHeaderSize)
		if err != nil {
			return nil, err
		}
		if have < pageHeaderSize {
			r.skipped += int64(have)
			r.pos += int64(have)
			return nil, nil
		}
		b := r.buf[r.pos-r.bufOff:]
		if b[0] != 'O' || b[1] != 'g' || b[2] != 'g' || b[3] != 'S' || b[4] != 0 {
			r.pos++
			r.skipped++
			continue
		}
		nseg := int(b[26])
		size := pageHeaderSize + nseg
		if have < size {
			if have, err = r.fill(size); err != nil {
				return nil, err
			}
			b = r.buf[r.pos-r.bufOff:]
			if have < size {
				r.pos++
				r.skipped++
				continue
			}
		}
		for _, s := range b[pageHeaderSize:size] {
			size += int(s)
		}
		if have < size {
			if have, err = r.fill(size); err != nil {
				return nil, err
			}
			b = r.buf[r.pos-r.bufOff:]
			if have < size {
				r.pos++
				r.skipped++
				continue
			}
		}
		// The CRC is of the page with its CRC field taken as 0.
		want := binary.LittleEndian.Uint32(b[22:26])
		crc := crcUpdate(0, b[:22])
		crc = crcUpdate(crc, []byte{0, 0, 0, 0})
		crc = crcUpdate(crc, b[26:size])
		if crc != want {
			r.pos++
			r.skipped++
			continue
		}
		r.cur = page{
			offset:   r.pos,
			size:     size,
			flags:    b[5],
			granule:  int64(binary.LittleEndian.Uint64(b[6:14])),
			serial:   binary.LittleEndian.Uint32(b[14:18]),
			sequence: binary.LittleEndian.Uint32(b[18:22]),
			segments: b[pageHeaderSize : pageHeaderSize+nseg : pageHeaderSize+nseg],
			body:     b[pageHeaderSize+nseg : size : size],
		}
		p := &r.cur
		r.pos += int64(size)
		return p, nil
	}
}

// resync moves the reader of the file back to where the buffer ends, after another reader moved it.
func (r *pageReader) resync() error {
	if _, err := r.src.Seek(r.bufOff+int64(r.n), io.SeekStart); err != nil {
		return errors.NewErr(TagReadFailed, err).SetMetadata("while", "the return to the pages")
	}
	return nil
}
