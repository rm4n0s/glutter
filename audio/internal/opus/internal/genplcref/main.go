// Command genplcref writes the reference of the packet loss concealment test of audio/internal/opus: the samples that libopus
// decodes from the first packets of a test vector of RFC 8251 when some of them are lost, as 16-bit little-endian PCM, and
// plc.json, which lists the cases. libopus is built from reference/opus (scripts/fetch-reference.sh) with the C compiler on the
// PATH (cc, or $CC) in a temporary directory, in floating point, as the port is; the program then runs it. Run it from
// audio/internal/opus (go generate does):
//
//	go run ./internal/genplcref -reference ../../../reference/opus -vectors ../../../reference/opus_testvectors/opus_newvectors -out testdata
//
// It fails with OpusGenCompilerMissing when there is no C compiler, OpusGenReferenceMissing without reference/opus or the test
// vectors, OpusGenBuildFailed when libopus or the harness do not build or run, and OpusGenWriteFailed when a file cannot be written.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/rm4n0s/errors"
)

// Case is an entry of plc.json.
type Case struct {
	// Name is the name of the file of samples without .s16.
	Name string
	// Vector is the number of the test vector, Channels the decoder's.
	Vector   string
	Channels int
	// Packets is how many packets of the vector are decoded; Lost the indexes of the ones that are dropped, each concealed for its
	// own duration.
	Packets int
	Lost    []int
}

// cases are the decodings of the reference: a single loss, two in a row and a burst, which reach the pitch-based concealment and
// the noise one, in mono and in stereo.
var cases = []Case{
	{Name: "plc-testvector01-mono", Vector: "01", Channels: 1, Packets: 30, Lost: []int{3, 10, 11, 17, 18, 19, 20, 21, 22, 23, 24}},
	{Name: "plc-testvector01-stereo", Vector: "01", Channels: 2, Packets: 12, Lost: []int{2, 5, 6, 7, 8, 9, 10}},
}

