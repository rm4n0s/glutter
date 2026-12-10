package web

import (
	"context"
	"syscall/js"
	"time"

	"github.com/rm4n0s/errors"

	"github.com/rm4n0s/glutter/internal/platform"
	"github.com/rm4n0s/glutter/ui"
)

// Video is the video player of the web (step 84.3, SPEC §34.3): a <video> element for each player, in the page but not seen,
// whose frames stay in the browser. A GPU renderer copies the newest one into its texture when the player says it has a new one
// (platform.VideoHostFrames: WebGPU's copyExternalImageToTexture, WebGL 2's texSubImage2D of the element), and the 2D canvas
// renderer reads it back through a canvas. requestVideoFrameCallback says when a frame is new (or, where a browser has none, a
// change of currentTime seen at an animation frame). The browser plays the sound and keeps the picture in step with it.
//
// Flutter: no counterpart (video_player_web VideoPlayer)
type Video struct {
	factory js.Value
}

var _ platform.Video = (*Video)(nil)

// NewVideo returns the player of the page.
//
// Flutter: no counterpart
func NewVideo() *Video { return &Video{} }

// Platform implements platform.Video.
func (v *Video) Platform() string { return "web" }

// Open implements platform.Video: an asset plays from a Blob of its bytes, a URL directly (of another origin with crossOrigin
// "anonymous", so that only a server that allows it is played); the web has no files. The headers of a URL are not sent: a
// <video> element cannot send headers of its own, as in Flutter's web player.
func (v *Video) Open(src platform.VideoSource, sink platform.VideoSink) (platform.VideoPlayer, error) {
	var url, blob string
	switch src.Kind {
	case platform.VideoSourceAsset:
		mime := videoMIME(src.URI)
		u8 := global().Get("Uint8Array").New(len(src.Data))
		js.CopyBytesToJS(u8, src.Data)
		opts := map[string]any{}
		if mime != "" {
			opts["type"] = mime
		}
		b := global().Get("Blob").New([]any{u8}, opts)
		blob = global().Get("URL").Call("createObjectURL", b).String()
		url = blob
	case platform.VideoSourceNetwork:
		url = src.URI
	case platform.VideoSourceFile:
		return nil, errors.New(platform.TagVideoOpenFailed, "the web has no files", "platform", "web", "source", src.URI,
			"reason", "a page cannot read a file by its path")
	default:
		return nil, errors.New(platform.TagVideoOpenFailed, "the kind of the source is not given", "platform", "web",
			"source", src.URI, "reason", "unspecified kind")
	}
	if !v.factory.Truthy() {
		v.factory = newVideoFactory()
	}
	p := &videoPlayer{sink: sink, source: src.URI, mime: videoMIME(src.URI), blob: blob, speed: 1, volume: 1}
	p.emit = js.FuncOf(p.onEvent)
	origin := global().Get("location").Get("origin").String()
	p.obj = v.factory.Invoke(url, crossOrigin(origin, url), src.Kind == platform.VideoSourceNetwork, p.emit)
	p.el = p.obj.Get("el")
	return p, nil
}

// videoPlayer is one <video> element. Its methods and the callback of its events run on the UI goroutine (the page has one
// thread); closed makes it quiet.
type videoPlayer struct {
	sink   platform.VideoSink
	source string
	mime   string
	blob   string // the object URL of an asset's Blob, revoked at Close
	obj    js.Value
	el     js.Value
	emit   js.Func

	closed, ready, failed bool
	wantPlay, looping     bool
	volume, speed         float64
	pendingSeek           time.Duration
	seekPending           bool
	width, height         int
	frames                uint64 // the frames said so far
	hasFrame              bool

	pixFrame uint64 // the frame whose pixels pix holds
	pix      *ui.Image
}

var (
	_ platform.VideoPlayer     = (*videoPlayer)(nil)
	_ platform.VideoHostFrames = (*videoPlayer)(nil)
)

