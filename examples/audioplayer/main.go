// Command audioplayer is an audio player that shows the sound as it plays (step 78.5): it plays MP3, Ogg Vorbis, Ogg Opus (from
// 1.26) and WAV files with Device.Play, and draws with Glutter's animation the wave of the whole track with a playhead that
// moves, the bars of the spectrum of what plays now, which rise at once and fall back like a level meter, with their peak marks,
// and, in its other view, the shape of the wave at the playhead, like an oscilloscope. A tap or a drag on the wave seeks; the
// loop button plays an Ogg file's LOOPSTART and LOOPLENGTH again and again (the whole track for a file without them); the next
// track starts when one ends. It carries three tracks made from numbers (internal/gentracks, go generate), and "Open…" plays a
// file that the desktop's file chooser gives (Linux, Windows and macOS; the web and Android have no file chooser, and the player
// says so). It uses only the public packages.
//
// Run it with: go run ./examples/audioplayer
//
// On Windows: go run ./cmd/glutter-windows run ./examples/audioplayer; on the web: go run ./cmd/glutter-web serve
// ./examples/audioplayer (a browser starts sound after a tap on the page); on Android: go run ./cmd/glutter-android run
// ./examples/audioplayer.
//
// Environment: GLUTTER_BACKEND=x11|wayland (Linux) or win32 (Windows), GLUTTER_SCREENSHOT=<file.png>,
// GLUTTER_SCREENSHOT_AFTER=<duration>. In debug builds, for the proof screenshots, GLUTTER_DEV_AUDIOPLAYER=<view>,<track>,<second>
// starts in a view ("spectrum" or "scope") with a track of the list (from 0) from a second of it, such as scope,1,6, and
// GLUTTER_DEV_AUDIOPLAYER_GAIN=<gain> sets the gain of the device (the Mac's proofs play at 1e-4, which nobody near its speakers
// hears; the player draws what the decoder gives, before the gain, and its volume slider is the stream's, so it looks the same).
package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/glutter/animation"
	"github.com/rm4n0s/glutter/audio"
	"github.com/rm4n0s/glutter/desktop"
	"github.com/rm4n0s/glutter/foundation"
	"github.com/rm4n0s/glutter/gestures"
	m "github.com/rm4n0s/glutter/material"
	"github.com/rm4n0s/glutter/rendering"
	"github.com/rm4n0s/glutter/scheduler"
	"github.com/rm4n0s/glutter/widgets"
)

func main() {
	err := m.RunApp(newApp(appOpts{autoPlay: true}), m.RunAppOpts{
		AppID:  "dev.glutter.audioplayer",
		Window: m.WindowConfig{Title: "Audio player", Size: m.Size{Width: 720, Height: 720}},
	})
	if err != nil {
		log.Fatal(err)
	}
}

// appOpts are the choices that the tests make differently.
type appOpts struct {
	// autoPlay starts the first track as soon as the device is open.
	autoPlay bool
}

func newApp(o appOpts) m.Widget {
	return m.NewMaterialApp(m.MaterialAppOpts{
		Title:                      "Audio player",
		DebugShowCheckedModeBanner: m.Some(false),
		Theme:                      m.NewThemeData(m.ThemeDataOpts{ColorSchemeSeed: m.Some(m.Colors.DeepPurple.Primary), Brightness: m.BrightnessDark}),
		Home:                       &playerPage{StatefulWidget: m.NewStatefulWidgetBase(), opts: o},
	})
}

// The two views of what plays now.
const (
	viewSpectrum = "spectrum"
	viewScope    = "scope"
)

type playerPage struct {
	m.StatefulWidget
	opts appOpts
}

func (p *playerPage) CreateState() m.State { return &playerState{} }

// playerState is the player: the device, the stream of the track that plays and its tap, and what the painters draw.
type playerState struct {
	m.StateOf[*playerPage]
	widgets.SingleTickerProvider
	ticker *scheduler.Ticker
	post   func(func())

	tracks  []track
	current int
	dev     *audio.Device
	stream  *audio.Stream
	tap     *tap
	rate    int
	frames  int64
	loopOn  bool
	volume  float64
	playing bool
	view    string
	// second is the second of the track that the time shows, so that a frame rebuilds only when it changes.
	second int64

	vis        *visuals
	wave       *wave
	waveCancel context.CancelFunc
	disposed   bool    // set by Dispose: a repaint that a goroutine posted is then dropped
	width      float64 // the width of the wave, from its layout
	dragX      float64 // where the last drag on the wave was
}

