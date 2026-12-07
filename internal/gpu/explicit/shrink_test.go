package explicit_test

import (
	"reflect"
	"testing"
	"time"

	"github.com/rm4n0s/glutter/internal/gpu"
	"github.com/rm4n0s/glutter/internal/gpu/explicit"
	"github.com/rm4n0s/glutter/internal/gpu/explicit/fakedevice"
	"github.com/rm4n0s/glutter/internal/gpu/gputest"
	"github.com/rm4n0s/glutter/internal/proof"
	"github.com/rm4n0s/glutter/material/fonts"
	"github.com/rm4n0s/glutter/ui"
)

// rects is a scene of n small rectangles of colors of their own.
func rects(n int) *ui.Scene {
	rec := ui.NewPictureRecorder()
	c := ui.NewCanvas(rec)
	for i := range n {
		x, y := float64(i%100)*4, float64(i/100%75)*4
		p := ui.NewPaint()
		p.SetColor(ui.NewColor(0xFF000000 | uint32(i*2654435761)>>8))
		c.DrawRect(ui.Rect{Left: x, Top: y, Right: x + 3, Bottom: y + 3}, p)
	}
	sb := ui.NewSceneBuilder()
	sb.AddPicture(ui.Offset{}, rec.EndRecording())
	return sb.Build()
}

// TestAQuietRendererGivesBackWhatItsLargestFrameNeeded: the buffers of the frames in flight grow
// for a frame with many shapes, and are given back when the frames after it need much less; the
// texture through which a scroll moves pixels is given back when nothing scrolls (step 72.6).
func TestAQuietRendererGivesBackWhatItsLargestFrameNeeded(t *testing.T) {
	engine := proof.BundledTextEngine()
	text := func(s string, argb uint32) *ui.Paragraph {
		b := ui.NewParagraphBuilder(engine, ui.NewParagraphStyle(ui.ParagraphStyleOpts{}))
		b.PushStyle(ui.NewTextStyle(ui.TextStyleOpts{FontFamily: fonts.RobotoFamily, FontSize: ui.Ptr(13.0), Color: ui.Ptr(ui.NewColor(argb))}))
		b.AddText(s)
		p := b.Build()
		p.Layout(ui.NewParagraphConstraints(300))
		return p
	}
	// The quiet frames change a little, so that each is drawn: a frame that changes nothing draws
	// nothing.
	big, small := rects(20000), [2]*ui.Scene{rects(10), rects(11)}
	n := 0
	quiet := func() *ui.Scene { n++; return small[n%2] }
	scroller := gputest.NewScroller(text)
	tests := []struct {
		name string
		// busy is the scene of the frames that make the renderer hold more, quiet that of those after.
		busy, quiet func() *ui.Scene
		w, h        int
		check       func(t *testing.T, busy, quiet fakedevice.Live, busyBytes, quietBytes int)
	}{
		{"buffers", func() *ui.Scene { return big }, quiet, 400, 300,
			func(t *testing.T, _, _ fakedevice.Live, busyBytes, quietBytes int) {
				if quietBytes*4 > busyBytes {
					t.Errorf("the buffers hold %d bytes after the quiet frames and %d after the busy ones: they were not given back", quietBytes, busyBytes)
				}
			}},
		{"scroll texture", scroller, quiet, gputest.PartialWidth, gputest.PartialHeight,
			func(t *testing.T, busy, quiet fakedevice.Live, _, _ int) {
				if quiet.Textures >= busy.Textures {
					t.Errorf("%d textures after the quiet frames and %d after the scrolling ones: the scroll texture was not given back", quiet.Textures, busy.Textures)
				}
			}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dev := fakedevice.New()
			dev.CompleteReadsOnSubmit, dev.Quiet = true, true
			r := explicit.NewRenderer(func(gpu.SurfaceHandle) (explicit.Device, error) { return dev, nil },
				explicit.RendererOpts{Background: ui.NewColor(0xFFFFFFFF), HasBackground: true, Damage: true})
			defer r.Close()
			draw := func(s *ui.Scene) {
				if _, err := r.Draw(window, tt.w, tt.h, s, false); err != nil {
					t.Fatal(err)
				}
			}
			scrolled := false
			for range 20 {
				draw(tt.busy())
				scrolled = scrolled || r.LastFrame().Scrolled
			}
			if tt.name == "scroll texture" && !scrolled {
				t.Fatal("no frame scrolled")
			}
			busy, busyBytes := dev.Live(), dev.BufferBytes()
			// Each slot of the frames in flight watches a window of its own frames, and the window
			// that the busy frames ended in still counts them: two windows of quiet frames.
			for range 2 * explicit.ShrinkWindowForTest * explicit.FramesInFlight {
				draw(tt.quiet())
			}
			quiet, quietBytes := dev.Live(), dev.BufferBytes()
			t.Logf("busy %+v %d bytes, quiet %+v %d bytes", busy, busyBytes, quiet, quietBytes)
			tt.check(t, busy, quiet, busyBytes, quietBytes)
		})
	}
}