// onEvent is the callback of the element's events (newVideoFactory): its first argument names the event.
func (p *videoPlayer) onEvent(_ js.Value, args []js.Value) any {
	if p.closed || len(args) == 0 {
		return nil
	}
	switch args[0].String() {
	case "ready":
		p.onReady(args[1].Int(), args[2].Int(), args[3].Float())
	case "frame":
		p.onFrame(args[1].Float(), args[2].Int(), args[3].Int())
	case "buffering":
		p.sink.Buffering(args[1].Bool())
	case "buffered":
		flat := make([]float64, args[1].Length())
		for i := range flat {
			flat[i] = args[1].Index(i).Float()
		}
		p.sink.Buffered(rangesOf(flat))
	case "ended":
		p.sink.Ended()
	case "error":
		p.onError(args[1].Int(), args[2].String(), args[3].Int())
	case "refused":
		p.onRefused(args[1].String(), args[2].String())
	}
	return nil
}

// onReady is loadedmetadata: the size and the length are known; what the app asked before is done now.
func (p *videoPlayer) onReady(w, h int, duration float64) {
	if p.ready {
		return
	}
	p.ready, p.width, p.height = true, w, h
	p.sink.Ready(platform.VideoInfo{Width: w, Height: h, Duration: fromSeconds(duration)})
	p.el.Set("loop", p.looping)
	p.applyVolume()
	p.el.Set("playbackRate", p.speed)
	if p.seekPending {
		p.seekPending = false
		p.el.Set("currentTime", seconds(p.pendingSeek))
	}
	if p.wantPlay {
		p.obj.Call("play")
	}
}

// onFrame says that the element has a new frame (requestVideoFrameCallback, loadeddata or seeked).
func (p *videoPlayer) onFrame(at float64, w, h int) {
	if w <= 0 || h <= 0 {
		return
	}
	p.width, p.height = w, h
	p.frames++
	p.hasFrame = true
	p.sink.Frame(nil, fromSeconds(at))
}

// onError is the element's error event: a source the browser cannot play is VideoUnsupported (the browser does not say which
// codec it lacks, so the codec is the MIME type of the source), a source that does not load is VideoOpenFailed, and an error
// after the video was open is VideoPlaybackFailed. status is what the server of a URL that the browser could not play answered
// when it was asked again: its HTTP status, -1 when it did not answer or refused the page (CORS), 0 when it was not asked.
func (p *videoPlayer) onError(code int, message string, status int) {
	if p.failed || code == mediaErrAborted {
		return
	}
	p.failed = true
	var err error
	switch {
	case p.ready:
		err = errors.New(platform.TagVideoPlaybackFailed, "the browser cannot go on playing the video", "platform", "web",
			"reason", message, "code", mediaErrorName(code))
	case code == mediaErrSrcUnsupported && status < 0:
		err = errors.New(platform.TagVideoOpenFailed, "the server of the video does not answer, or does not allow the page", "platform", "web",
			"source", p.source, "reason", serverRefusedReason, "code", mediaErrorName(code))
	case code == mediaErrSrcUnsupported && status >= 400 && status != 405 && status != 501:
		err = errors.New(platform.TagVideoOpenFailed, "the server of the video answers with an error", "platform", "web",
			"source", p.source, "reason", message, "status", status, "code", mediaErrorName(code))
	case code == mediaErrSrcUnsupported:
		err = errors.New(platform.TagVideoUnsupported, "the browser cannot play the video's format or codec", "platform", "web",
			"codec", p.mime, "source", p.source, "reason", message, "code", mediaErrorName(code))
	default:
		err = errors.New(platform.TagVideoOpenFailed, "the browser cannot open the video", "platform", "web",
			"source", p.source, "reason", message, "code", mediaErrorName(code))
	}
	p.sink.Failed(err)
}

// onRefused is a play() that the browser refused. A NotAllowedError is the rule that a page plays sound only after a gesture
// of the user: VideoPlaybackFailed with that reason (the volume 0 lets the video play). Any other refusal (an AbortError of a
// play that a pause or a new source ended) is no failure.
func (p *videoPlayer) onRefused(name, message string) {
	if name != "NotAllowedError" || p.failed {
		return
	}
	p.failed = true
	p.sink.Playing(false)
	p.sink.Failed(errors.New(platform.TagVideoPlaybackFailed, "the browser did not let the page play the video", "platform", "web",
		"reason", gestureReason, "name", name, "message", message))
}

