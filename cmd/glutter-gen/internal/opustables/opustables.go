// Package opustables implements the `glutter-gen opustables` subcommand, which copies the constant tables of libopus's decoder
// (the static CELT mode of 48 kHz in celt/static_modes_float.h, the band edges and allocation of celt/modes.c) into Go arrays for
// audio/internal/opus (SPEC §28.3, M82), as the SDL tables are copied.
//
// Flutter: no counterpart.
package opustables

import (
	"bytes"
	"flag"
	"fmt"
	"go/format"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/rm4n0s/errors"
)

const (
	defaultReference = "reference/opus"
	defaultOutDir    = "audio/internal/opus"
)

// table is one C array to copy: its file under the reference, its C name, the Go name and the Go element type ("float32",
// "int16", "uint8", "int8" or "cpx" for a complex pair).
type table struct {
	file, cName, goName, goType string
}

// tables are the arrays of the CELT decoder, in the order they are written into tables_gen.go.
var tables = []table{
	{"celt/modes.c", "eband5ms", "eband5ms", "int16"},
	{"celt/modes.c", "band_allocation", "bandAllocation", "uint8"},
	{"celt/quant_bands.c", "e_prob_model", "eProbModel", "uint8"},
	{"celt/static_modes_float.h", "window120", "window120", "float32"},
	{"celt/static_modes_float.h", "logN400", "logN400", "int16"},
	{"celt/static_modes_float.h", "cache_index50", "cacheIndex50", "int16"},
	{"celt/static_modes_float.h", "cache_bits50", "cacheBits50", "uint8"},
	{"celt/static_modes_float.h", "cache_caps50", "cacheCaps50", "uint8"},
	{"celt/static_modes_float.h", "fft_twiddles48000_960", "fftTwiddles480", "cpx"},
	{"celt/static_modes_float.h", "fft_bitrev480", "fftBitrev480", "int16"},
	{"celt/static_modes_float.h", "fft_bitrev240", "fftBitrev240", "int16"},
	{"celt/static_modes_float.h", "fft_bitrev120", "fftBitrev120", "int16"},
	{"celt/static_modes_float.h", "fft_bitrev60", "fftBitrev60", "int16"},
	{"celt/static_modes_float.h", "mdct_twiddles960", "mdctTwiddles960", "float32"},
}

