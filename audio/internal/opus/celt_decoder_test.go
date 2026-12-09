package opus

import (
	"testing"

	"github.com/rm4n0s/errors"
)

// TestCELTDecoderErrors checks the errors of the CELT decoder and their routes.
func TestCELTDecoderErrors(t *testing.T) {
	tests := []struct {
		name   string
		run    func() error
		route  string
		reason string
	}{
		{"three channels", func() error {
			var d celtDecoder
			return d.init(48000, 3)
		}, "celtDecoder.init.OpusDecoderInvalid", ""},
		{"a rate Opus does not have", func() error {
			var d celtDecoder
			return d.init(44100, 2)
		}, "celtDecoder.init.OpusDecoderInvalid", ""},
		{"a frame size CELT does not have", func() error {
			return decodeOne(make([]byte, 10), 2*maxFrame, 100)
		}, "decodeOne->celtDecoder.decode.OpusPacketInvalid", "frame size"},
		{"a frame longer than 1275 bytes", func() error {
			return decodeOne(make([]byte, maxPacket+1), 2*maxFrame, maxFrame)
		}, "decodeOne->celtDecoder.decode.OpusPacketInvalid", "frame too long"},
		{"an output shorter than the frame", func() error {
			return decodeOne(make([]byte, 10), maxFrame, maxFrame)
		}, "decodeOne->celtDecoder.decode.OpusPacketInvalid", "output too short"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.run()
			appErr, ok := errors.FromError(err)
			if !ok {
				t.Fatalf("expected *errors.Error, got %T (%v)", err, err)
			}
			if !appErr.HasRoute(tt.route) {
				t.Errorf("unexpected failure path: %s", appErr.Route())
			}
			if tt.reason != "" && appErr.Metadata["reason"] != tt.reason {
				t.Errorf("reason %v, want %q", appErr.Metadata["reason"], tt.reason)
			}
		})
	}
}

// decodeOne decodes data with a new stereo decoder into an output of pcmLen samples.
func decodeOne(data []byte, pcmLen, frameSize int) error {
	d := new(celtDecoder)
	if err := d.init(48000, 2); err != nil {
		return err
	}
	_, err := d.decode(data, make([]float32, pcmLen), frameSize, nil, false)
	return err
}