func (s *playerState) InitState() {
	s.vis = newVisuals()
	s.wave = newWave()
	s.volume = 0.8
	s.view = viewSpectrum
	s.post = m.WidgetsBindingOf(s.Context()).Post
	s.ticker = s.CreateTicker(s.tick)
	first, from := 0, int64(0)
	if foundation.DebugMode {
		first, from = s.devStart(os.Getenv("GLUTTER_DEV_AUDIOPLAYER"))
	}
	tracks, err := builtInTracks()
	if err != nil {
		log.Print("the tracks of the player: ", err)
	}
	s.tracks = tracks
	sys := audio.Of(s.Context())
	var dev *audio.Device
	s.GoErr(func(ctx context.Context) error {
		d, err := sys.OpenPlayback(ctx)
		dev = d
		return err
	}, func(err error) {
		if err != nil {
			s.showError("No sound: ", err)
			return
		}
		s.dev = dev
		if foundation.DebugMode {
			if g, err := strconv.ParseFloat(os.Getenv("GLUTTER_DEV_AUDIOPLAYER_GAIN"), 64); err == nil && g > 0 {
				dev.SetGain(g)
			}
		}
		if first < len(s.tracks) {
			s.start(first, from*int64(s.tracksRate(first)), s.Widget().opts.autoPlay)
		}
	})
}

func (s *playerState) Dispose() {
	s.disposed = true
	s.ticker.Dispose()
	if s.waveCancel != nil {
		s.waveCancel()
	}
	if s.stream != nil {
		s.stream.Close()
	}
	if s.dev != nil {
		if err := s.dev.Close(); err != nil {
			log.Print("the audio device did not close: ", err)
		}
	}
	s.vis.Dispose()
}

// devStart reads GLUTTER_DEV_AUDIOPLAYER (view,track,second) and sets the view; it returns the track and the second.
func (s *playerState) devStart(v string) (int, int64) {
	parts := strings.Split(v, ",")
	if len(parts) != 3 {
		return 0, 0
	}
	if parts[0] == viewScope {
		s.view = viewScope
	}
	i, _ := strconv.Atoi(parts[1])
	sec, _ := strconv.ParseInt(parts[2], 10, 64)
	return max(i, 0), max(sec, 0)
}

// tracksRate is the rate of track i, 44,100 when it cannot be read.
func (s *playerState) tracksRate(i int) int {
	dec, _, err := openTrack(context.Background(), s.tracks[i])
	if err != nil {
		return 44100
	}
	defer func() { _ = dec.Close() }()
	return dec.Format().Rate
}

// start plays track i from a frame, or makes it ready at that frame when play is false.
func (s *playerState) start(i int, frame int64, play bool) {
	if s.dev == nil || i < 0 || i >= len(s.tracks) {
		return
	}
	if s.stream != nil {
		s.stream.Close()
		s.stream = nil
	}
	changed := i != s.current || s.tap == nil
	t := s.tracks[i]
	dec, l, err := openTrack(context.Background(), t)
	if err != nil {
		s.showError(t.name+": ", err)
		return
	}
	tp := newTap(dec)
	opts := audio.PlayOpts{OnError: func(err error) { s.showError(t.name+": ", err) }}
	if s.loopOn {
		opts.Loop, opts.LoopStart = true, l.start
		if l.length > 0 {
			tp.limit = l.start + l.length
		}
		if tp.limit > 0 && frame >= tp.limit {
			frame = l.start
		}
	}
	opts.StartFrame = frame
	format := dec.Format()
	s.current, s.tap, s.rate, s.frames = i, tp, format.Rate, dec.Frames()
	s.stream = s.dev.Play(tp, opts)
	s.stream.SetGain(s.volume)
	s.vis.setRate(format.Rate)
	s.vis.clear()
	s.vis.frames, s.vis.position = s.frames, frame
	if changed {
		s.makeWave(t)
	}
	s.setPlaying(play)
	s.SetState(func() { s.second = frame / int64(max(s.rate, 1)) })
	s.vis.NotifyListeners()
}

// setPlaying pauses or resumes the device and the ticker.
func (s *playerState) setPlaying(play bool) {
	s.playing = play
	var err error
	if play {
		err = s.dev.Resume()
		if !s.ticker.IsActive() {
			s.ticker.Start()
		}
	} else {
		err = s.dev.Pause()
		s.ticker.Stop()
	}
	if err != nil {
		s.showError("The audio device: ", err)
	}
}

