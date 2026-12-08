package mp3

import (
	"bytes"
	"io"
	"testing"

	"github.com/rm4n0s/errors"
)

// BenchmarkDecode decodes files through a Decoder, as a stream that plays them does, and reports how many seconds of sound a
// second of CPU decodes (realtime-x).
func BenchmarkDecode(b *testing.B) {
	for _, name := range []string{"long-44k-vbr", "long-22k-mono", "cbr320-48k-stereo", "layer2-44k-stereo", "layer1-44k-stereo"} {
		b.Run(name, func(b *testing.B) {
			data := readFile(b, name+".mp3")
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
