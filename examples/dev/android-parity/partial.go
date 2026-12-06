//go:build android

package main

import (
	"bytes"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/glutter/internal/gpu"
	"github.com/rm4n0s/glutter/internal/gpu/gles"
	"github.com/rm4n0s/glutter/internal/gpu/gputest"
	"github.com/rm4n0s/glutter/internal/proof"
	"github.com/rm4n0s/glutter/material/fonts"
	"github.com/rm4n0s/glutter/ui"
)

// PartialEnv set to 1 makes the program draw the frames of gputest.PartialFrames through the window with the gles renderer, first
// with RendererOpts.Partial (only what changed, into the texture of the last frame) and then with a renderer that draws each frame
// whole, and write files/partial/gles/report.txt: a line "frames <n> partial <n>" and a line "differ <frame> <pixels>" for each frame
// whose pixels differ, then DONE (step 73.1).
const partialEnv = "GLUTTER_PARITY_PARTIAL"

// drawPartial is the run of partialEnv, on the window's surface.
func drawPartial(h gpu.SurfaceHandle) error {
	dir := filepath.Join(os.Getenv("HOME"), "partial", "gles")
	if err := os.RemoveAll(dir); err != nil {
		return errors.NewErr(tagParityWriteFailed, err).SetMetadata("dir", dir)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return errors.NewErr(tagParityWriteFailed, err).SetMetadata("dir", dir)
	}
	engine := proof.BundledTextEngine()
	text := func(s string, argb uint32) *ui.Paragraph {
		b := ui.NewParagraphBuilder(engine, ui.NewParagraphStyle(ui.ParagraphStyleOpts{}))
		b.PushStyle(ui.NewTextStyle(ui.TextStyleOpts{FontFamily: fonts.RobotoFamily, FontSize: ui.Ptr(13.0), Color: ui.Ptr(ui.NewColor(argb))}))
		b.AddText(s)
		p := b.Build()
		p.Layout(ui.NewParagraphConstraints(200))
		return p
	}
	scenes := gputest.PartialFrames(60, text)
	draw := func(opts gles.RendererOpts) ([][]byte, []int, error) {
		r := gles.NewRenderer(opts)
		defer func() { _ = r.Close() }()
		s, err := r.Attach(h)
		if err != nil {
			return nil, nil, err
		}
		defer s.Destroy()
		size := ui.Size{Width: gputest.PartialWidth, Height: gputest.PartialHeight}
		var frames [][]byte
		var drawn []int
		for _, scene := range scenes {
			img, err := r.RenderCapture(s, scene, size, 1)
			if err != nil {
				return nil, nil, err
			}
			frames = append(frames, img.Pix)
			drawn = append(drawn, r.LastFrame().DamagedPixels)
		}
		return frames, drawn, nil
	}
	parts, drawn, err := draw(gles.RendererOpts{Partial: true})
	if err != nil {
		return err
	}
	whole, _, err := draw(gles.RendererOpts{})
	if err != nil {
		return err
	}
	partial := 0
	for _, d := range drawn {
		if d < gputest.PartialWidth*gputest.PartialHeight/2 {
			partial++
		}
	}
	lines := []string{fmt.Sprintf("frames %d partial %d", len(scenes), partial)}
	for i := range parts {
		if !bytes.Equal(parts[i], whole[i]) {
			n := 0
			for j := 0; j+3 < len(parts[i]); j += 4 {
				if !bytes.Equal(parts[i][j:j+4], whole[i][j:j+4]) {
					n++
				}
			}
			lines = append(lines, fmt.Sprintf("differ %d %d", i, n))
		}
	}
	for _, line := range lines {
		slog.Info("android-parity: partial: " + line)
	}
	if err := os.WriteFile(filepath.Join(dir, "report.txt"), []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
		return errors.NewErr(tagParityWriteFailed, err).SetMetadata("dir", dir)
	}
	if err := os.WriteFile(filepath.Join(dir, "DONE"), []byte("partial\n"), 0o644); err != nil {
		return errors.NewErr(tagParityWriteFailed, err).SetMetadata("dir", dir)
	}
	return nil
}