// tick is a frame while the sound plays: the visuals follow the playhead, the time is rebuilt when its second changes, and the next
// track starts when the track has played to its end. It does not allocate (but in the frame whose second changes).
func (s *playerState) tick(elapsed time.Duration) {
	if s.stream == nil {
		return
	}
	pos := s.stream.Position()
	s.vis.update(pos, elapsed, s.tap.window)
	if sec := pos / int64(max(s.rate, 1)); sec != s.second {
		s.SetState(func() { s.second = sec })
	}
	if !s.loopOn && s.tap.ended() && s.stream.Queued() == 0 {
		s.next()
	}
}

func (s *playerState) togglePlay() {
	if s.dev == nil {
		return
	}
	if s.stream == nil {
		s.start(s.current, 0, true)
		return
	}
	s.SetState(func() { s.setPlaying(!s.playing) })
}

func (s *playerState) next() { s.start((s.current+1)%len(s.tracks), 0, s.playing) }

// previous goes back to the start of the track, or to the track before when the track has just started.
func (s *playerState) previous() {
	if s.stream != nil && s.stream.Position() > 3*int64(s.rate) {
		s.start(s.current, 0, s.playing)
		return
	}
	s.start((s.current+len(s.tracks)-1)%len(s.tracks), 0, s.playing)
}

func (s *playerState) toggleLoop() {
	s.loopOn = !s.loopOn
	at := int64(0)
	if s.stream != nil {
		at = s.stream.Position()
	}
	s.start(s.current, at, s.playing)
}

func (s *playerState) setVolume(v float64) {
	s.SetState(func() { s.volume = v })
	if s.stream != nil {
		s.stream.SetGain(v)
	}
}

// frameAt is the frame under a point of the wave.
func (s *playerState) frameAt(x float64) int64 {
	if s.width <= 0 || s.frames <= 0 {
		return 0
	}
	f := int64(x / s.width * float64(s.frames))
	return min(max(f, 0), s.frames-1)
}

func (s *playerState) seek(x float64) { s.start(s.current, s.frameAt(x), s.playing) }

func (s *playerState) drag(x float64, done bool) {
	s.dragX = x
	s.vis.dragging, s.vis.dragAt = !done, s.frameAt(x)
	if done {
		s.seek(x)
		return
	}
	s.vis.NotifyListeners()
}

// makeWave makes the wave of a track on a goroutine, from a decoder of its own, and shows the columns as they come.
func (s *playerState) makeWave(t track) {
	if s.waveCancel != nil {
		s.waveCancel()
	}
	w := newWave()
	s.wave = w
	ctx, cancel := context.WithCancel(context.Background())
	s.waveCancel = cancel
	repaint := func() {
		if !s.disposed {
			s.vis.NotifyListeners()
		}
	}
	notify := func() { s.post(repaint) }
	s.GoErr(func(context.Context) error { return fillWave(ctx, t, w, notify) }, func(err error) {
		if err != nil && !errors.Is(err, context.Canceled) {
			s.showError(t.name+": ", err)
		}
	})
}

// fillWave decodes a track and makes its columns, in batches that it shows with notify.
func fillWave(ctx context.Context, t track, w *wave, notify func()) error {
	dec, _, err := openTrack(ctx, t)
	if err != nil {
		return err
	}
	defer func() { _ = dec.Close() }()
	ch := dec.Format().Channels
	frames := dec.Frames()
	buf := make([]float32, 4096*ch)
	if frames < 0 {
		// No header gives the length: count the frames first.
		frames = 0
		for {
			n, err := dec.Read(buf)
			frames += int64(n)
			if err != nil {
				break
			}
		}
		if err := dec.SeekFrame(0); err != nil {
			return err
		}
	}
	per := max(frames/waveColumns, 1)
	low, top := make([]float32, 0, 30), make([]float32, 0, 30)
	col, inCol := 0, int64(0)
	lo, hi := float32(0), float32(0)
	flush := func() {
		w.set(col-len(low), low, top)
		low, top = low[:0], top[:0]
		notify()
	}
	for col < waveColumns {
		if err := ctx.Err(); err != nil {
			return errors.NewErr(tagWaveCanceled, err)
		}
		n, rerr := dec.Read(buf)
		for i := 0; i < n && col < waveColumns; i++ {
			var v float32
			for c := 0; c < ch; c++ {
				v += buf[i*ch+c]
			}
			v /= float32(ch)
			if inCol == 0 {
				lo, hi = v, v
			}
			lo, hi = min(lo, v), max(hi, v)
			if inCol++; inCol == per {
				low, top = append(low, lo), append(top, hi)
				col++
				inCol = 0
				if len(low) == cap(low) {
					flush()
				}
			}
		}
		if rerr != nil {
			break
		}
	}
	if len(low) > 0 {
		flush()
	}
	return nil
}