func main() {
	reference := flag.String("reference", "../../../reference/opus", "the libopus checkout")
	vectors := flag.String("vectors", "../../../reference/opus_testvectors/opus_newvectors", "the test vectors of RFC 8251")
	out := flag.String("out", "testdata", "where the files are written")
	flag.Parse()
	if err := run(context.Background(), *reference, *vectors, *out); err != nil {
		slog.Error("the reference of the concealment test was not made", "err", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, reference, vectors, out string) error {
	cc := os.Getenv("CC")
	if cc == "" {
		cc = "cc"
	}
	if _, err := exec.LookPath(cc); err != nil {
		return errors.NewErr(tagGenCompilerMissing, err).SetMetadata("compiler", cc)
	}
	if _, err := os.Stat(filepath.Join(reference, "celt", "celt_decoder.c")); err != nil {
		return errors.NewErr(tagGenReferenceMissing, err).SetMetadata("dir", reference)
	}
	if _, err := os.Stat(filepath.Join(vectors, "testvector01.bit")); err != nil {
		return errors.NewErr(tagGenReferenceMissing, err).SetMetadata("dir", vectors)
	}
	tmp, err := os.MkdirTemp("", "genplcref-")
	if err != nil {
		return errors.NewErr(tagGenWriteFailed, err).SetMetadata("file", "the temporary directory")
	}
	defer func() {
		if err := os.RemoveAll(tmp); err != nil {
			slog.Warn("the temporary directory was not removed", "dir", tmp, "err", err)
		}
	}()
	harness := filepath.Join(tmp, "harness.c")
	if err := os.WriteFile(harness, []byte(harnessSource), 0o644); err != nil {
		return errors.NewErr(tagGenWriteFailed, err).SetMetadata("file", harness)
	}
	args := []string{"-O2", "-DOPUS_BUILD", "-DVAR_ARRAYS", "-DHAVE_LRINTF", "-DHAVE_LRINT"}
	for _, inc := range []string{"include", "celt", "silk", "silk/float", "src"} {
		args = append(args, "-I"+filepath.Join(reference, inc))
	}
	var sources []string
	for _, pattern := range []string{"celt/*.c", "silk/*.c", "silk/float/*.c"} {
		files, err := filepath.Glob(filepath.Join(reference, pattern))
		if err != nil {
			return errors.NewErr(tagGenReferenceMissing, err).SetMetadata("dir", reference)
		}
		for _, f := range files {
			base := filepath.Base(f)
			if strings.HasSuffix(base, "_demo.c") || base == "mini_kfft.c" {
				continue
			}
			sources = append(sources, f)
		}
	}
	for _, f := range []string{"opus.c", "opus_decoder.c", "extensions.c"} {
		sources = append(sources, filepath.Join(reference, "src", f))
	}
	exe := filepath.Join(tmp, "harness")
	build := append(append(append([]string{}, args...), harness), sources...)
	build = append(build, "-lm", "-o", exe)
	if msg, err := exec.CommandContext(ctx, cc, build...).CombinedOutput(); err != nil {
		return errors.NewErr(tagGenBuildFailed, err).SetMetadata("step", "build", "output", lastLines(string(msg)))
	}
	if err := os.MkdirAll(out, 0o755); err != nil {
		return errors.NewErr(tagGenWriteFailed, err).SetMetadata("file", out)
	}
	for _, c := range cases {
		lost := make([]string, len(c.Lost))
		for i, l := range c.Lost {
			lost[i] = strconv.Itoa(l)
		}
		file := filepath.Join(out, c.Name+".s16")
		cmd := exec.CommandContext(ctx, exe, filepath.Join(vectors, "testvector"+c.Vector+".bit"), strconv.Itoa(c.Channels),
			strconv.Itoa(c.Packets), strings.Join(lost, ","), file)
		if msg, err := cmd.CombinedOutput(); err != nil {
			return errors.NewErr(tagGenBuildFailed, err).SetMetadata("step", "run", "case", c.Name, "output", string(msg))
		}
	}
	list, err := json.MarshalIndent(cases, "", "\t")
	if err != nil {
		return errors.NewErr(tagGenWriteFailed, err).SetMetadata("file", "plc.json")
	}
	if err := os.WriteFile(filepath.Join(out, "plc.json"), append(list, '\n'), 0o644); err != nil {
		return errors.NewErr(tagGenWriteFailed, err).SetMetadata("file", "plc.json")
	}
	return nil
}

// lastLines keeps the end of a compiler's output.
func lastLines(s string) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	return strings.Join(lines[max(0, len(lines)-20):], "\n")
}

// harnessSource decodes the first packets of a .bit file of opus_demo (for each packet its length and the encoder's final range
// as 32-bit big-endian numbers, then its bytes) with libopus, the lost ones concealed for their own duration, and writes the
// samples as 16-bit little-endian PCM, rounded as opus_decode rounds them (without its soft clipping).
const harnessSource = `#include <math.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include "opus.h"
static unsigned be32(const unsigned char *b){return (unsigned)b[0]<<24|(unsigned)b[1]<<16|(unsigned)b[2]<<8|b[3];}
int main(int argc,char **argv){
  if(argc!=6){fprintf(stderr,"usage: in.bit channels packets lost,lost,... out.s16\n");return 1;}
  FILE *in=fopen(argv[1],"rb"),*out=fopen(argv[5],"wb");
  if(!in||!out){fprintf(stderr,"cannot open the files\n");return 1;}
  int ch=atoi(argv[2]),packets=atoi(argv[3]),err,i;
  static char lost[100000];
  for(char *p=strtok(argv[4],",");p;p=strtok(NULL,","))lost[atoi(p)]=1;
  OpusDecoder *dec=opus_decoder_create(48000,ch,&err);
  if(err!=OPUS_OK){fprintf(stderr,"opus_decoder_create: %d\n",err);return 1;}
  static unsigned char data[1500];static float pcm[5760*2];unsigned char hdr[8];
  for(i=0;i<packets&&fread(hdr,1,8,in)==8;i++){
    unsigned n=be32(hdr);
    if(n>sizeof(data)||fread(data,1,n,in)!=n){fprintf(stderr,"packet %d is cut\n",i);return 1;}
    int ret=lost[i]?opus_decode_float(dec,NULL,0,pcm,opus_packet_get_nb_samples(data,n,48000),0)
                   :opus_decode_float(dec,data,n,pcm,5760,0);
    if(ret<0){fprintf(stderr,"packet %d: error %d\n",i,ret);return 1;}
    for(int k=0;k<ret*ch;k++){
      float x=pcm[k]*32768.f;
      if(x<-32768.f)x=-32768.f;
      if(x>32767.f)x=32767.f;
      short s=(short)lrintf(x);
      unsigned char b[2]={(unsigned char)(s&0xFF),(unsigned char)((s>>8)&0xFF)};
      fwrite(b,1,2,out);
    }
  }
  if(i!=packets){fprintf(stderr,"the vector has %d packets\n",i);return 1;}
  opus_decoder_destroy(dec);
  return fclose(out)!=0;
}
`

const (
	tagGenCompilerMissing  = "OpusGenCompilerMissing"
	tagGenReferenceMissing = "OpusGenReferenceMissing"
	tagGenBuildFailed      = "OpusGenBuildFailed"
	tagGenWriteFailed      = "OpusGenWriteFailed"
)