// silkTables are the arrays of the SILK decoder, in the order they are written into silk_tables_gen.go.
var silkTables = []table{
	{"silk/tables_gain.c", "silk_gain_iCDF", "silkGainICDF", "uint8"},
	{"silk/tables_gain.c", "silk_delta_gain_iCDF", "silkDeltaGainICDF", "uint8"},
	{"silk/tables_LTP.c", "silk_LTP_per_index_iCDF", "silkLTPPerIndexICDF", "uint8"},
	{"silk/tables_LTP.c", "silk_LTP_gain_iCDF_0", "silkLTPGainICDF0", "uint8"},
	{"silk/tables_LTP.c", "silk_LTP_gain_iCDF_1", "silkLTPGainICDF1", "uint8"},
	{"silk/tables_LTP.c", "silk_LTP_gain_iCDF_2", "silkLTPGainICDF2", "uint8"},
	{"silk/tables_LTP.c", "silk_LTP_gain_vq_0", "silkLTPGainVQ0", "int8"},
	{"silk/tables_LTP.c", "silk_LTP_gain_vq_1", "silkLTPGainVQ1", "int8"},
	{"silk/tables_LTP.c", "silk_LTP_gain_vq_2", "silkLTPGainVQ2", "int8"},
	{"silk/tables_NLSF_CB_NB_MB.c", "silk_NLSF_CB1_NB_MB_Q8", "silkNLSFCB1NBMBQ8", "uint8"},
	{"silk/tables_NLSF_CB_NB_MB.c", "silk_NLSF_CB1_Wght_Q9", "silkNLSFCB1WghtQ9", "int16"},
	{"silk/tables_NLSF_CB_NB_MB.c", "silk_NLSF_CB1_iCDF_NB_MB", "silkNLSFCB1ICDFNBMB", "uint8"},
	{"silk/tables_NLSF_CB_NB_MB.c", "silk_NLSF_CB2_SELECT_NB_MB", "silkNLSFCB2SelectNBMB", "uint8"},
	{"silk/tables_NLSF_CB_NB_MB.c", "silk_NLSF_CB2_iCDF_NB_MB", "silkNLSFCB2ICDFNBMB", "uint8"},
	{"silk/tables_NLSF_CB_NB_MB.c", "silk_NLSF_PRED_NB_MB_Q8", "silkNLSFPredNBMBQ8", "uint8"},
	{"silk/tables_NLSF_CB_NB_MB.c", "silk_NLSF_DELTA_MIN_NB_MB_Q15", "silkNLSFDeltaMinNBMBQ15", "int16"},
	{"silk/tables_NLSF_CB_WB.c", "silk_NLSF_CB1_WB_Q8", "silkNLSFCB1WBQ8", "uint8"},
	{"silk/tables_NLSF_CB_WB.c", "silk_NLSF_CB1_WB_Wght_Q9", "silkNLSFCB1WBWghtQ9", "int16"},
	{"silk/tables_NLSF_CB_WB.c", "silk_NLSF_CB1_iCDF_WB", "silkNLSFCB1ICDFWB", "uint8"},
	{"silk/tables_NLSF_CB_WB.c", "silk_NLSF_CB2_SELECT_WB", "silkNLSFCB2SelectWB", "uint8"},
	{"silk/tables_NLSF_CB_WB.c", "silk_NLSF_CB2_iCDF_WB", "silkNLSFCB2ICDFWB", "uint8"},
	{"silk/tables_NLSF_CB_WB.c", "silk_NLSF_PRED_WB_Q8", "silkNLSFPredWBQ8", "uint8"},
	{"silk/tables_NLSF_CB_WB.c", "silk_NLSF_DELTA_MIN_WB_Q15", "silkNLSFDeltaMinWBQ15", "int16"},
	{"silk/tables_other.c", "silk_stereo_pred_quant_Q13", "silkStereoPredQuantQ13", "int16"},
	{"silk/tables_other.c", "silk_stereo_pred_joint_iCDF", "silkStereoPredJointICDF", "uint8"},
	{"silk/tables_other.c", "silk_stereo_only_code_mid_iCDF", "silkStereoOnlyCodeMidICDF", "uint8"},
	{"silk/tables_other.c", "silk_LBRR_flags_2_iCDF", "silkLBRRFlags2ICDF", "uint8"},
	{"silk/tables_other.c", "silk_LBRR_flags_3_iCDF", "silkLBRRFlags3ICDF", "uint8"},
	{"silk/tables_other.c", "silk_lsb_iCDF", "silkLSBICDF", "uint8"},
	{"silk/tables_other.c", "silk_LTPscale_iCDF", "silkLTPScaleICDF", "uint8"},
	{"silk/tables_other.c", "silk_type_offset_VAD_iCDF", "silkTypeOffsetVADICDF", "uint8"},
	{"silk/tables_other.c", "silk_type_offset_no_VAD_iCDF", "silkTypeOffsetNoVADICDF", "uint8"},
	{"silk/tables_other.c", "silk_NLSF_interpolation_factor_iCDF", "silkNLSFInterpolationFactorICDF", "uint8"},
	{"silk/tables_other.c", "silk_LTPScales_table_Q14", "silkLTPScalesTableQ14", "int16"},
	{"silk/tables_other.c", "silk_uniform3_iCDF", "silkUniform3ICDF", "uint8"},
	{"silk/tables_other.c", "silk_uniform4_iCDF", "silkUniform4ICDF", "uint8"},
	{"silk/tables_other.c", "silk_uniform5_iCDF", "silkUniform5ICDF", "uint8"},
	{"silk/tables_other.c", "silk_uniform6_iCDF", "silkUniform6ICDF", "uint8"},
	{"silk/tables_other.c", "silk_uniform8_iCDF", "silkUniform8ICDF", "uint8"},
	{"silk/tables_other.c", "silk_NLSF_EXT_iCDF", "silkNLSFExtICDF", "uint8"},
	{"silk/table_LSF_cos.c", "silk_LSFCosTab_FIX_Q12", "silkLSFCosTabFIXQ12", "int16"},
	{"silk/tables_pitch_lag.c", "silk_pitch_lag_iCDF", "silkPitchLagICDF", "uint8"},
	{"silk/tables_pitch_lag.c", "silk_pitch_delta_iCDF", "silkPitchDeltaICDF", "uint8"},
	{"silk/tables_pitch_lag.c", "silk_pitch_contour_iCDF", "silkPitchContourICDF", "uint8"},
	{"silk/tables_pitch_lag.c", "silk_pitch_contour_NB_iCDF", "silkPitchContourNBICDF", "uint8"},
	{"silk/tables_pitch_lag.c", "silk_pitch_contour_10_ms_iCDF", "silkPitchContour10msICDF", "uint8"},
	{"silk/tables_pitch_lag.c", "silk_pitch_contour_10_ms_NB_iCDF", "silkPitchContour10msNBICDF", "uint8"},
	{"silk/tables_pulses_per_block.c", "silk_pulses_per_block_iCDF", "silkPulsesPerBlockICDF", "uint8"},
	{"silk/tables_pulses_per_block.c", "silk_rate_levels_iCDF", "silkRateLevelsICDF", "uint8"},
	{"silk/tables_pulses_per_block.c", "silk_shell_code_table0", "silkShellCodeTable0", "uint8"},
	{"silk/tables_pulses_per_block.c", "silk_shell_code_table1", "silkShellCodeTable1", "uint8"},
	{"silk/tables_pulses_per_block.c", "silk_shell_code_table2", "silkShellCodeTable2", "uint8"},
	{"silk/tables_pulses_per_block.c", "silk_shell_code_table3", "silkShellCodeTable3", "uint8"},
	{"silk/tables_pulses_per_block.c", "silk_shell_code_table_offsets", "silkShellCodeTableOffsets", "uint8"},
	{"silk/tables_pulses_per_block.c", "silk_sign_iCDF", "silkSignICDF", "uint8"},
	{"silk/pitch_est_tables.c", "silk_CB_lags_stage2", "silkCBLagsStage2", "int8"},
	{"silk/pitch_est_tables.c", "silk_CB_lags_stage3", "silkCBLagsStage3", "int8"},
	{"silk/pitch_est_tables.c", "silk_CB_lags_stage2_10_ms", "silkCBLagsStage210ms", "int8"},
	{"silk/pitch_est_tables.c", "silk_CB_lags_stage3_10_ms", "silkCBLagsStage310ms", "int8"},
	{"silk/resampler_rom.c", "silk_resampler_frac_FIR_12", "silkResamplerFracFIR12", "int16"},
}

