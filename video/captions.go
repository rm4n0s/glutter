package video

import (
	"fmt"
	"html"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// ClosedCaptionFile is a parsed file of closed captions: each caption has the times when it is shown. Its captions are
// in the order of the file.
//
// video_player: lib/src/closed_caption_file.dart ClosedCaptionFile
type ClosedCaptionFile interface {
	// Captions returns every caption of the file, in the order of the file.
	Captions() []Caption
}

// Caption is one caption: its number, when in the video it is shown and dismissed, and its text.
//
// video_player: lib/src/closed_caption_file.dart Caption
type Caption struct {
	// Number is the number the caption was given.
	Number int
	// Start is when in the video the caption is shown.
	Start time.Duration
	// End is when in the video the caption is dismissed.
	End time.Duration
	// Text is the text that is shown between Start and End.
	Text string
}

// CaptionNone is no caption: zero times and no text.
//
// video_player: lib/src/closed_caption_file.dart Caption.none
var CaptionNone = Caption{}

// String describes the caption as Flutter does ("Caption(number: 1, start: 0:00:01.000000, end: 0:00:02.000000, text: a)").
//
// video_player: lib/src/closed_caption_file.dart Caption.toString
func (c Caption) String() string {
	return "Caption(number: " + strconv.Itoa(c.Number) + ", start: " + dartDuration(c.Start) + ", end: " + dartDuration(c.End) +
		", text: " + c.Text + ")"
}

// dartDuration formats a duration as Dart's Duration.toString does: hours:minutes:seconds.microseconds.
func dartDuration(d time.Duration) string {
	sign := ""
	if d < 0 {
		sign, d = "-", -d
	}
	us := d.Microseconds()
	return fmt.Sprintf("%s%d:%02d:%02d.%06d", sign, us/3_600_000_000, us/60_000_000%60, us/1_000_000%60, us%1_000_000)
}

// SubRipCaptionFile is a ClosedCaptionFile parsed from the SubRip format (.srt).
//
// video_player: lib/src/sub_rip.dart SubRipCaptionFile
type SubRipCaptionFile struct {
	fileContents string
	captions     []Caption
}

// NewSubRipCaptionFile parses the contents of a SubRip file. A caption whose times do not parse has the times zero and is
// dropped, as one whose start is its end.
//
// Deviation: a caption whose number is not a number is dropped; Flutter's int.parse throws (SPEC §12.10).
//
// video_player: lib/src/sub_rip.dart SubRipCaptionFile.new
func NewSubRipCaptionFile(fileContents string) *SubRipCaptionFile {
	return &SubRipCaptionFile{fileContents: fileContents, captions: parseSubRip(fileContents)}
}

// FileContents is the whole text of the file.
//
// video_player: lib/src/sub_rip.dart SubRipCaptionFile.fileContents
func (f *SubRipCaptionFile) FileContents() string { return f.fileContents }

// Captions implements ClosedCaptionFile.
//
// video_player: lib/src/sub_rip.dart SubRipCaptionFile.captions
func (f *SubRipCaptionFile) Captions() []Caption { return f.captions }

var (
	subRipTimeStamp = `\d\d:\d\d:\d\d,\d\d\d`
	subRipArrow     = ` --> `
	subRipRange     = regexp.MustCompile(subRipTimeStamp + subRipArrow + subRipTimeStamp)
	subRipStamp     = regexp.MustCompile(subRipTimeStamp)
)

func parseSubRip(file string) []Caption {
	var captions []Caption
	for _, lines := range captionBlocks(file) {
		if len(lines) < 3 {
			break
		}
		number, err := strconv.Atoi(strings.TrimSpace(lines[0]))
		if err != nil {
			continue
		}
		var start, end time.Duration
		if subRipRange.MatchString(lines[1]) {
			times := strings.Split(lines[1], subRipArrow)
			start, end = parseSubRipStamp(times[0]), parseSubRipStamp(times[1])
		}
		c := Caption{Number: number, Start: start, End: end, Text: strings.Join(lines[2:], "\n")}
		if c.Start != c.End {
			captions = append(captions, c)
		}
	}
	return captions
}

// parseSubRipStamp parses a time of a SubRip file, "00:01:59,084"; zero when it does not parse.
func parseSubRipStamp(s string) time.Duration {
	if !subRipStamp.MatchString(s) {
		return 0
	}
	comma := strings.Split(s, ",")
	hms := strings.Split(comma[0], ":")
	h, _ := strconv.Atoi(strings.TrimSpace(hms[0]))
	m, _ := strconv.Atoi(hms[1])
	sec, _ := strconv.Atoi(hms[2])
	ms, _ := strconv.Atoi(firstDigits(comma[1]))
	return time.Duration(h)*time.Hour + time.Duration(m)*time.Minute + time.Duration(sec)*time.Second + time.Duration(ms)*time.Millisecond
}

// firstDigits is the digits at the start of s.
func firstDigits(s string) string {
	i := 0
	for i < len(s) && s[i] >= '0' && s[i] <= '9' {
		i++
	}
	return s[:i]
}

// captionBlocks splits a file of captions into its blocks of lines that are not blank, as Flutter's readers do: a blank
// line, or the last line, ends a block.
func captionBlocks(file string) [][]string {
	lines := splitLines(file)
	var blocks [][]string
	var cur []string
	for i, line := range lines {
		blank := strings.TrimSpace(line) == ""
		if !blank {
			cur = append(cur, line)
		}
		if blank || i == len(lines)-1 {
			blocks = append(blocks, cur)
			cur = nil
		}
	}
	return blocks
}

// splitLines splits at "\n", "\r\n" and "\r", as Dart's LineSplitter does (no empty line after a final line break).
func splitLines(s string) []string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	s = strings.TrimSuffix(s, "\n")
	if s == "" {
		return nil
	}
	return strings.Split(s, "\n")
}

