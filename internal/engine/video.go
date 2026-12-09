package engine

import "github.com/rm4n0s/glutter/internal/platform"

var _ platform.VideoHost = (*handler)(nil)

// Video implements platform.VideoHost: the video player of the platform (step 84.1).
func (h *handler) Video() platform.Video { return processVideo() }

// VideoTextures implements platform.VideoHost: the engine's texture registry, where package video registers its players as
// sources of frames, which every renderer draws.
func (h *handler) VideoTextures() platform.VideoTextures {
	if h.gpu.textures == nil {
		return nil
	}
	return h.gpu.textures
}
