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
// whole, then those of gputest.ScrollFrames, a list that scrolls, by parts (the kept commands of the rows and the pixels of the last
// frame moved) and whole with every picture flattened (step 73.2), and write files/partial/gles/report.txt: a line
// "frames <n> partial <n>", a line "scroll <n> scrolled <n> moved <n>", and a line "differ <frame> <pixels>" or
// "scroll-differ <frame> <pixels>" for each frame whose pixels differ, then DONE (step 73.1).
const partialEnv = "GLUTTER_PARITY_PARTIAL"

// partialFrame is a frame drawn and read back, with what the renderer said of it.
type partialFrame struct {
	pix   []byte
	stats gles.FrameStats
}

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
	draw := func(scenes []*ui.Scene, opts gles.RendererOpts) ([]partialFrame, error) {
		r := gles.NewRenderer(opts)
		defer func() { _ = r.Close() }()
		s, err := r.Attach(h)
		if err != nil {
			return nil, err
		}
		defer s.Destroy()
		size := ui.Size{Width: gputest.PartialWidth, Height: gputest.PartialHeight}
		var frames []partialFrame
		for _, scene := range scenes {
			img, err := r.RenderCapture(s, scene, size, 1)
			if err != nil {
				return nil, err
			}
			frames = append(frames, partialFrame{pix: img.Pix, stats: r.LastFrame()})
		}
		return frames, nil
	}
	differ := func(prefix string, a, b []partialFrame) []string {
		var lines []string
		for i := range a {
			if !bytes.Equal(a[i].pix, b[i].pix) {
				n := 0
				for j := 0; j+3 < len(a[i].pix); j += 4 {
					if !bytes.Equal(a[i].pix[j:j+4], b[i].pix[j:j+4]) {
						n++
					}
				}
				lines = append(lines, fmt.Sprintf("%s %d %d", prefix, i, n))
			}
		}
		return lines
	}
	scenes := gputest.PartialFrames(60, text)
	parts, err := draw(scenes, gles.RendererOpts{Partial: true})
	if err != nil {
		return err
	}
	whole, err := draw(scenes, gles.RendererOpts{})
	if err != nil {
		return err
	}
	scrolls := append(gputest.ScrollFrames(30, text), gputest.ScrollFramesFilling(30, text)...)
	moving, err := draw(scrolls, gles.RendererOpts{Partial: true})
	if err != nil {
		return err
	}
	fresh, err := draw(scrolls, gles.RendererOpts{NoKeptCommands: true})
	if err != nil {
		return err
	}
	partial, scrolled, moved := 0, 0, 0
	for _, f := range parts {
		if f.stats.DamagedPixels < gputest.PartialWidth*gputest.PartialHeight/2 {
			partial++
		}
	}
	for _, f := range moving {
		if f.stats.Scrolled {
			scrolled++
		}
		moved += f.stats.PicturesMoved
	}
	lines := []string{fmt.Sprintf("frames %d partial %d", len(scenes), partial), fmt.Sprintf("scroll %d scrolled %d moved %d", len(scrolls), scrolled, moved)}
	lines = append(lines, differ("differ", parts, whole)...)
	lines = append(lines, differ("scroll-differ", moving, fresh)...)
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
