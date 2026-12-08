// Command genassets writes the assets of examples/game3d: the character and the level as glTF binary files (.glb), the sound
// effects as WAV files and the music as an Ogg Vorbis file (music.ogg, which the game plays with Device.Play as it decodes it).
// Everything is made by this program, from numbers, so the files are public domain (CC0 1.0); the glTF and WAV files are the same
// bytes each time. The music is made as a WAV file and encoded by ffmpeg with libvorbis at quality 4:
//
//	ffmpeg -hide_banner -loglevel error -y -i music.wav -c:a libvorbis -q:a 4 -fflags +bitexact -map_metadata -1 music.ogg
//
// Run it from examples/game3d (go generate does): go run ./internal/genassets assets. It fails with GenAssetsFFmpegMissing when
// there is no ffmpeg on the PATH.
package main

import (
	"context"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/rm4n0s/errors"
)

func main() {
	dir := "assets"
	if len(os.Args) > 1 {
		dir = os.Args[1]
	}
	if err := run(context.Background(), dir); err != nil {
		slog.Error("the assets of examples/game3d were not made", "err", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, dir string) error {
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		return errors.NewErr(tagGenFFmpegMissing, err)
	}
	files := map[string][]byte{
		"character.glb": makeCharacter(),
		"level.glb":     makeLevel(),
		"coin.wav":      makeCoin(),
		"jump.wav":      makeJump(),
		"hit.wav":       makeHit(),
	}
	for name, data := range files {
		if err := os.WriteFile(filepath.Join(dir, name), data, 0o644); err != nil {
			return errors.NewErr(tagGenWriteFailed, err).SetMetadata("file", name)
		}
	}
	tmp, err := os.MkdirTemp("", "genassets-")
	if err != nil {
		return errors.NewErr(tagGenWriteFailed, err).SetMetadata("file", "the temporary directory")
	}
	defer func() { _ = os.RemoveAll(tmp) }()
	wav := filepath.Join(tmp, "music.wav")
	if err := os.WriteFile(wav, makeMusic(), 0o644); err != nil {
		return errors.NewErr(tagGenWriteFailed, err).SetMetadata("file", wav)
	}
	out := filepath.Join(dir, "music.ogg")
	args := []string{"-hide_banner", "-loglevel", "error", "-y", "-i", wav, "-c:a", "libvorbis", "-q:a", "4", "-fflags", "+bitexact", "-map_metadata", "-1", out}
	if msg, err := exec.CommandContext(ctx, ffmpeg, args...).CombinedOutput(); err != nil {
		return errors.NewErr(tagGenEncodeFailed, err).SetMetadata("file", out, "output", string(msg))
	}
	return nil
}

const (
	tagGenFFmpegMissing = "GenAssetsFFmpegMissing"
	tagGenEncodeFailed  = "GenAssetsEncodeFailed"
	tagGenWriteFailed   = "GenAssetsWriteFailed"
)
