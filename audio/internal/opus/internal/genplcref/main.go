// Command genplcref writes the reference of the packet loss concealment tests of audio/internal/opus: the samples that libopus
// decodes from packets of the test vectors of RFC 8251 when some of them are lost (each concealed, or recovered from the forward
// error correction of the packet after it), as 16-bit little-endian PCM, and plc.json, which lists the cases. The test vectors
// have no forward error correction, so it also encodes speech-like sounds made from numbers (public domain, CC0 1.0) with libopus's
// encoder, with SILK's in-band FEC on, into fec-speech-*.bit (opus_demo's format: for each packet its length and the encoder's
// final range as 32-bit big-endian numbers, then its bytes). libopus is built from reference/opus (scripts/fetch-reference.sh) with
// the C compiler on the PATH (cc, or $CC) in a temporary directory, in floating point, as the port is; the program then runs it. Run
// it from audio/internal/opus (go generate does):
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
	// Vector is the number of a test vector, or Stream the name of an encoded stream of testdata.
	Vector string `json:",omitempty"`
	Stream string `json:",omitempty"`
	// Channels are the decoder's.
	Channels int
	// First is the first packet decoded, by a new decoder, and Packets how many are; Lost are the indexes of the ones that are
	// dropped, each concealed for its own duration or, with FEC, recovered from the packet after it.
	First   int `json:",omitempty"`
	Packets int
	Lost    []int
	FEC     bool `json:",omitempty"`
}

// Stream is an encoded stream that the program writes.
type Stream struct {
	Name     string
	Channels int
	Seconds  int
}

// streams are the speech-like sounds encoded with in-band FEC.
var streams = []Stream{
	{Name: "fec-speech-mono.bit", Channels: 1, Seconds: 1},
	{Name: "fec-speech-stereo.bit", Channels: 2, Seconds: 1},
}

