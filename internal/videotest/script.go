package videotest

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/rm4n0s/glutter/internal/platform"
)

// Script drives a player of a platform through what the display and browser tests of video check (steps 84.2 and 84.3): the
// app draws the player's frames as a texture layer, reads back every frame that the renderer drew, and hands each to Drawn with
// the number it shows. The script plays a second, seeks to the middle of frame 45, plays to the end, and plays again in a loop,
// and says what it saw as lines (Say): FRAME <ms since the play> <position in ms> <number>, SEEK 45 <number>, ENDED <number>,
// LOOPED <number>, and FAILED, NO-END, NO-LOOP or ENDED-IN-LOOP when something goes wrong. It first warms the renderer up with the
// same things (frames that change, frames that do not, a seek): a CPU renderer makes the pipeline of each on its first draw,
// which takes up to two seconds. Problems reads the lines. It is plain Go, used on the UI thread of the app.
//
// Flutter: no counterpart
type Script struct {
	// Player is the player of the video, which the app opened.
	Player platform.VideoPlayer
	// Say gets each line.
	Say func(line string)
	// Done is called once when the script is over (the app then closes the player and ends).
	Done func()
	// Now is the clock; time.Now when nil.
	Now func() time.Time

	phase                   string
	start, until            time.Time
	frames, mark            int // the frames that the player gave, and their count at a mark
	lastN, before           int // the number of the frame drawn last, and of the one drawn before a seek
	ended, sawHigh, stopped bool
}

// The phases of the script.
const (
	phaseOpen      = "open"
	phaseWarm      = "warm"
	phaseWarmPlay  = "warm-play"
	phaseWarmPause = "warm-pause"
	phaseWarmSeek  = "warm-seek"
	phaseWarmRest  = "warm-rest"
	phasePlay      = "play"
	phaseSettle    = "settle"
	phaseSeek      = "seek"
	phaseEnd       = "end"
	phaseEnded     = "ended"
	phaseLoop      = "loop"
	phaseDone      = "done"
)

func (s *Script) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

func (s *Script) say(format string, args ...any) { s.Say(fmt.Sprintf(format, args...)) }

func (s *Script) finish() {
	if s.stopped {
		return
	}
	s.phase, s.stopped = phaseDone, true
	s.Done()
}

// Over reports whether the script is over.
func (s *Script) Over() bool { return s.stopped }

// Ready is the player's Ready.
func (s *Script) Ready() {
	if s.phase == "" || s.phase == phaseOpen {
		s.phase = phaseWarm
	}
}

// Frame is the player's Frame.
func (s *Script) Frame() { s.frames++ }

// Ended is the player's Ended.
func (s *Script) Ended() {
	if s.phase == phaseLoop {
		s.say("ENDED-IN-LOOP")
	}
	s.ended = true
}

// Failed is the player's Failed.
func (s *Script) Failed(err error) {
	s.say("FAILED %v", err)
	s.finish()
}

// Drawn is a frame that the renderer drew, read back: n is the number it shows, or -1 for none.
func (s *Script) Drawn(n int) {
	if s.stopped || s.phase == "" || s.phase == phaseOpen || s.frames == 0 {
		return // nothing of the player was drawn yet
	}
	now := s.now()
	p := s.Player
	switch s.phase {
	case phaseWarm:
		if n == 0 {
			p.Play()
			s.phase = phaseWarmPlay
		}
	case phaseWarmPlay:
		if p.Position() >= 600*time.Millisecond {
			p.Pause()
			s.phase, s.until = phaseWarmPause, now.Add(500*time.Millisecond)
		}
	case phaseWarmPause:
		if now.After(s.until) {
			p.SeekTo(0)
			s.phase, s.mark = phaseWarmSeek, s.frames
		}
	case phaseWarmSeek:
		if s.frames > s.mark && n == 0 {
			s.phase, s.until = phaseWarmRest, now.Add(300*time.Millisecond)
		}
	case phaseWarmRest:
		if now.After(s.until) {
			s.start = now
			p.Play()
			s.phase = phasePlay
		}
	case phasePlay:
		s.say("FRAME %d %d %d", now.Sub(s.start).Milliseconds(), p.Position().Milliseconds(), n)
		if p.Position() >= time.Second {
			p.Pause()
			s.phase, s.until = phaseSettle, now.Add(400*time.Millisecond)
		}
	case phaseSettle:
		if now.After(s.until) {
			p.SeekTo((45*time.Second + time.Second/2) / FPS)
			s.phase, s.mark, s.before, s.until = phaseSeek, s.frames, n, now.Add(3*time.Second)
		}
	case phaseSeek:
		// A renderer whose read-back comes later (WebGPU) hands over frames drawn before the seek's frame came: the seek is
		// read from the first drawn frame that differs, or after 3 s.
		if s.frames > s.mark && (n != s.before || now.After(s.until)) {
			s.say("SEEK 45 %d", n)
			s.ended = false
			p.SetLooping(false)
			p.SeekTo(1800 * time.Millisecond)
			p.Play()
			s.phase, s.until = phaseEnd, now.Add(10*time.Second)
		}
	case phaseEnd:
		s.lastN = n
		switch {
		case s.ended:
			// The frames drawn just before the end may still come (a later read-back): the end is read 300 ms on.
			s.phase, s.until = phaseEnded, now.Add(300*time.Millisecond)
		case now.After(s.until):
			s.say("NO-END")
			s.finish()
		}
	case phaseEnded:
		s.lastN = n
		if !now.After(s.until) {
			break
		}
		s.say("ENDED %d", s.lastN)
		p.SetLooping(true)
		p.SeekTo(1700 * time.Millisecond)
		p.Play()
		s.phase, s.until = phaseLoop, now.Add(10*time.Second)
	case phaseLoop:
		if n >= 50 {
			s.sawHigh = true
		}
		switch {
		case s.sawHigh && n >= 0 && n < 10:
			s.say("LOOPED %d", n)
			s.finish()
		case now.After(s.until):
			s.say("NO-LOOP")
			s.finish()
		}
	}
}

