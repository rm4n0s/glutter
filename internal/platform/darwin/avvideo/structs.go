package avvideo

import "time"

// The Go mirrors of the C structures of Core Media and Core Graphics that the engine passes to AVFoundation and gets back. They
// are in a file with no OS tag, so that their layout tests run wherever the SDK's headers are (structs_test.go).

// cmTimeValid is kCMTimeFlags_Valid.
const cmTimeValid = 1

// cmTime is Core Media's CMTime: value/timescale seconds.
type cmTime struct {
	Value     int64  `c:"value"`
	Timescale int32  `c:"timescale"`
	Flags     uint32 `c:"flags"`
	Epoch     int64  `c:"epoch"`
}

// cmTimeRange is Core Media's CMTimeRange.
type cmTimeRange struct {
	Start    cmTime `c:"start"`
	Duration cmTime `c:"duration"`
}

// cgAffineTransform is Core Graphics' CGAffineTransform.
type cgAffineTransform struct {
	A  float64 `c:"a"`
	B  float64 `c:"b"`
	C  float64 `c:"c"`
	D  float64 `c:"d"`
	Tx float64 `c:"tx"`
	Ty float64 `c:"ty"`
}

// timeOf is the CMTime of a duration, in nanoseconds.
func timeOf(d time.Duration) cmTime {
	return cmTime{Value: d.Nanoseconds(), Timescale: 1_000_000_000, Flags: cmTimeValid}
}

// duration is the time as a duration; 0 for a time that is not valid or not numeric (indefinite, infinite).
func (t cmTime) duration() time.Duration {
	if t.Flags&cmTimeValid == 0 || t.Flags&(cmTimePositiveInfinity|cmTimeNegativeInfinity|cmTimeIndefinite) != 0 || t.Timescale <= 0 {
		return 0
	}
	sec := t.Value / int64(t.Timescale)
	rem := t.Value % int64(t.Timescale)
	return time.Duration(sec)*time.Second + time.Duration(rem)*time.Second/time.Duration(t.Timescale)
}

// The other flags of a CMTime: kCMTimeFlags_HasBeenRounded (still a number), and those of the times that are not numbers.
const (
	cmTimeHasBeenRounded   = 2
	cmTimePositiveInfinity = 4
	cmTimeNegativeInfinity = 8
	cmTimeIndefinite       = 16
)

// turned is the size of a track of natural size w×h shown with the transform: its sides swap when it turns by a quarter.
func turned(w, h float64, t cgAffineTransform) (int, int) {
	tw, th := t.A*w+t.C*h, t.B*w+t.D*h
	if tw < 0 {
		tw = -tw
	}
	if th < 0 {
		th = -th
	}
	return int(tw + 0.5), int(th + 0.5)
}

// identity says whether the transform leaves the frames as they are (a move does not count: the frames are drawn whole).
func (t cgAffineTransform) identity() bool { return t.A == 1 && t.B == 0 && t.C == 0 && t.D == 1 }

// timeControlWaiting is AVPlayerTimeControlStatusWaitingToPlayAtSpecifiedRate.
const timeControlWaiting = 1
