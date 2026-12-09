// Command codecplay is a development example (step 78.4): a Material page that plays the MP3 and the Ogg file of
// internal/codecplay (a sine of 440 Hz) through the public audio package, one after the other with Device.Play, and shows and logs
// the report of each. GLUTTER_CODECPLAY_FILES names other files of it, separated by commas: "opus" plays its Ogg Opus file alone
// (step 82.4). The playback tests of the platforms start it: on Linux and under Wine the test records the monitor of the
// audio server's sink while it plays, on the emulator the test reads its log. It may use internal packages.
//
// The lines it logs are those of internal/codecplay ("codecplay start name=<name>", "codecplay result ...", "codecplay done"). With
// GLUTTER_CODECPLAY_SYNC=<dir> it also makes the file <dir>/<name> when a file starts to play and <dir>/done (holding the report)
// at the end, and the app ends then. GLUTTER_CODECPLAY_GAIN=<gain> sets the gain of the device (the Mac's tests play at 1e-4,
// which nobody hears; the report is made before the gain)). Run it with:
//
//	go run ./examples/dev/codecplay
package main

import (
	"context"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/glutter/audio"
	"github.com/rm4n0s/glutter/internal/codecplay"
	m "github.com/rm4n0s/glutter/material"
)

func main() {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	sync := os.Getenv("GLUTTER_CODECPLAY_SYNC")
	err := m.RunAppContext(ctx, newApp(sync, cancel), m.RunAppOpts{
		AppID:  "dev.glutter.codecplay",
		Window: m.WindowConfig{Title: "Codec play", Size: m.Size{Width: 480, Height: 360}},
	})
	if err != nil {
		log.Fatal(err)
	}
}

func newApp(syncDir string, end func()) m.Widget {
	return m.NewMaterialApp(m.MaterialAppOpts{
		Title:                      "Codec play",
		DebugShowCheckedModeBanner: m.Some(false),
		Home:                       &page{StatefulWidget: m.NewStatefulWidgetBase(), syncDir: syncDir, end: end},
	})
}

type page struct {
	m.StatefulWidget
	syncDir string
	end     func()
}

func (p *page) CreateState() m.State { return &pageState{} }

type pageState struct {
	m.StateOf[*page]
	post    func(func())
	syncDir string
	mu      sync.Mutex
	lines   []string
	shown   []string
}

func (s *pageState) InitState() {
	sys := audio.Of(s.Context())
	s.post = m.WidgetsBindingOf(s.Context()).Post
	s.syncDir = s.Widget().syncDir
	var opts codecplay.RunOpts
	if g := os.Getenv("GLUTTER_CODECPLAY_GAIN"); g != "" {
		v, err := strconv.ParseFloat(g, 64)
		if err != nil {
			log.Print("codecplay: GLUTTER_CODECPLAY_GAIN is not a number: ", g)
		} else {
			opts.Gain = v
		}
	}
	opts.Files = codecplay.NamesFromEnv(os.Getenv(codecplay.FilesEnv))
	s.GoErr(func(ctx context.Context) error {
		_, err := codecplay.Run(ctx, sys, s.print, opts)
		return err
	}, s.finish)
}

// print logs a line of the report, keeps it, makes the file of a start line, and shows it.
func (s *pageState) print(line string) {
	log.Print(line)
	s.mu.Lock()
	s.lines = append(s.lines, line)
	s.mu.Unlock()
	if dir := s.syncDir; dir != "" {
		if name, ok := strings.CutPrefix(line, codecplay.StartLine+" name="); ok {
			if err := os.WriteFile(filepath.Join(dir, name), nil, 0o600); err != nil {
				log.Print("codecplay sync failed: ", err)
			}
		}
	}
	s.post(func() { s.SetState(func() { s.shown = append(s.shown, line) }) })
}

// finish logs the end of the run, with the tag of its error, and ends the app when a test started it.
func (s *pageState) finish(err error) {
	done := codecplay.DoneLine
	if err != nil {
		tag := "unknown"
		if appErr, ok := errors.FromError(err); ok {
			tag = appErr.Tag
		}
		done += " err=" + tag
		log.Print("codecplay failed: ", err)
	}
	log.Print(done)
	s.SetState(func() { s.shown = append(s.shown, done) })
	if dir := s.Widget().syncDir; dir != "" {
		s.mu.Lock()
		report := strings.Join(append(s.lines, done), "\n") + "\n"
		s.mu.Unlock()
		if err := os.WriteFile(filepath.Join(dir, "done"), []byte(report), 0o600); err != nil {
			log.Print("codecplay sync failed: ", err)
		}
		s.Widget().end()
	}
}

func (s *pageState) Build(bc m.BuildContext) m.Widget {
	items := []m.Widget{m.NewText("The files of internal/codecplay through Device.Play", m.TextOpts{Style: m.ThemeOf(bc).TextTheme.TitleMedium})}
	for _, line := range s.shown {
		items = append(items, m.NewText(line))
	}
	return m.NewScaffold(m.ScaffoldOpts{Body: m.NewPadding(m.NewEdgeInsetsAll(16), m.NewColumn(items, m.ColumnOpts{
		CrossAxisAlignment: m.CrossAxisAlignmentStart,
	}))})
}