// cases are the decodings of the reference: single losses, losses in a row and bursts, which reach the concealment of CELT (by
// pitch and by noise), of SILK and of the hybrid mode, around the changes of mode, and the forward error correction.
var cases = []Case{
	{Name: "plc-testvector01-mono", Vector: "01", Channels: 1, Packets: 30, Lost: []int{3, 10, 11, 17, 18, 19, 20, 21, 22, 23, 24}},
	{Name: "plc-testvector01-stereo", Vector: "01", Channels: 2, Packets: 12, Lost: []int{2, 5, 6, 7, 8, 9, 10}},
	{Name: "plc-testvector02-mono", Vector: "02", Channels: 1, Packets: 20, Lost: []int{3, 8, 9, 13, 14, 15, 16}},
	{Name: "plc-testvector05-stereo", Vector: "05", Channels: 2, Packets: 30, Lost: []int{4, 9, 10, 18, 19, 20, 21}},
	{Name: "plc-testvector10-mono", Vector: "10", Channels: 1, First: 955, Packets: 40, Lost: []int{9, 10, 33, 36}},
	{Name: "plc-testvector12-stereo", Vector: "12", Channels: 2, First: 380, Packets: 16, Lost: []int{5, 7, 8}},
	{Name: "fec-speech-mono", Stream: "fec-speech-mono.bit", Channels: 1, Packets: 50, Lost: []int{5, 20, 21, 30, 31, 32, 40}, FEC: true},
	{Name: "fec-speech-stereo", Stream: "fec-speech-stereo.bit", Channels: 2, Packets: 50, Lost: []int{7, 25, 26, 44}, FEC: true},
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
	for _, f := range []string{"opus.c", "opus_decoder.c", "opus_encoder.c", "extensions.c", "analysis.c", "mlp.c", "mlp_data.c",
		"repacketizer.c"} {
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
	for _, st := range streams {
		file := filepath.Join(out, st.Name)
		cmd := exec.CommandContext(ctx, exe, "encode", file, strconv.Itoa(st.Channels), strconv.Itoa(st.Seconds))
		if msg, err := cmd.CombinedOutput(); err != nil {
			return errors.NewErr(tagGenBuildFailed, err).SetMetadata("step", "encode", "stream", st.Name, "output", string(msg))
		}
	}
	for _, c := range cases {
		lost := make([]string, len(c.Lost))
		for i, l := range c.Lost {
			lost[i] = strconv.Itoa(l)
		}
		in := filepath.Join(vectors, "testvector"+c.Vector+".bit")
		if c.Stream != "" {
			in = filepath.Join(out, c.Stream)
		}
		fec := "0"
		if c.FEC {
			fec = "1"
		}
		file := filepath.Join(out, c.Name+".s16")
		cmd := exec.CommandContext(ctx, exe, "decode", in, strconv.Itoa(c.Channels), strconv.Itoa(c.First), strconv.Itoa(c.Packets),
			strings.Join(lost, ","), fec, file)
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

// harnessSource is the C program that runs libopus. "decode in.bit channels first packets lost,lost,... fec out.s16" decodes
// packets of a .bit file, the lost ones concealed for their own duration (or, with fec 1, recovered from the next packet's FEC), and
// writes the samples as 16-bit little-endian PCM, rounded as opus_decode rounds them (without its soft clipping). "encode out.bit
// channels seconds" writes a speech-like sound encoded by SILK at 20 ms a packet with in-band FEC.
const harnessSource = `#include <math.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include "opus.h"
static unsigned be32(const unsigned char *b){return (unsigned)b[0]<<24|(unsigned)b[1]<<16|(unsigned)b[2]<<8|b[3];}
static void put32(unsigned char *b, unsigned v){b[0]=v>>24;b[1]=v>>16;b[2]=v>>8;b[3]=v;}
static unsigned char data[100000][1500];
static int lens[100000];
static int decode(int argc, char **argv){
  if(argc!=9){fprintf(stderr,"usage: decode in.bit channels first packets lost,... fec out.s16\n");return 1;}
  FILE *in=fopen(argv[2],"rb"),*out=fopen(argv[8],"wb");
  if(!in||!out){fprintf(stderr,"cannot open the files\n");return 1;}
  int ch=atoi(argv[3]),first=atoi(argv[4]),packets=atoi(argv[5]),fec=atoi(argv[7]),err,i,n=0;
  static char lost[100000];
  unsigned char hdr[8];
  for(char *p=strtok(argv[6],",");p;p=strtok(NULL,","))lost[atoi(p)]=1;
  while(n<100000&&fread(hdr,1,8,in)==8){
    lens[n]=be32(hdr);
    if(lens[n]>1500||fread(data[n],1,lens[n],in)!=(size_t)lens[n]){fprintf(stderr,"packet %d is cut\n",n);return 1;}
    n++;
  }
  if(first+packets>n){fprintf(stderr,"the stream has %d packets\n",n);return 1;}
  OpusDecoder *dec=opus_decoder_create(48000,ch,&err);
  if(err!=OPUS_OK){fprintf(stderr,"opus_decoder_create: %d\n",err);return 1;}
  static float pcm[5760*2];
  for(i=0;i<packets;i++){
    unsigned char *d=data[first+i];int len=lens[first+i],ret;
    if(lost[i]){
      int dur=opus_packet_get_nb_samples(d,len,48000);
      if(fec&&i+1<packets)ret=opus_decode_float(dec,data[first+i+1],lens[first+i+1],pcm,dur,1);
      else ret=opus_decode_float(dec,NULL,0,pcm,dur,0);
    }else ret=opus_decode_float(dec,d,len,pcm,5760,0);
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
  opus_decoder_destroy(dec);
  return fclose(out)!=0;
}
static int encode(int argc, char **argv){
  if(argc!=5){fprintf(stderr,"usage: encode out.bit channels seconds\n");return 1;}
  FILE *out=fopen(argv[2],"wb");
  if(!out){fprintf(stderr,"cannot open the file\n");return 1;}
  int ch=atoi(argv[3]),frames=atoi(argv[4])*50,err,f,i,c;
  OpusEncoder *enc=opus_encoder_create(48000,ch,OPUS_APPLICATION_VOIP,&err);
  if(err!=OPUS_OK){fprintf(stderr,"opus_encoder_create: %d\n",err);return 1;}
  opus_encoder_ctl(enc,OPUS_SET_BITRATE(ch*16000));
  opus_encoder_ctl(enc,OPUS_SET_BANDWIDTH(OPUS_BANDWIDTH_WIDEBAND));
  opus_encoder_ctl(enc,OPUS_SET_SIGNAL(OPUS_SIGNAL_VOICE));
  opus_encoder_ctl(enc,OPUS_SET_INBAND_FEC(1));
  opus_encoder_ctl(enc,OPUS_SET_PACKET_LOSS_PERC(25));
  opus_encoder_ctl(enc,OPUS_SET_COMPLEXITY(10));
  static float pcm[960*2];
  unsigned char pkt[1500],hdr[8];
  double phase=0;unsigned seed=1;
  for(f=0;f<frames;f++){
    for(i=0;i<960;i++){
      double t=(f*960+i)/48000.0;
      /* Syllables of 250 ms, voiced with a gliding pitch of 100 to 180 Hz and its harmonics, then a breath of noise. */
      double syl=fmod(t,0.25)/0.25,env=sin(M_PI*fmin(syl/0.7,1.0));
      double f0=140+40*sin(2*M_PI*0.7*t),v=0;
      phase+=2*M_PI*f0/48000.0;
      for(int h=1;h<=12;h++)v+=sin(h*phase)/h*(h==3||h==4?2.0:1.0);
      seed=seed*1664525u+1013904223u;
      double noise=((seed>>9)/8388608.0-1.0);
      double s=syl<0.7?0.12*env*v:0.03*noise;
      for(c=0;c<ch;c++)pcm[i*ch+c]=(float)(s*(c==0?1.0:0.8)+(c==1?0.01*noise:0));
    }
    int n=opus_encode_float(enc,pcm,960,pkt,sizeof(pkt));
    if(n<0){fprintf(stderr,"opus_encode_float: %d\n",n);return 1;}
    opus_uint32 rng;opus_encoder_ctl(enc,OPUS_GET_FINAL_RANGE(&rng));
    put32(hdr,n);put32(hdr+4,rng);
    fwrite(hdr,1,8,out);fwrite(pkt,1,n,out);
  }
  opus_encoder_destroy(enc);
  return fclose(out)!=0;
}
int main(int argc,char **argv){
  if(argc>1&&strcmp(argv[1],"decode")==0)return decode(argc,argv);
  if(argc>1&&strcmp(argv[1],"encode")==0)return encode(argc,argv);
  fprintf(stderr,"usage: decode ... | encode ...\n");
  return 1;
}
`

const (
	tagGenCompilerMissing  = "OpusGenCompilerMissing"
	tagGenReferenceMissing = "OpusGenReferenceMissing"
	tagGenBuildFailed      = "OpusGenBuildFailed"
	tagGenWriteFailed      = "OpusGenWriteFailed"
)
