package engine

import (
	"github.com/rm4n0s/glutter/internal/gpu"
	"github.com/rm4n0s/glutter/ui"
)

// cfgFrames is the gpu.ExternalFrames of the engine's texture registry (Config.gpuTextures), which the software renderers
// draw the frames of package video from (step 84.1). It reads the registry when it is asked, since Run makes the registry
// after the renderers.
type cfgFrames struct{ cfg *Config }

// ExternalFrame implements gpu.ExternalFrames.
func (f cfgFrames) ExternalFrame(id int64) (*ui.Image, bool) {
	if f.cfg.gpuTextures == nil {
		return nil, false
	}
	return f.cfg.gpuTextures.ExternalFrame(id)
}

// Version implements gpu.ExternalFrames.
func (f cfgFrames) Version(id int64) uint64 {
	if f.cfg.gpuTextures == nil {
		return 0
	}
	return f.cfg.gpuTextures.Version(id)
}

// frames is the gpu.ExternalFrames of the configuration's texture registry; nil for no configuration.
func (c *Config) frames() gpu.ExternalFrames {
	if c == nil {
		return nil
	}
	return cfgFrames{cfg: c}
}