// TestAnIdleRendererGivesBackWhatItsFramesNeeded: a renderer that drew a large frame and then nothing gives back its
// buffers and its scroll texture IdleGiveBack after its last frame, and nothing before (step 73.6); the next frame
// writes and draws what the same frame of a renderer that gave back nothing does.
func TestAnIdleRendererGivesBackWhatItsFramesNeeded(t *testing.T) {
	engine := proof.BundledTextEngine()
	text := func(s string, argb uint32) *ui.Paragraph {
		b := ui.NewParagraphBuilder(engine, ui.NewParagraphStyle(ui.ParagraphStyleOpts{}))
		b.PushStyle(ui.NewTextStyle(ui.TextStyleOpts{FontFamily: fonts.RobotoFamily, FontSize: ui.Ptr(13.0), Color: ui.Ptr(ui.NewColor(argb))}))
		b.AddText(s)
		p := b.Build()
		p.Layout(ui.NewParagraphConstraints(300))
		return p
	}
	big := rects(20000)
	tests := []struct {
		name string
		// busy makes the scenes of the frames before the renderer stops, next the scene of the frame after.
		busy  func() func() *ui.Scene
		next  *ui.Scene
		w, h  int
		check func(t *testing.T, busy, idle fakedevice.Live, busyBytes, idleBytes int)
	}{
		{"buffers", func() func() *ui.Scene { return func() *ui.Scene { return big } }, rects(11), 400, 300,
			func(t *testing.T, _, _ fakedevice.Live, busyBytes, idleBytes int) {
				if idleBytes*4 > busyBytes {
					t.Errorf("the buffers hold %d bytes after the wait and %d before: they were not given back", idleBytes, busyBytes)
				}
			}},
		{"scroll texture", func() func() *ui.Scene { return gputest.NewScroller(text) }, rects(11), gputest.PartialWidth, gputest.PartialHeight,
			func(t *testing.T, busy, idle fakedevice.Live, _, _ int) {
				if idle.Textures >= busy.Textures {
					t.Errorf("%d textures after the wait and %d before: the scroll texture was not given back", idle.Textures, busy.Textures)
				}
			}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			type rig struct {
				dev   *fakedevice.Device
				r     *explicit.Renderer
				clock time.Time
			}
			newRig := func() *rig {
				g := &rig{dev: fakedevice.New(), clock: time.Unix(1000, 0)}
				g.dev.CompleteReadsOnSubmit = true
				g.r = explicit.NewRenderer(func(gpu.SurfaceHandle) (explicit.Device, error) { return g.dev, nil },
					explicit.RendererOpts{Background: ui.NewColor(0xFFFFFFFF), HasBackground: true, Damage: true,
						Now: func() time.Time { return g.clock }})
				return g
			}
			idle, control := newRig(), newRig()
			defer idle.r.Close()
			defer control.r.Close()
			for _, g := range []*rig{idle, control} {
				busy := tt.busy()
				for range 20 {
					if _, err := g.r.Draw(window, tt.w, tt.h, busy(), false); err != nil {
						t.Fatal(err)
					}
					g.clock = g.clock.Add(16 * time.Millisecond)
				}
			}
			if got := idle.r.GiveBackIfIdle(); got != explicit.IdleGiveBack-16*time.Millisecond {
				t.Errorf("right after the last frame GiveBackIfIdle says %v is left, want %v", got, explicit.IdleGiveBack-16*time.Millisecond)
			}
			busy, busyBytes := idle.dev.Live(), idle.dev.BufferBytes()
			idle.clock = idle.clock.Add(time.Second)
			if got := idle.r.GiveBackIfIdle(); got <= 0 || idle.dev.BufferBytes() != busyBytes || idle.dev.Live() != busy {
				t.Errorf("a second after the last frame GiveBackIfIdle says %v is left and the buffers hold %d bytes (%d before): it gave back too soon",
					got, idle.dev.BufferBytes(), busyBytes)
			}
			idle.clock = idle.clock.Add(explicit.IdleGiveBack)
			if got := idle.r.GiveBackIfIdle(); got != 0 {
				t.Errorf("after the wait GiveBackIfIdle says %v is left", got)
			}
			after, afterBytes := idle.dev.Live(), idle.dev.BufferBytes()
			t.Logf("busy %+v %d bytes, idle %+v %d bytes", busy, busyBytes, after, afterBytes)
			tt.check(t, busy, after, busyBytes, afterBytes)
			if got := idle.r.GiveBackIfIdle(); got != 0 || idle.dev.BufferBytes() != afterBytes {
				t.Errorf("a second call gave back again or waits %v", got)
			}
			// The next frame: the same writes and the same commands as the renderer that kept everything, but for the
			// buffers and bind groups that it makes again.
			var writes [2][]fakedevice.BufferWrite
			var ops [2][]string
			for i, g := range []*rig{idle, control} {
				g.dev.Reset()
				if _, err := g.r.Draw(window, tt.w, tt.h, tt.next, false); err != nil {
					t.Fatal(err)
				}
				writes[i] = g.dev.Writes
				for _, op := range g.dev.Ops() {
					if op != "NewBuffer" && op != "NewBindGroup" && op != "NewTexture" {
						ops[i] = append(ops[i], op)
					}
				}
			}
			if !reflect.DeepEqual(writes[0], writes[1]) {
				t.Errorf("the next frame wrote %d buffers, where the renderer that kept everything wrote %d, or other bytes", len(writes[0]), len(writes[1]))
			}
			if !reflect.DeepEqual(ops[0], ops[1]) {
				t.Errorf("the next frame made the calls\n%v\nwhere the renderer that kept everything made\n%v", ops[0], ops[1])
			}
		})
	}
}