// fftStates are the kiss_fft_state structs of the four MDCT sizes of the 48 kHz mode, with the Go name of their bit-reversal table.
var fftStates = []struct{ cName, bitrev string }{
	{"fft_state48000_960_0", "fftBitrev480"},
	{"fft_state48000_960_1", "fftBitrev240"},
	{"fft_state48000_960_2", "fftBitrev120"},
	{"fft_state48000_960_3", "fftBitrev60"},
}

// Run executes `glutter-gen opustables [-reference dir] [-out dir]`: it reads the libopus sources under the reference directory and
// writes tables_gen.go to the output directory.
//
// Flutter: no counterpart
func Run(args []string) error {
	flags := flag.NewFlagSet("opustables", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	reference := flags.String("reference", defaultReference, "directory with the libopus sources (see scripts/fetch-reference.sh)")
	outDir := flags.String("out", defaultOutDir, "directory to write tables_gen.go to")
	if err := flags.Parse(args); err != nil {
		return errors.NewErr(tagOpusTablesBadFlags, err).SetMetadata("args", args)
	}
	files := map[string]string{}
	for _, t := range append(append([]table{}, tables...), silkTables...) {
		if _, ok := files[t.file]; ok {
			continue
		}
		path := filepath.Join(*reference, t.file)
		text, err := os.ReadFile(path)
		if err != nil {
			return errors.NewErr(tagOpusTablesReadFailed, err).SetMetadata("file", path)
		}
		files[t.file] = string(text)
	}
	code, err := generate(files)
	if err != nil {
		return err
	}
	silkCode, err := generateSilk(files)
	if err != nil {
		return err
	}
	for _, f := range []struct {
		name string
		code []byte
	}{{"tables_gen.go", code}, {"silk_tables_gen.go", silkCode}} {
		out := filepath.Join(*outDir, f.name)
		if old, err := os.ReadFile(out); err == nil && bytes.Equal(old, f.code) {
			continue
		}
		if err := os.WriteFile(out, f.code, 0o644); err != nil {
			return errors.NewErr(tagOpusTablesWriteFailed, err).SetMetadata("file", out)
		}
	}
	return nil
}

var (
	commentRE = regexp.MustCompile(`(?s)/\*.*?\*/`)
	valueRE   = regexp.MustCompile(`-?[0-9]+(?:\.[0-9]*)?(?:[eE][-+]?[0-9]+)?f?`)
	// identRE matches a C identifier (not the f or e inside a number), which values drops: fft_bitrev480 is no number.
	identRE = regexp.MustCompile(`\b[A-Za-z_][A-Za-z_0-9]*`)
)

// body returns the text between the braces of the first definition of the C array or struct name in text, without comments.
func body(text, name string) (string, bool) {
	re := regexp.MustCompile(`(?m)^(?:silk_DWORD_ALIGN )?(?:static )?const [A-Za-z_0-9 ]+\s` + regexp.QuoteMeta(name) +
		`\s*(?:\[[^\]]*\]\s*)*=\s*\{`)
	loc := re.FindStringIndex(text)
	if loc == nil {
		return "", false
	}
	rest := text[loc[1]:]
	end := strings.Index(rest, "};")
	if end < 0 {
		return "", false
	}
	return commentRE.ReplaceAllString(rest[:end], ""), true
}

// values returns the numbers of a body, as Go literals (no "f" suffix).
func values(b string) []string {
	var out []string
	for _, v := range valueRE.FindAllString(identRE.ReplaceAllString(b, " "), -1) {
		out = append(out, strings.TrimSuffix(v, "f"))
	}
	return out
}

func generate(files map[string]string) ([]byte, error) {
	var b bytes.Buffer
	b.WriteString("// Code generated by glutter-gen opustables; DO NOT EDIT.\n")
	b.WriteString("// The tables are copied from libopus 1.6.1 (BSD-3-Clause, third_party/opus/LICENSE); a table of several dimensions is flattened.\n\n")
	b.WriteString("package opus\n\n")
	if err := writeTables(&b, files, tables); err != nil {
		return nil, err
	}
	b.WriteString("// fftStates are the kiss_fft_state structs of the 48 kHz mode (fft_state48000_960_0 to _3 of celt/static_modes_float.h).\n")
	b.WriteString("var fftStates = [4]fftState{\n")
	for _, s := range fftStates {
		body, ok := body(files["celt/static_modes_float.h"], s.cName)
		if !ok {
			return nil, errors.New(tagOpusTablesTableMissing, "an FFT state of libopus is missing", "table", s.cName)
		}
		vals := values(body)
		if len(vals) < 3+16 {
			return nil, errors.New(tagOpusTablesTableMissing, "an FFT state of libopus is not as expected", "table", s.cName,
				"values", len(vals))
		}
		fmt.Fprintf(&b, "{nfft: %s, scale: %s, shift: %s, factors: [16]int16{%s}, bitrev: %s[:]},\n",
			vals[0], vals[1], vals[2], strings.Join(vals[3:19], ", "), s.bitrev)
	}
	b.WriteString("}\n")
	code, err := format.Source(b.Bytes())
	if err != nil {
		return nil, errors.NewErr(tagOpusTablesFormatFailed, err)
	}
	return code, nil
}

// writeTables writes the Go arrays of ts into b.
func writeTables(b *bytes.Buffer, files map[string]string, ts []table) error {
	for _, t := range ts {
		body, ok := body(files[t.file], t.cName)
		if !ok {
			return errors.New(tagOpusTablesTableMissing, "a table of libopus is missing", "file", t.file, "table", t.cName)
		}
		vals := values(body)
		if len(vals) == 0 {
			return errors.New(tagOpusTablesTableMissing, "a table of libopus has no numbers", "table", t.cName)
		}
		if t.goType == "cpx" {
			if len(vals)%2 != 0 {
				return errors.New(tagOpusTablesTableMissing, "a complex table has an odd number of values", "table", t.cName)
			}
			fmt.Fprintf(b, "// %s is %s of %s.\nvar %s = [%d]kissCpx{\n", t.goName, t.cName, t.file, t.goName, len(vals)/2)
			for i := 0; i < len(vals); i += 2 {
				fmt.Fprintf(b, "{%s, %s},\n", vals[i], vals[i+1])
			}
		} else {
			fmt.Fprintf(b, "// %s is %s of %s.\nvar %s = [%d]%s{\n", t.goName, t.cName, t.file, t.goName, len(vals), t.goType)
			for i, v := range vals {
				b.WriteString(v)
				b.WriteString(",")
				if i%12 == 11 {
					b.WriteString("\n")
				} else {
					b.WriteString(" ")
				}
			}
		}
		b.WriteString("}\n\n")
	}
	return nil
}

// generateSilk writes silk_tables_gen.go.
func generateSilk(files map[string]string) ([]byte, error) {
	var b bytes.Buffer
	b.WriteString("// Code generated by glutter-gen opustables; DO NOT EDIT.\n")
	b.WriteString("// The tables are copied from libopus 1.6.1 (BSD-3-Clause, third_party/opus/LICENSE); a table of several dimensions is flattened.\n\n")
	b.WriteString("package opus\n\n")
	if err := writeTables(&b, files, silkTables); err != nil {
		return nil, err
	}
	code, err := format.Source(b.Bytes())
	if err != nil {
		return nil, errors.NewErr(tagOpusTablesFormatFailed, err)
	}
	return code, nil
}

// The tags of the errors that this file makes (rm4n0s/errors, R5).
const (
	tagOpusTablesBadFlags     = "OpusTablesBadFlags"
	tagOpusTablesFormatFailed = "OpusTablesFormatFailed"
	tagOpusTablesReadFailed   = "OpusTablesReadFailed"
	tagOpusTablesTableMissing = "OpusTablesTableMissing"
	tagOpusTablesWriteFailed  = "OpusTablesWriteFailed"
)
