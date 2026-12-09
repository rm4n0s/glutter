package opustables

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/rm4n0s/errors"
)

// referenceDir is the libopus checkout of scripts/fetch-reference.sh; the tests that read it skip without it.
func referenceDir(t *testing.T) string {
	t.Helper()
	dir := filepath.Join("..", "..", "..", "..", defaultReference)
	if _, err := os.Stat(filepath.Join(dir, "celt", "static_modes_float.h")); err != nil {
		t.Skipf("no libopus sources (scripts/fetch-reference.sh): %v", err)
	}
	return dir
}

func TestValues(t *testing.T) {
	tests := []struct {
		body string
		want []string
	}{
		{"1, 2, 3", []string{"1", "2", "3"}},
		{"-1.5f, 0.25f, 3.0517578e-05f", []string{"-1.5", "0.25", "3.0517578e-05"}},
		{"{0.3f, -0.1f}, {1e3, 2}", []string{"0.3", "-0.1", "1e3", "2"}},
		{"480, 17476, 0, {5, 96, 3, 32}, fft_bitrev480", []string{"480", "17476", "0", "5", "96", "3", "32"}},
		{"QCONST16(0.5f, 15), x1y2", []string{"0.5", "15"}},
	}
	for _, tt := range tests {
		if got := values(tt.body); !slices.Equal(got, tt.want) {
			t.Errorf("values(%q) = %q, want %q", tt.body, got, tt.want)
		}
	}
}

func TestBody(t *testing.T) {
	text := `/* a comment */
static const opus_int16 eband5ms[] = {
/*0  200 400 600*/
  0,  1,  2,  3
};
static const unsigned char e_prob_model[4][2][42] = {
   {72, 127}, /* inner */ {65, 129}
};
static const opus_val16 window120[120] = {
   6.7286966e-05f, 0.00060551348f,
};`
	tests := []struct {
		name string
		want []string
		ok   bool
	}{
		{"eband5ms", []string{"0", "1", "2", "3"}, true},
		{"e_prob_model", []string{"72", "127", "65", "129"}, true},
		{"window120", []string{"6.7286966e-05", "0.00060551348"}, true},
		{"cache_bits50", nil, false},
	}
	for _, tt := range tests {
		b, ok := body(text, tt.name)
		if ok != tt.ok {
			t.Fatalf("body(%q) found %v, want %v", tt.name, ok, tt.ok)
		}
		if got := values(b); ok && !slices.Equal(got, tt.want) {
			t.Errorf("values of %s = %q, want %q", tt.name, got, tt.want)
		}
	}
}

// TestGeneratedTablesAreCurrent generates the tables from reference/opus and compares them with audio/internal/opus/tables_gen.go
// and silk_tables_gen.go.
func TestGeneratedTablesAreCurrent(t *testing.T) {
	ref := referenceDir(t)
	out := t.TempDir()
	if err := Run([]string{"-reference", ref, "-out", out}); err != nil {
		t.Fatal(err)
	}
	var got []byte
	for _, name := range []string{"tables_gen.go", "silk_tables_gen.go"} {
		code, err := os.ReadFile(filepath.Join(out, name))
		if err != nil {
			t.Fatal(err)
		}
		want, err := os.ReadFile(filepath.Join("..", "..", "..", "..", defaultOutDir, name))
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(code, want) {
			t.Errorf("audio/internal/opus/%s is not what glutter-gen opustables writes: run go generate ./audio/internal/opus", name)
		}
		got = append(got, code...)
	}
	for _, want := range []string{"var eband5ms = [22]int16{", "var window120 = [120]float32{", "var fftTwiddles480 = [480]kissCpx{", "var silkResamplerFracFIR12 = [48]int16{",
		"{nfft: 480, scale: 0.0020833334, shift: -1, factors: [16]int16{5, 96, 3, 32, 4, 8, 2, 4, 4, 1, 0, 0, 0, 0, 0, 0}, bitrev: fftBitrev480[:]},"} {
		if !strings.Contains(string(got), want) {
			t.Errorf("the tables lack %q", want)
		}
	}
}

