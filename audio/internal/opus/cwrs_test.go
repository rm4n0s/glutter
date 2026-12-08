package opus

import (
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// referenceDir is the libopus checkout of scripts/fetch-reference.sh; the tests that read it skip without it.
func referenceDir(t *testing.T) string {
	t.Helper()
	dir := filepath.Join("..", "..", "..", "reference", "opus")
	if _, err := os.Stat(filepath.Join(dir, "celt", "cwrs.c")); err != nil {
		t.Skip("reference/opus is missing: run scripts/fetch-reference.sh")
	}
	return dir
}

// TestPVQTableMatchesLibopus compares the computed table with CELT_PVQ_U_DATA of cwrs.c (the rows of a standard mode), at every
// entry that a row of CELT_PVQ_U_ROW can reach.
func TestPVQTableMatchesLibopus(t *testing.T) {
	src, err := os.ReadFile(filepath.Join(referenceDir(t), "celt", "cwrs.c"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(src)
	start := strings.Index(text, "CELT_PVQ_U_DATA[1272]={")
	if start < 0 {
		t.Fatal("cwrs.c has no CELT_PVQ_U_DATA[1272]")
	}
	// The data follows the #endif of the declaration; the rows of the custom modes are left out.
	lines := strings.Split(text[start:], "\n")[1:]
	var data []uint32
	skip, started := false, false
	num := regexp.MustCompile(`\d+`)
	comment := regexp.MustCompile(`/\*.*?\*/`)
	for _, l := range lines {
		l = strings.TrimSpace(l)
		switch {
		case !started:
			if l == "#endif" {
				started = true
			}
			continue
		case strings.HasPrefix(l, "#if"):
			skip = true
			continue
		case l == "#endif":
			skip = false
			continue
		}
		if strings.HasPrefix(l, "};") {
			break
		}
		if skip {
			continue
		}
		for _, n := range num.FindAllString(comment.ReplaceAllString(l, ""), -1) {
			v, err := strconv.ParseUint(n, 10, 32)
			if err != nil {
				t.Fatal(err)
			}
			data = append(data, uint32(v))
		}
	}
	if len(data) != 1272 {
		t.Fatalf("read %d values of CELT_PVQ_U_DATA, want 1272", len(data))
	}
	offsets := []int{0, 176, 351, 525, 698, 870, 1041, 1131, 1178, 1207, 1226, 1240, 1248, 1254, 1257}
	checked := 0
	for i, off := range offsets {
		end := len(data)
		if i+1 < len(offsets) {
			end = offsets[i+1] + i + 1
		}
		for j := i; off+j < end && off+j < len(data); j++ {
			if got, want := pvqU[i][j], data[off+j]; got != want {
				t.Errorf("U(%d,%d) = %d, want %d", i, j, got, want)
			}
			checked++
		}
	}
	if checked < 1000 {
		t.Errorf("checked %d entries", checked)
	}
}

// TestCWRSIRoundTrip decodes every index of small bands and checks that each gives a distinct vector with k pulses.
func TestCWRSIRoundTrip(t *testing.T) {
	for _, tt := range []struct{ n, k int }{{2, 1}, {2, 5}, {3, 3}, {4, 2}, {5, 4}, {8, 3}, {3, 10}} {
		seen := map[string]bool{}
		v := pvqV(tt.n, tt.k)
		y := make([]int, tt.n)
		for i := range v {
			yy := cwrsi(tt.n, tt.k, i, y)
			sum, energy := 0, 0
			for _, p := range y {
				sum += max(p, -p)
				energy += p * p
			}
			if sum != tt.k || float32(energy) != yy {
				t.Fatalf("n=%d k=%d i=%d: %v has %d pulses, energy %v", tt.n, tt.k, i, y, sum, yy)
			}
			key := strconv.Itoa(len(y))
			for _, p := range y {
				key += "," + strconv.Itoa(p)
			}
			if seen[key] {
				t.Fatalf("n=%d k=%d: %v twice", tt.n, tt.k, y)
			}
			seen[key] = true
		}
	}
}
