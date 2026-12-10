package avvideo

import (
	"testing"
	"time"

	"github.com/rm4n0s/glutter/internal/platform/darwin/layouttest"
)

// TestStructMirrorsMatchTheSDK checks the Go mirrors and the constants of the package against the headers of the SDK (skipped,
// with the install command, when the machine is not a Mac or has no Command Line Tools).
func TestStructMirrorsMatchTheSDK(t *testing.T) {
	layouttest.Check(t, layouttest.Spec{
		Headers: []string{"CoreMedia/CoreMedia.h", "CoreGraphics/CoreGraphics.h", "AVFoundation/AVFoundation.h"},
		Structs: []layouttest.Struct{
			layouttest.StructOf("CMTime", cmTime{}),
			layouttest.StructOf("CMTimeRange", cmTimeRange{}),
			layouttest.StructOf("CGAffineTransform", cgAffineTransform{}),
		},
		Consts: []layouttest.Const{
			{Name: "kCMTimeFlags_Valid", Value: cmTimeValid},
			{Name: "kCMTimeFlags_HasBeenRounded", Value: cmTimeHasBeenRounded},
			{Name: "kCMTimeFlags_PositiveInfinity", Value: cmTimePositiveInfinity},
			{Name: "kCMTimeFlags_NegativeInfinity", Value: cmTimeNegativeInfinity},
			{Name: "kCMTimeFlags_Indefinite", Value: cmTimeIndefinite},
			{Name: "AVPlayerItemStatusUnknown", Value: itemUnknown},
			{Name: "AVPlayerItemStatusReadyToPlay", Value: itemReady},
			{Name: "AVPlayerItemStatusFailed", Value: itemFailed},
			{Name: "AVPlayerTimeControlStatusWaitingToPlayAtSpecifiedRate", Value: timeControlWaiting},
			{Name: "AVErrorFileFormatNotRecognized", Value: avErrorFileFormatNotRecognized},
			{Name: "AVErrorDecoderNotFound", Value: avErrorDecoderNotFound},
			{Name: "AVErrorContentIsNotAuthorized", Value: avErrorContentIsNotAuthorized},
		},
	})
}

// TestCMTime turns durations into CMTimes and back, and reads the times that are not numbers as 0.
func TestCMTime(t *testing.T) {
	tests := []struct {
		name string
		t    cmTime
		want time.Duration
	}{
		{"two seconds at 48 kHz", cmTime{Value: 96000, Timescale: 48000, Flags: cmTimeValid}, 2 * time.Second},
		{"a frame at 15360", cmTime{Value: 512, Timescale: 15360, Flags: cmTimeValid}, 33333333 * time.Nanosecond},
		{"rounded", cmTime{Value: 1500, Timescale: 1000, Flags: cmTimeValid | cmTimeHasBeenRounded}, 1500 * time.Millisecond},
		{"not valid", cmTime{Value: 1, Timescale: 1}, 0},
		{"indefinite", cmTime{Flags: cmTimeValid | 0x10}, 0},
		{"positive infinity", cmTime{Flags: cmTimeValid | 0x4}, 0},
		{"of a duration", timeOf(1234 * time.Millisecond), 1234 * time.Millisecond},
	}
	for _, tt := range tests {
		if got := tt.t.duration(); got != tt.want {
			t.Errorf("%s: %v, want %v", tt.name, got, tt.want)
		}
	}
}

// TestTurned gives the size of a track as its transform shows it: a quarter turn swaps the sides.
func TestTurned(t *testing.T) {
	tests := []struct {
		name         string
		tf           cgAffineTransform
		wantW, wantH int
		identity     bool
	}{
		{"none", cgAffineTransform{A: 1, D: 1}, 320, 240, true},
		{"a quarter turn", cgAffineTransform{B: 1, C: -1, Tx: 240}, 240, 320, false},
		{"a half turn", cgAffineTransform{A: -1, D: -1, Tx: 320, Ty: 240}, 320, 240, false},
		{"a moved frame", cgAffineTransform{A: 1, D: 1, Tx: 5}, 320, 240, true},
	}
	for _, tt := range tests {
		w, h := turned(320, 240, tt.tf)
		if w != tt.wantW || h != tt.wantH || tt.tf.identity() != tt.identity {
			t.Errorf("%s: %dx%d identity %v, want %dx%d %v", tt.name, w, h, tt.tf.identity(), tt.wantW, tt.wantH, tt.identity)
		}
	}
}