// open plays a file that the desktop's file chooser gives.
func (s *playerState) open() {
	bc := s.Context()
	var picked track
	s.GoErr(func(ctx context.Context) error {
		res, err := desktop.OpenFiles(ctx, bc, desktop.OpenFilesOpts{Title: "Open a sound file", Filters: []desktop.FileFilter{
			{Name: "Sound files", Patterns: []string{"*.mp3", "*.MP3", "*.ogg", "*.OGG", "*.oga", "*.opus", "*.OPUS", "*.wav", "*.WAV"}},
		}})
		if err != nil || res.Cancelled || len(res.Paths) == 0 {
			return err
		}
		picked, err = readTrackFile(res.Paths[0])
		return err
	}, func(err error) {
		if err != nil {
			s.showError("Open: ", err)
			return
		}
		if picked.data == nil {
			return
		}
		s.SetState(func() { s.tracks = append(s.tracks, picked) })
		s.start(len(s.tracks)-1, 0, true)
	})
}

// showError shows an error in a snack bar, with its tag.
func (s *playerState) showError(what string, err error) {
	text := err.Error()
	if appErr, ok := errors.FromError(err); ok {
		text = appErr.Tag + ": " + appErr.Message
	}
	log.Print(what, err)
	if messenger := m.ScaffoldMessengerOf(s.Context()); messenger != nil {
		messenger.ShowSnackBar(m.NewSnackBar(m.NewText(what + text)))
	}
}

// clock is a time of a track as minutes and seconds.
func clock(seconds int64) string { return fmt.Sprintf("%d:%02d", seconds/60, seconds%60) }