// Play implements platform.VideoPlayer.
func (p *videoPlayer) Play() {
	if p.closed {
		return
	}
	p.wantPlay = true
	if p.ready {
		p.obj.Call("play")
	}
}

// Pause implements platform.VideoPlayer.
func (p *videoPlayer) Pause() {
	if p.closed {
		return
	}
	p.wantPlay = false
	p.el.Call("pause")
}

// SeekTo implements platform.VideoPlayer.
func (p *videoPlayer) SeekTo(at time.Duration) {
	if p.closed {
		return
	}
	if !p.ready {
		p.pendingSeek, p.seekPending = at, true
		return
	}
	p.el.Set("currentTime", seconds(at))
}

// SetLooping implements platform.VideoPlayer.
func (p *videoPlayer) SetLooping(looping bool) {
	p.looping = looping
	if !p.closed && p.ready {
		p.el.Set("loop", looping)
	}
}

// SetVolume implements platform.VideoPlayer: the volume 0 mutes the element, as Flutter's web player does, which lets a page
// play it without a gesture of the user.
func (p *videoPlayer) SetVolume(volume float64) {
	p.volume = volume
	if !p.closed {
		p.applyVolume()
	}
}

func (p *videoPlayer) applyVolume() {
	p.el.Set("muted", p.volume == 0)
	if p.volume > 0 {
		p.el.Set("volume", min(p.volume, 1))
	}
}

// SetSpeed implements platform.VideoPlayer.
func (p *videoPlayer) SetSpeed(speed float64) {
	p.speed = speed
	if !p.closed && p.ready {
		p.el.Set("playbackRate", speed)
	}
}

// Position implements platform.VideoPlayer: the element's currentTime.
func (p *videoPlayer) Position() time.Duration {
	if p.closed {
		return 0
	}
	return fromSeconds(p.el.Get("currentTime").Float())
}

// Close implements platform.VideoPlayer: the element stops, lets its decoder go and leaves the page, and the Blob's URL is
// revoked. The sink is quiet from here on.
func (p *videoPlayer) Close() {
	if p.closed {
		return
	}
	p.closed = true
	p.obj.Call("close")
	p.emit.Release()
	if p.blob != "" {
		global().Get("URL").Call("revokeObjectURL", p.blob)
	}
	p.pix = nil
}

// HostFrame implements platform.VideoHostFrames: the element, which the GPU renderers copy from.
func (p *videoPlayer) HostFrame() (handle any, width, height int, ok bool) {
	if p.closed || !p.hasFrame {
		return nil, 0, 0, false
	}
	return p.el, p.width, p.height, true
}

// FramePixels implements platform.VideoHostFrames: the frame drawn into a canvas and read back, once for each frame. A video of
// another origin whose server does not allow it has no pixels to read.
func (p *videoPlayer) FramePixels() *ui.Image {
	if p.closed || !p.hasFrame {
		return nil
	}
	if p.pix != nil && p.pixFrame == p.frames {
		return p.pix
	}
	data := p.obj.Call("pixels", p.width, p.height)
	if !data.Truthy() || data.Length() != p.width*p.height*4 {
		return nil
	}
	buf := make([]byte, data.Length())
	js.CopyBytesToGo(buf, data)
	img, err := ui.DecodeImageFromPixels(context.Background(), buf, p.width, p.height, ui.PixelFormatRGBA8888)
	if err != nil {
		return nil // the size is the element's own, so this does not happen
	}
	p.pix, p.pixFrame = img, p.frames
	return img
}

