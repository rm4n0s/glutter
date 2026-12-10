package web

import (
	"net/url"
	"path"
	"strings"
	"time"

	"github.com/rm4n0s/glutter/internal/platform"
)

// The parts of the web's video player (step 84.3, SPEC §34.3) that are plain Go, so that the tests of the host run them.

// videoMIME is the MIME type of a video by the extension of its name: the type of the Blob of an asset, and the codec of a
// VideoUnsupported error, since the browser does not say which codec it lacks; a URL's query is left out. "" for an extension
// it does not know.
func videoMIME(name string) string {
	if u, err := url.Parse(name); err == nil && u.Path != "" {
		name = u.Path // a URL's query and fragment are not the name's
	}
	switch strings.ToLower(path.Ext(name)) {
	case ".mp4", ".m4v":
		return "video/mp4"
	case ".webm":
		return "video/webm"
	case ".ogv", ".ogg":
		return "video/ogg"
	case ".mov":
		return "video/quicktime"
	case ".mkv":
		return "video/x-matroska"
	}
	return ""
}

// crossOrigin reports whether a URL is of another origin than the page's: such a video is loaded with crossOrigin
// "anonymous", so that its frames may be copied into a texture when its server allows it (Access-Control-Allow-Origin), and
// fails to load when it does not. A relative URL is the page's.
func crossOrigin(pageOrigin, raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || !u.IsAbs() {
		return false
	}
	switch u.Scheme {
	case "blob", "data":
		return false
	}
	return u.Scheme+"://"+u.Host != pageOrigin
}

// The codes of a MediaError (HTML, HTMLMediaElement.error).
const (
	mediaErrAborted        = 1
	mediaErrNetwork        = 2
	mediaErrDecode         = 3
	mediaErrSrcUnsupported = 4
)

// mediaErrorName is the name of the constant of a MediaError's code, for the metadata of an error.
func mediaErrorName(code int) string {
	switch code {
	case mediaErrAborted:
		return "MEDIA_ERR_ABORTED"
	case mediaErrNetwork:
		return "MEDIA_ERR_NETWORK"
	case mediaErrDecode:
		return "MEDIA_ERR_DECODE"
	case mediaErrSrcUnsupported:
		return "MEDIA_ERR_SRC_NOT_SUPPORTED"
	}
	return "unknown"
}

// gestureReason is the reason of the VideoPlaybackFailed of a play that the browser refused because the page had no gesture of
// the user (a NotAllowedError of play()).
const gestureReason = "the browser lets a page play a video with sound only after a gesture of the user; a video with the volume 0 may play without one"

// serverRefusedReason is the reason of the VideoOpenFailed of a URL whose server did not answer when asked again, or did not allow
// the page: a video of another origin is loaded with crossOrigin "anonymous", so its server must send Access-Control-Allow-Origin.
const serverRefusedReason = "the server does not answer, or a server of another origin does not allow the page (Access-Control-Allow-Origin)"

// seconds is a time as the seconds of a media element.
func seconds(d time.Duration) float64 { return d.Seconds() }

// fromSeconds is a time of a media element as a Duration; 0 for a value that is not finite or not above 0.
func fromSeconds(s float64) time.Duration {
	if !(s > 0) || s > 1e9 {
		return 0
	}
	return time.Duration(s * float64(time.Second))
}

// rangesOf turns the start and end times of a TimeRanges, flattened, into ranges.
func rangesOf(flat []float64) []platform.VideoRange {
	out := make([]platform.VideoRange, 0, len(flat)/2)
	for i := 0; i+1 < len(flat); i += 2 {
		out = append(out, platform.VideoRange{Start: fromSeconds(flat[i]), End: fromSeconds(flat[i+1])})
	}
	return out
}