func (s *playerState) Build(bc m.BuildContext) m.Widget {
	theme := m.ThemeOf(bc)
	scheme := theme.ColorScheme
	c := colors{
		played: scheme.Primary(), rest: scheme.OnSurfaceVariant().WithOpacity(0.35), head: scheme.Tertiary(),
		bar: scheme.Primary(), barTop: scheme.Tertiary(), peak: scheme.OnSurfaceVariant(), line: scheme.Tertiary(),
		grid: scheme.OutlineVariant().WithOpacity(0.5),
	}
	title, about := "No track", ""
	if s.current < len(s.tracks) {
		t := s.tracks[s.current]
		title = t.name
		about = t.kind
		if s.rate > 0 {
			about += fmt.Sprintf(" · %.1f kHz", float64(s.rate)/1000)
		}
	}
	length := "–:––"
	if s.frames > 0 && s.rate > 0 {
		length = clock(s.frames / int64(s.rate))
	}

	waveBox := m.NewLayoutBuilder(func(bc m.BuildContext, constraints rendering.BoxConstraints) m.Widget {
		s.width = constraints.MaxWidth
		return m.NewGestureDetector(m.NewCustomPaint(nil, m.CustomPaintOpts{Painter: newWavePainter(s.vis, s.wave, c), Size: m.Size{Width: constraints.MaxWidth, Height: 88}}),
			m.GestureDetectorOpts{
				Key:                    waveKey,
				OnTapUp:                func(d gestures.TapUpDetails) { s.seek(d.LocalPosition.Dx) },
				OnHorizontalDragStart:  func(d gestures.DragStartDetails) { s.drag(d.LocalPosition.Dx, false) },
				OnHorizontalDragUpdate: func(d gestures.DragUpdateDetails) { s.drag(d.LocalPosition.Dx, false) },
				OnHorizontalDragEnd:    func(gestures.DragEndDetails) { s.drag(s.dragX, true) },
			})
	})

	var painter rendering.CustomPainter = newSpectrumPainter(s.vis, c)
	if s.view == viewScope {
		painter = newScopePainter(s.vis, c)
	}
	visual := m.NewContainer(m.NewCustomPaint(nil, m.CustomPaintOpts{Painter: painter, Size: m.Size{Width: 1e9, Height: 1e9}}),
		m.ContainerOpts{
			Padding: m.NewEdgeInsetsAll(12),
			Decoration: m.NewBoxDecoration(m.BoxDecorationOpts{
				Color: m.Some(scheme.SurfaceContainerHighest()), BorderRadius: m.NewBorderRadiusCircular(16),
			}),
		})

	playIcon := m.Icons.PlayArrow()
	if s.playing {
		playIcon = m.Icons.Pause()
	}
	playButton := m.NewIconButtonFilled(s.togglePlay, m.NewAnimatedSwitcher(200*time.Millisecond,
		m.NewIcon(playIcon, m.IconOpts{Key: m.NewValueKey(s.playing), Size: m.Some(36.0)}),
		m.AnimatedSwitcherOpts{TransitionBuilder: func(child m.Widget, a animation.Animation[float64]) m.Widget {
			return m.NewRotationTransition(animation.NewTween(-0.25, 0.0).Animate(a), m.NewScaleTransition(a, child))
		}}), m.IconButtonOpts{Tooltip: map[bool]string{true: "Pause", false: "Play"}[s.playing]})

	controls := m.NewRow([]m.Widget{
		m.NewIconButton(s.previous, m.NewIcon(m.Icons.SkipPrevious()), m.IconButtonOpts{Tooltip: "Previous"}),
		playButton,
		m.NewIconButton(s.next, m.NewIcon(m.Icons.SkipNext()), m.IconButtonOpts{Tooltip: "Next"}),
		m.NewIconButton(s.toggleLoop, m.NewIcon(m.Icons.Repeat()), m.IconButtonOpts{Tooltip: "Loop", IsSelected: m.Some(s.loopOn),
			SelectedIcon: m.NewIcon(m.Icons.RepeatOn())}),
		m.NewSizedBox(nil, m.SizedBoxOpts{Width: m.Some(16.0)}),
		m.NewIcon(m.Icons.VolumeUp()),
		m.NewExpanded(m.NewSlider(s.volume, s.setVolume)),
	})

	views := m.NewSegmentedButton([]m.ButtonSegment[string]{
		{Value: viewSpectrum, Icon: m.NewIcon(m.Icons.GraphicEq()), Label: m.NewText("Spectrum")},
		{Value: viewScope, Icon: m.NewIcon(m.Icons.ShowChart()), Label: m.NewText("Wave")},
	}, []string{s.view}, func(sel []string) {
		if len(sel) == 1 {
			s.SetState(func() { s.view = sel[0] })
		}
	})

	list := m.NewListViewBuilder(func(bc m.BuildContext, i int) m.Widget {
		if i >= len(s.tracks) {
			return nil
		}
		t := s.tracks[i]
		icon := m.Icons.MusicNote()
		if i == s.current && s.playing {
			icon = m.Icons.GraphicEq()
		}
		return m.NewListTile(m.ListTileOpts{
			Leading:  m.NewIcon(icon),
			Title:    m.NewText(t.name),
			Subtitle: m.NewText(t.kind),
			Selected: i == s.current,
			OnTap:    func() { s.start(i, 0, true) },
		})
	}, m.ListViewOpts{ItemCount: m.Some(len(s.tracks))})

	return m.NewScaffold(m.ScaffoldOpts{
		AppBar: m.NewAppBar(m.AppBarOpts{Title: m.NewText("Audio player"), Actions: []m.Widget{
			m.NewIconButton(s.open, m.NewIcon(m.Icons.FolderOpen()), m.IconButtonOpts{Tooltip: "Open…"}),
		}}),
		Body: m.NewPadding(m.NewEdgeInsetsSymmetric(8, 16), m.NewColumn([]m.Widget{
			m.NewText(title, m.TextOpts{Style: theme.TextTheme.TitleLarge}),
			m.NewText(about, m.TextOpts{Style: theme.TextTheme.BodyMedium}),
			m.NewSizedBox(nil, m.SizedBoxOpts{Height: m.Some(12.0)}),
			m.NewSizedBox(waveBox, m.SizedBoxOpts{Height: m.Some(88.0)}),
			m.NewRow([]m.Widget{m.NewText(clock(s.second)), m.NewText(length)}, m.RowOpts{MainAxisAlignment: m.MainAxisAlignmentSpaceBetween}),
			m.NewSizedBox(nil, m.SizedBoxOpts{Height: m.Some(12.0)}),
			m.NewExpanded(visual),
			m.NewSizedBox(nil, m.SizedBoxOpts{Height: m.Some(8.0)}),
			m.NewCenter(views),
			controls,
			m.NewSizedBox(list, m.SizedBoxOpts{Height: m.Some(176.0)}),
		}, m.ColumnOpts{CrossAxisAlignment: m.CrossAxisAlignmentStretch})),
	})
}

// waveKey is the key of the wave's gesture detector, which the tests tap.
var waveKey = m.NewValueKey("wave")

const (
	tagReadFailed   = "AudioPlayerReadFailed"
	tagWaveCanceled = "AudioPlayerWaveCanceled"
)
