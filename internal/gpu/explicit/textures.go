package explicit

import (
	"sync"

	"github.com/rm4n0s/glutter/ui"
)

// TextureRegistry is the table of the textures that an app shows in its windows with a TextureLayer (SPEC §27.4):
// package gpu registers a texture of the renderer's device and gets an id, the scene names the id, and the renderer
// looks the texture up when it draws the layer. A texture has a version that MarkFrameAvailable raises; the damage
// tracker hashes it, so that a frame in which the app wrote the texture damages the layer's rectangle. It also holds the
// sources of frames of package video (RegisterFrames, step 84.1): every renderer draws their frames, through
// gpu.ExternalFrames, which the registry implements. It is used on the UI thread (the lock is for the tests that read it
// from another goroutine).
//
// Flutter: no counterpart (the embedder's texture registry, FlutterEngineRegisterExternalTexture)
type TextureRegistry struct {
	mu      sync.Mutex
	next    int64
	entries map[int64]*registered
}

type registered struct {
	dev     Device
	tex     Texture
	frame   func() *ui.Image // the newest frame of a source of frames; nil for a texture
	host    func() (handle any, width, height int, ok bool)
	version uint64
}

// NewTextureRegistry returns an empty registry.
//
// Flutter: no counterpart
func NewTextureRegistry() *TextureRegistry { return &TextureRegistry{entries: map[int64]*registered{}} }

// Register adds a texture of the device and returns its id, from 1 up. The id is not used again.
//
// Flutter: no counterpart (FlutterEngineRegisterExternalTexture)
func (r *TextureRegistry) Register(dev Device, tex Texture) int64 {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.next++
	r.entries[r.next] = &registered{dev: dev, tex: tex, version: 1}
	return r.next
}

// Unregister removes the texture and reports whether the id was registered.
//
// Flutter: no counterpart (FlutterEngineUnregisterExternalTexture)
func (r *TextureRegistry) Unregister(id int64) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	_, ok := r.entries[id]
	delete(r.entries, id)
	return ok
}

// RegisterFrames adds a source of frames and returns its id, from the ids of the textures: frame returns the source's
// newest frame (premultiplied RGBA pixels that do not change), or nil while it has none. The renderers call frame on the
// UI thread when they draw a layer that names the id. MarkFrameAvailable says that it has a new one.
//
// Flutter: no counterpart (FlutterEngineRegisterExternalTexture)
func (r *TextureRegistry) RegisterFrames(frame func() *ui.Image) int64 {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.next++
	r.entries[r.next] = &registered{frame: frame, version: 1}
	return r.next
}

// RegisterHostFrames adds a source of frames that the platform keeps (the web's <video> element, step 84.3; AVFoundation's
// CVPixelBuffers, step 88.1): host returns its newest frame as a handle that the device of a GPU renderer copies from
// (HostImageWriter) or wraps as a texture (HostImageWrapper), with its size; frame returns it as pixels, for a renderer that
// cannot take the handle. Both may answer that there is no frame yet.
//
// Flutter: no counterpart (FlutterEngineRegisterExternalTexture)
func (r *TextureRegistry) RegisterHostFrames(frame func() *ui.Image, host func() (handle any, width, height int, ok bool)) int64 {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.next++
	r.entries[r.next] = &registered{frame: frame, host: host, version: 1}
	return r.next
}

// HostFrame returns the newest frame of a source that RegisterHostFrames added, as the platform's handle, with its size.
// ok is false for any other id, and while the source has no frame.
//
// Flutter: no counterpart
func (r *TextureRegistry) HostFrame(id int64) (handle any, width, height int, ok bool) {
	r.mu.Lock()
	e, found := r.entries[id]
	r.mu.Unlock()
	if !found || e.host == nil {
		return nil, 0, 0, false
	}
	handle, width, height, ok = e.host()
	if width <= 0 || height <= 0 {
		return nil, 0, 0, false
	}
	return handle, width, height, ok
}

// UnregisterFrames removes the source of frames with the id; an id that is not registered is ignored.
//
// Flutter: no counterpart (FlutterEngineUnregisterExternalTexture)
func (r *TextureRegistry) UnregisterFrames(id int64) { r.Unregister(id) }

// ExternalFrame implements gpu.ExternalFrames.
//
// Flutter: no counterpart
func (r *TextureRegistry) ExternalFrame(id int64) (*ui.Image, bool) {
	r.mu.Lock()
	e, ok := r.entries[id]
	r.mu.Unlock()
	if !ok || e.frame == nil {
		return nil, false
	}
	img := e.frame()
	return img, img != nil
}

// IsFrameSource reports whether the id is that of a source of frames.
//
// Flutter: no counterpart
func (r *TextureRegistry) IsFrameSource(id int64) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	e, ok := r.entries[id]
	return ok && e.frame != nil
}

// FrameSources is the number of registered sources of frames.
//
// Flutter: no counterpart
func (r *TextureRegistry) FrameSources() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	n := 0
	for _, e := range r.entries {
		if e.frame != nil {
			n++
		}
	}
	return n
}

// Lookup returns the texture with the id if it is registered and belongs to the device: a texture of a device that was
// lost is not drawn by the one that replaced it. A source of frames is no texture.
//
// Flutter: no counterpart
func (r *TextureRegistry) Lookup(dev Device, id int64) (Texture, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	e, ok := r.entries[id]
	if !ok || e.tex == nil || e.dev != dev {
		return nil, false
	}
	return e.tex, true
}

// MarkFrameAvailable says that the texture has a new frame, and reports whether the id is registered.
//
// Flutter: no counterpart (FlutterEngineMarkExternalTextureFrameAvailable)
func (r *TextureRegistry) MarkFrameAvailable(id int64) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	e, ok := r.entries[id]
	if ok {
		e.version++
	}
	return ok
}

// Version is a number that changes when the texture has a new frame; 0 for an id that is not registered.
//
// Flutter: no counterpart
func (r *TextureRegistry) Version(id int64) uint64 {
	r.mu.Lock()
	defer r.mu.Unlock()
	if e, ok := r.entries[id]; ok {
		return e.version
	}
	return 0
}

// DropDevice forgets the textures of the device, which is gone. The sources of frames stay.
//
// Flutter: no counterpart
func (r *TextureRegistry) DropDevice(dev Device) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for id, e := range r.entries {
		if e.tex != nil && e.dev == dev {
			delete(r.entries, id)
		}
	}
}

// Len is the number of registered textures.
//
// Flutter: no counterpart
func (r *TextureRegistry) Len() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.entries)
}