// WebVTTCaptionFile is a ClosedCaptionFile parsed from the WebVTT format (.vtt).
//
// video_player: lib/src/web_vtt.dart WebVTTCaptionFile
type WebVTTCaptionFile struct {
	captions []Caption
}

// NewWebVTTCaptionFile parses the contents of a WebVTT file. The metadata blocks are skipped, a cue whose times do not
// parse is dropped, and the markup of a cue's text is taken out.
//
// video_player: lib/src/web_vtt.dart WebVTTCaptionFile.new
func NewWebVTTCaptionFile(fileContents string) *WebVTTCaptionFile {
	return &WebVTTCaptionFile{captions: parseWebVTT(fileContents)}
}

// Captions implements ClosedCaptionFile.
//
// video_player: lib/src/web_vtt.dart WebVTTCaptionFile.captions
func (f *WebVTTCaptionFile) Captions() []Caption { return f.captions }

var (
	webVTTTimeStamp = `(\d+):(\d{2})(:\d{2})?\.(\d{3})`
	webVTTArrow     = ` --> `
	webVTTRange     = regexp.MustCompile(webVTTTimeStamp + webVTTArrow + webVTTTimeStamp)
	webVTTStamp     = regexp.MustCompile(webVTTTimeStamp)
	webVTTMetadata  = map[string]bool{"HEADER": true, "NOTE": true, "REGION": true, "WEBVTT": true}
)

func parseWebVTT(file string) []Caption {
	var captions []Caption
	number := 1
	for _, lines := range captionBlocks(file) {
		if len(lines) < 2 {
			continue
		}
		if webVTTMetadata[strings.Split(lines[0], " ")[0]] {
			continue
		}
		hasHeader := !strings.Contains(lines[0], webVTTArrow)
		if hasHeader {
			if n, err := strconv.Atoi(lines[0]); err == nil {
				number = n
			}
		}
		rangeLine, text := lines[0], lines[1:]
		if hasHeader {
			rangeLine, text = lines[1], lines[2:]
		}
		start, end, ok := parseWebVTTRange(rangeLine)
		if !ok {
			continue
		}
		captions = append(captions, Caption{Number: number, Start: start, End: end, Text: textOfMarkup(strings.Join(text, "\n"))})
		number++
	}
	return captions
}

// parseWebVTTRange parses the times of a cue, "00:09.000 --> 00:11.000 align:start".
func parseWebVTTRange(line string) (start, end time.Duration, ok bool) {
	if !webVTTRange.MatchString(line) {
		return 0, 0, false
	}
	times := strings.Split(line, webVTTArrow)
	start, ok1 := parseWebVTTStamp(times[0])
	end, ok2 := parseWebVTTStamp(times[1])
	return start, end, ok1 && ok2
}

// parseWebVTTStamp parses a time of a WebVTT file, "00:01:08.430" or "01:08.430", followed by the styles of the cue.
func parseWebVTTStamp(s string) (time.Duration, bool) {
	if !webVTTStamp.MatchString(s) {
		return 0, false
	}
	dot := strings.Split(s, ".")
	parts := strings.Split(dot[0], ":")
	if len(parts) > 3 || len(parts) < 2 {
		return 0, false
	}
	hours := 0
	if len(parts) == 3 {
		if len(parts[0]) < 2 {
			return 0, false
		}
		h, err := strconv.Atoi(parts[0])
		if err != nil {
			return 0, false
		}
		hours, parts = h, parts[1:]
	}
	minutes, err := strconv.Atoi(parts[0])
	if err != nil || minutes < 0 || minutes > 59 {
		return 0, false
	}
	seconds, err := strconv.Atoi(parts[1])
	if err != nil || seconds < 0 || seconds > 59 {
		return 0, false
	}
	ms, err := strconv.Atoi(strings.Split(dot[1], " ")[0])
	if err != nil {
		return 0, false
	}
	return time.Duration(hours)*time.Hour + time.Duration(minutes)*time.Minute + time.Duration(seconds)*time.Second +
		time.Duration(ms)*time.Millisecond, true
}

// markupTag is a tag of a cue's markup: "<v Roger>", "<i>", "</c>", "<c.yellow>".
var markupTag = regexp.MustCompile(`</?[A-Za-z][^>]*>`)

// textOfMarkup is the text of a cue without its markup, its character references decoded. Flutter parses the text as
// HTML and takes the text of the body, twice; this does the same for the markup of a cue.
func textOfMarkup(s string) string {
	for range 2 {
		s = html.UnescapeString(markupTag.ReplaceAllString(s, ""))
	}
	return s
}
