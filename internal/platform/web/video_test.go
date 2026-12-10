package web

import (
	"strings"
	"testing"
	"time"

	"github.com/rm4n0s/glutter/internal/platform"
)

func TestVideoMIMEOfANameByItsExtension(t *testing.T) {
	tests := []struct{ name, want string }{
		{"assets/count.mp4", "video/mp4"},
		{"clip.M4V", "video/mp4"},
		{"count.webm", "video/webm"},
		{"old.ogv", "video/ogg"},
		{"phone.mov", "video/quicktime"},
		{"film.mkv", "video/x-matroska"},
		{"https://example.com/v.webm?x=1", "video/webm"},
		{"noext", ""},
		{"picture.png", ""},
	}
	for _, tt := range tests {
		if got := videoMIME(tt.name); got != tt.want {
			t.Errorf("videoMIME(%q) = %q, want %q", tt.name, got, tt.want)
		}
	}
}

func TestVideoOfAnotherOriginIsLoadedWithCORS(t *testing.T) {
	const page = "http://127.0.0.1:8080"
	tests := []struct {
		url  string
		want bool
	}{
		{"http://127.0.0.1:8080/v.webm", false},
		{"/v.webm", false},
		{"v.webm", false},
		{"blob:http://127.0.0.1:8080/1234", false},
		{"data:video/webm;base64,AAAA", false},
		{"http://127.0.0.1:9090/v.webm", true},
		{"https://127.0.0.1:8080/v.webm", true},
		{"https://cdn.example.com/v.mp4", true},
	}
	for _, tt := range tests {
		if got := crossOrigin(page, tt.url); got != tt.want {
			t.Errorf("crossOrigin(%q) = %v, want %v", tt.url, got, tt.want)
		}
	}
}

func TestVideoMediaErrorNames(t *testing.T) {
	tests := []struct {
		code int
		want string
	}{
		{mediaErrAborted, "MEDIA_ERR_ABORTED"},
		{mediaErrNetwork, "MEDIA_ERR_NETWORK"},
		{mediaErrDecode, "MEDIA_ERR_DECODE"},
		{mediaErrSrcUnsupported, "MEDIA_ERR_SRC_NOT_SUPPORTED"},
		{0, "unknown"},
		{9, "unknown"},
	}
	for _, tt := range tests {
		if got := mediaErrorName(tt.code); got != tt.want {
			t.Errorf("mediaErrorName(%d) = %q, want %q", tt.code, got, tt.want)
		}
	}
}

func TestVideoTimesOfAMediaElement(t *testing.T) {
	tests := []struct {
		seconds float64
		want    time.Duration
	}{
		{0, 0},
		{-1, 0},
		{1.5, 1500 * time.Millisecond},
		{2.008, 2008 * time.Millisecond},
		{1e12, 0}, // a live stream's duration is Infinity, which the page gives as a huge number or not at all
	}
	for _, tt := range tests {
		if got := fromSeconds(tt.seconds); got.Round(time.Millisecond) != tt.want {
			t.Errorf("fromSeconds(%v) = %v, want %v", tt.seconds, got, tt.want)
		}
	}
	if got := seconds(1500 * time.Millisecond); got != 1.5 {
		t.Errorf("seconds(1.5 s) = %v", got)
	}
	got := rangesOf([]float64{0, 1.25, 1.5, 2, 3})
	want := []platform.VideoRange{{Start: 0, End: 1250 * time.Millisecond}, {Start: 1500 * time.Millisecond, End: 2 * time.Second}}
	if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Errorf("rangesOf = %v, want %v (an odd last value is dropped)", got, want)
	}
}

func TestVideoReasonsSayWhatToDo(t *testing.T) {
	if !strings.Contains(gestureReason, "gesture") || !strings.Contains(gestureReason, "volume 0") {
		t.Errorf("the reason of a refused play does not name the gesture and the volume 0: %q", gestureReason)
	}
	if !strings.Contains(serverRefusedReason, "Access-Control-Allow-Origin") {
		t.Errorf("the reason of a refused server does not name CORS: %q", serverRefusedReason)
	}
}
