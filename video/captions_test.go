package video

import (
	"testing"
	"time"
)

// The tests of the caption files are ported from the package's web_vtt_test.dart, sub_rip_file_test.dart and
// closed_caption_file_test.dart.

func TestCaptionString(t *testing.T) {
	c := Caption{Number: 1, Start: time.Second, End: 2 * time.Second, Text: "caption"}
	want := "Caption(number: 1, start: 0:00:01.000000, end: 0:00:02.000000, text: caption)"
	if got := c.String(); got != want {
		t.Errorf("String() = %q, want %q", got, want)
	}
}

func TestWebVTTCaptionFile(t *testing.T) {
	type want struct {
		index      int // the caption checked; -1 for the last
		number     int // 0 when not checked
		start, end time.Duration
		text       string
	}
	tests := []struct {
		name  string
		file  string
		count int
		want  *want
	}{
		{"with metadata", fileValidVttWithMetadata, 1, &want{0, 0, time.Second, 2500 * time.Millisecond, "We are in New York City"}},
		{"with multiline", fileValidVttWithMultiline, 1, &want{0, 2, 2800 * time.Millisecond, 3283 * time.Millisecond,
			"— It will perforate your stomach.\n— You could die."}},
		{"with multiline without identifier", fileValidVttWithMultilineWithoutIdentifier, 1, &want{0, 1, 2800 * time.Millisecond,
			3283 * time.Millisecond, "— It will perforate your stomach.\n— You could die."}},
		{"with styles tags", fileValidVttWithStyles, 3, &want{0, 0, 5200 * time.Millisecond, 6 * time.Second,
			"You know I'm so excited my glasses are falling off here."}},
		{"with subtitling features", fileValidVttWithSubtitlingFeatures, 3, &want{-1, 0, 4 * time.Second, 5 * time.Second, "Transcrit par Célestes™"}},
		{"with hours", fileValidVttWithHours, 1, &want{-1, 1, time.Second, 2 * time.Second, "This is a test."}},
		{"without hours", fileValidVttWithoutHours, 1, &want{-1, 1, 3 * time.Second, 4 * time.Second, "This is a test."}},
		{"invalid seconds", fileInvalidSeconds, 0, nil},
		{"invalid minutes", fileInvalidMinutes, 0, nil},
		{"invalid hours", fileInvalidHours, 0, nil},
		{"a component too long", fileTimeComponentTooLong, 0, nil},
		{"a component too short", fileTimeComponentTooShort, 0, nil},
		{"malformed", fileMalformedvtt, 1, &want{0, 1, 13 * time.Second, 16 * time.Second, "Valid"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cs := NewWebVTTCaptionFile(tt.file).Captions()
			if len(cs) != tt.count {
				t.Fatalf("%d captions, want %d: %v", len(cs), tt.count, cs)
			}
			if tt.want == nil {
				return
			}
			i := tt.want.index
			if i < 0 {
				i = len(cs) - 1
			}
			c := cs[i]
			if (tt.want.number != 0 && c.Number != tt.want.number) || c.Start != tt.want.start || c.End != tt.want.end || c.Text != tt.want.text {
				t.Errorf("caption = %v, want %+v", c, *tt.want)
			}
		})
	}
	// The subtitling features number their first caption 1.
	if n := NewWebVTTCaptionFile(fileValidVttWithSubtitlingFeatures).Captions()[0].Number; n != 1 {
		t.Errorf("first number %d", n)
	}
}

func TestSubRipCaptionFile(t *testing.T) {
	f := NewSubRipCaptionFile(fileValidsubrip)
	want := []Caption{
		{1, 6 * time.Second, 12*time.Second + 74*time.Millisecond, "This is a test file"},
		{2, time.Minute + 54*time.Second + 724*time.Millisecond, time.Minute + 56*time.Second + 760*time.Millisecond, "- Hello.\n- Yes?"},
		{3, time.Minute + 56*time.Second + 884*time.Millisecond, time.Minute + 58*time.Second + 954*time.Millisecond,
			"These are more test lines\nYes, these are more test lines."},
		{4, time.Hour + time.Minute + 59*time.Second + 84*time.Millisecond, time.Hour + 2*time.Minute + time.Second + 552*time.Millisecond,
			"- [ Machinery Beeping ]\n- I'm not sure what that was,"},
	}
	got := f.Captions()
	if len(got) != len(want) {
		t.Fatalf("%d captions, want %d", len(got), len(want))
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("caption %d = %v, want %v", i, got[i], want[i])
		}
	}
	if f.FileContents() != fileValidsubrip {
		t.Error("FileContents differs")
	}
	malformed := NewSubRipCaptionFile(fileMalformedsubrip).Captions()
	if len(malformed) != 1 || malformed[0] != (Caption{2, 15 * time.Second, 17*time.Second + 74*time.Millisecond, "This one is valid"}) {
		t.Errorf("malformed: %v", malformed)
	}
}