// Tolerance is how far the drawn frames of a platform may be from the player's position and from the clock.
//
// Flutter: no counterpart
type Tolerance struct {
	// LagMin and LagMax bound the frames by which a drawn frame is behind the player's position (negative: ahead).
	LagMin, LagMax float64
	// EarlyMs and LateMs bound how far, in milliseconds, a frame was drawn before or after its time on the clock.
	EarlyMs, LateMs float64
	// MinDistinct is the fewest frames of the video that a second of playback draws.
	MinDistinct int
	// EndShort is how many frames before the last one the end may show: 0, except under Wine, whose media engine ends a video
	// without showing its last frame (step 84.5).
	EndShort int
}

// Problems reads the lines of a Script and says what is wrong: while playing every drawn frame shows a number, the numbers
// never go back, each is within the tolerance of the player's position and of the clock, and enough of them are drawn; the
// seek lands on frame 45, the end shows the last frame, and the loop starts again. None is a pass.
//
// Flutter: no counterpart
func Problems(lines []string, tol Tolerance) []string {
	var out []string
	var frames [][3]int
	seek, end, looped := -2, -2, false
	for _, line := range lines {
		f := strings.Fields(line)
		switch {
		case len(f) == 4 && f[0] == "FRAME":
			var v [3]int
			for i := range 3 {
				v[i], _ = strconv.Atoi(f[i+1])
			}
			frames = append(frames, v)
		case len(f) == 3 && f[0] == "SEEK":
			seek, _ = strconv.Atoi(f[2])
		case len(f) == 2 && f[0] == "ENDED":
			end, _ = strconv.Atoi(f[1])
		case len(f) == 2 && f[0] == "LOOPED":
			looped = true
		case len(f) > 0 && (f[0] == "FAILED" || f[0] == "NO-END" || f[0] == "NO-LOOP" || f[0] == "ENDED-IN-LOOP"):
			out = append(out, "the app says: "+line)
		}
	}
	distinct := map[int]bool{}
	var wallZero float64
	for i, f := range frames {
		wall, pos, n := float64(f[0]), float64(f[1]), f[2]
		if n < 0 {
			out = append(out, fmt.Sprintf("a drawn frame shows no number (%v)", f))
			continue
		}
		distinct[n] = true
		if i > 0 && n < frames[i-1][2] {
			out = append(out, fmt.Sprintf("a drawn frame shows %d after %d", n, frames[i-1][2]))
		}
		if lag := pos*FPS/1000 - float64(n); lag < tol.LagMin || lag > tol.LagMax {
			out = append(out, fmt.Sprintf("at the position %.0f ms the window shows %d, want about %.0f", pos, n, pos*FPS/1000))
		}
		at := float64(n) * 1000 / FPS
		if i == 0 {
			wallZero = wall - at
			continue
		}
		if late := wall - wallZero - at; late < -tol.EarlyMs || late > tol.LateMs {
			out = append(out, fmt.Sprintf("frame %d was drawn %.0f ms from its time", n, late))
		}
	}
	if len(distinct) < tol.MinDistinct {
		out = append(out, fmt.Sprintf("only %d frames of the video were drawn in a second of playback, want %d", len(distinct), tol.MinDistinct))
	}
	if seek != 45 {
		out = append(out, fmt.Sprintf("after the seek to frame 45 the window shows %d", seek))
	}
	if end < Frames-1-tol.EndShort || end > Frames-1 {
		out = append(out, fmt.Sprintf("at the end the window shows %d, want %d", end, Frames-1))
	}
	if !looped {
		out = append(out, "the looping video did not start again")
	}
	return out
}
