package engine

import "github.com/rm4n0s/glutter/internal/platform"

var _ platform.VideoHost = (*handler)(nil)

// Video implements platform.VideoHost: the video player of the platform (step 84.1), made once for the run, on the UI
// thread, so that every controller shares it (on Linux, one GStreamer).
func (h *handler) Video() platform.Video {
	if h.video == nil {
		h.video = processVideo()
	}
	return h.video
}

// VideoTextures implements platform.VideoHost: the engine's texture registry, where package video registers its players as
// sources of frames, which every renderer draws.
func (h *handler) VideoTextures() platform.VideoTextures {
	if h.gpu.textures == nil {
		return nil
	}
	return h.gpu.textures
}