// newVideoFactory makes the JavaScript function that makes a player's element and listens to it: it returns an object with the
// element, play (which reports a refusal), pixels (the frame read back through a canvas) and close.
func newVideoFactory() js.Value {
	return global().Get("Function").New("src", "cross", "check", "emit", `
		var v = document.createElement("video");
		v.autoplay = false;
		v.controls = false;
		v.playsInline = true;
		v.preload = "auto";
		v.setAttribute("aria-hidden", "true");
		v.style.cssText = "position:fixed;left:0;top:0;width:2px;height:2px;opacity:0;pointer-events:none;z-index:-1";
		if (cross) v.crossOrigin = "anonymous";
		var closed = false, handle = 0, last = -1, canvas = null, ctx = null;
		var rvfc = typeof v.requestVideoFrameCallback === "function";
		function frame(t) { if (!closed && v.readyState >= 2) emit("frame", t, v.videoWidth, v.videoHeight); }
		function onFrame(now, meta) {
			if (closed) return;
			frame(meta.mediaTime);
			handle = v.requestVideoFrameCallback(onFrame);
		}
		function poll() {
			if (closed) return;
			if (v.readyState >= 2 && v.currentTime !== last) { last = v.currentTime; frame(last); }
			handle = requestAnimationFrame(poll);
		}
		if (rvfc) handle = v.requestVideoFrameCallback(onFrame); else handle = requestAnimationFrame(poll);
		function ranges() {
			var out = [], b = v.buffered;
			for (var i = 0; i < b.length; i++) { out.push(b.start(i), b.end(i)); }
			return out;
		}
		v.addEventListener("loadedmetadata", function () {
			if (!closed) emit("ready", v.videoWidth, v.videoHeight, isFinite(v.duration) ? v.duration : 0);
		});
		v.addEventListener("loadeddata", function () { frame(v.currentTime); });
		v.addEventListener("seeked", function () { frame(v.currentTime); });
		v.addEventListener("waiting", function () { if (!closed) emit("buffering", true); });
		v.addEventListener("playing", function () { if (!closed) emit("buffering", false); });
		v.addEventListener("progress", function () { if (!closed) emit("buffered", ranges()); });
		// At the end and at a pause the frame is said again: a browser may have given a copy the frame before the one it
		// shows (Firefox's WebGPU), and no new frame would come to replace it.
		v.addEventListener("pause", function () { frame(v.currentTime); });
		v.addEventListener("ended", function () { frame(v.currentTime); if (!closed) emit("ended"); });
		v.addEventListener("error", function () {
			if (closed) return;
			var e = v.error, code = e ? e.code : 0, msg = e && e.message ? e.message : "";
			if (code === 4 && check) {
				// A URL: the browser says the same of a server that does not answer, that refuses the page (CORS) and of a
				// format it lacks, so the server is asked.
				fetch(src, { method: "HEAD", mode: cross ? "cors" : "same-origin", credentials: "omit" }).then(
					function (r) { if (!closed) emit("error", code, msg, r.status); },
					function () { if (!closed) emit("error", code, msg, -1); });
				return;
			}
			emit("error", code, msg, 0);
		});
		document.body.appendChild(v);
		v.src = src;
		v.load();
		return {
			el: v,
			play: function () {
				var p = v.play();
				if (p && p.catch) p.catch(function (e) {
					if (!closed) emit("refused", e && e.name ? e.name : "", e && e.message ? e.message : "");
				});
			},
			pixels: function (w, h) {
				try {
					if (!canvas) { canvas = document.createElement("canvas"); }
					if (canvas.width !== w) canvas.width = w;
					if (canvas.height !== h) canvas.height = h;
					if (!ctx) ctx = canvas.getContext("2d", { willReadFrequently: true });
					ctx.drawImage(v, 0, 0, w, h);
					return ctx.getImageData(0, 0, w, h).data;
				} catch (e) {
					return null;
				}
			},
			close: function () {
				closed = true;
				if (rvfc) { if (handle) v.cancelVideoFrameCallback(handle); } else cancelAnimationFrame(handle);
				v.pause();
				v.removeAttribute("src");
				v.load();
				v.remove();
				canvas = null; ctx = null;
			},
		};`)
}
