package gpu

import "github.com/rm4n0s/glutter/ui"

// ExternalFrames gives the frames of the sources outside the renderer that texture layers show: the players of package video
// (step 84.1, SPEC §34). A source is registered in the engine's texture registry, beside the textures of package gpu, and
// its id is the TextureID of a ui.TextureLayer. A renderer that draws such a layer takes the source's newest frame and
// draws it as an image: soft draws its pixels, and a GPU renderer keeps one texture for each source, which it writes again
// when the frame changes. It is used on the UI thread.
//
// Flutter: no counterpart (the embedder's external textures, FlutterEngineRegisterExternalTexture)
type ExternalFrames interface {
	// ExternalFrame returns the newest frame of the source with the id: premultiplied RGBA pixels, which do not change
	// (a new frame is a new image). ok is false when the id is not a source of frames, or the source has no frame yet.
	ExternalFrame(id int64) (frame *ui.Image, ok bool)
	// Version is a number that changes when the source with the id has a new frame; 0 for an id that is not registered.
	Version(id int64) uint64
}