func TestRunErrorsHaveTheirRoutes(t *testing.T) {
	missingTables := t.TempDir()
	for _, tb := range append(append([]table{}, tables...), silkTables...) {
		path := filepath.Join(missingTables, tb.file)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("/* nothing */\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	tests := []struct {
		name  string
		args  func(t *testing.T) []string
		route string
	}{
		{"an unknown flag", func(*testing.T) []string { return []string{"-nope"} }, "Run.OpusTablesBadFlags"},
		{"no reference", func(t *testing.T) []string { return []string{"-reference", t.TempDir(), "-out", t.TempDir()} },
			"Run.OpusTablesReadFailed"},
		{"a missing table", func(t *testing.T) []string { return []string{"-reference", missingTables, "-out", t.TempDir()} },
			"Run->generate->writeTables.OpusTablesTableMissing"},
		{"an output directory that is missing", func(t *testing.T) []string {
			return []string{"-reference", referenceDir(t), "-out", filepath.Join(t.TempDir(), "missing")}
		}, "Run.OpusTablesWriteFailed"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := Run(tt.args(t))
			appErr, ok := errors.FromError(err)
			if !ok {
				t.Fatalf("expected *errors.Error, got %T (%v)", err, err)
			}
			if !appErr.HasRoute(tt.route) {
				t.Errorf("unexpected failure path: %s", appErr.Route())
			}
		})
	}
}

// TestGenerateErrorsHaveTheirRoutes gives generate tables that it cannot use.
func TestGenerateErrorsHaveTheirRoutes(t *testing.T) {
	text := ""
	for _, tb := range tables {
		text += "static const int " + tb.cName + "[] = {1, 2};\n"
	}
	tests := []struct {
		name  string
		files func() map[string]string
		route string
	}{
		{"an FFT state that is missing", func() map[string]string {
			return map[string]string{"celt/modes.c": text, "celt/quant_bands.c": text, "celt/static_modes_float.h": text}
		}, "generate.OpusTablesTableMissing"},
		{"a complex table with an odd number of values", func() map[string]string {
			odd := strings.Replace(text, "fft_twiddles48000_960[] = {1, 2}", "fft_twiddles48000_960[] = {1, 2, 3}", 1)
			return map[string]string{"celt/modes.c": odd, "celt/quant_bands.c": odd, "celt/static_modes_float.h": odd}
		}, "generate->writeTables.OpusTablesTableMissing"},
		{"a table of macros", func() map[string]string {
			macros := strings.Replace(text, "eband5ms[] = {1, 2}", "eband5ms[] = {OFFSET_VL_Q10}", 1)
			return map[string]string{"celt/modes.c": macros, "celt/quant_bands.c": macros, "celt/static_modes_float.h": macros}
		}, "generate->writeTables.OpusTablesTableMissing"},
		{"a value that is no Go number", func() map[string]string {
			bad := strings.Replace(text, "eband5ms[] = {1, 2}", "eband5ms[] = {08}", 1)
			state := ""
			for _, s := range fftStates {
				state += "static const kiss_fft_state " + s.cName + " = {480, 0.5f, -1, {5, 96, 3, 32, 4, 8, 2, 4, 4, 1, 0, 0, 0, 0, 0, 0}};\n"
			}
			return map[string]string{"celt/modes.c": bad, "celt/quant_bands.c": bad, "celt/static_modes_float.h": bad + state}
		}, "generate.OpusTablesFormatFailed"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := generate(tt.files())
			appErr, ok := errors.FromError(err)
			if !ok {
				t.Fatalf("expected *errors.Error, got %T (%v)", err, err)
			}
			if !appErr.HasRoute(tt.route) {
				t.Errorf("unexpected failure path: %s", appErr.Route())
			}
		})
	}
}
