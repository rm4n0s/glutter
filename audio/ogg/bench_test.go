package ogg

import (
	"bytes"
	"io"
	"testing"

	"github.com/rm4n0s/errors"
)

// BenchmarkDecode decodes files through a Decoder, as a stream that plays them does, and reports how many seconds of sound a
// second of CPU decodes (realtime-x).
func BenchmarkDecode(b *testing.B) {
	for _, name := range []string{"long-44k", "q10-44k-noise", "q6-48k-stereo", "q2-22k-5.1", "q-1-8k-mono",
		"opus-long-stereo", "opus-510k-stereo-music", "opus-320k-7.1-music", "opus-6k-mono-speech"} {
		b.Run(name, func(b *testing.B) {
			data := readFile(b, name+".ogg")
			a, err := DecodeBytes(data)
			if err != nil {
				b.Fatal(err)
			}
			buf := make([]float32, 4096*a.Format.Channels)
			b.ReportAllocs()
			b.ResetTimer()
			for b.Loop() {
				dec, err := NewDecoder(b.Context(), bytes.NewReader(data))
				if err != nil {
					b.Fatal(err)
				}
				for {
					_, err := dec.Read(buf)
					if errors.Is(err, io.EOF) {
						break
					}
					if err != nil {
						b.Fatal(err)
					}
				}
			}
			seconds := a.Duration().Seconds() * float64(b.N)
			b.ReportMetric(seconds/b.Elapsed().Seconds(), "realtime-x")
		})
	}
}
