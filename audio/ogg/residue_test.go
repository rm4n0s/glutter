package ogg

import (
	"slices"
	"testing"
)

func TestResidueType0FillsEveryPartition(t *testing.T) {
	// A codebook of two vectors of 2 values, with the codewords 0 and 1 of one bit each.
	c := &codebook{dimensions: 2, entries: 2, codewordLengths: []uint8{1, 1}, lookupType: 2,
		multiplicands: []float32{1, 2, 3, 4}, codewords: make([]uint32, 2)}
	if !c.computeCodewords(c.codewordLengths, 2, nil) {
		t.Fatal("no codewords")
	}
	c.computeAcceleratedHuffman()
	tests := []struct {
		name   string
		bits   byte // the codewords, the first in the lowest bit
		offset int
		want   []float32
	}{
		// A partition of 4 samples is two vectors: the first goes to samples 0 and 2 of the partition, the second to 1 and 3.
		{"the first partition", 0b10, 0, []float32{1, 3, 2, 4, 0, 0, 0, 0}},
		{"the second partition", 0b01, 4, []float32{0, 0, 0, 0, 3, 1, 4, 2}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			v := &vorbis{}
			v.br.reset([]byte{tt.bits, 0, 0, 0})
			target := make([]float32, 8)
			if !v.residueDecode(c, target, tt.offset, 4, 0) {
				t.Fatal("the residue was not decoded")
			}
			if !slices.Equal(target, tt.want) {
				t.Errorf("%v, want %v", target, tt.want)
			}
		})
	}
}
