//go:build linux && !android

package engine

import (
	"context"
	"github.com/rm4n0s/glutter/internal/gpu/shadercache"
	"log/slog"
	"os"
	"time"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/glutter/internal/gpu"
	"github.com/rm4n0s/glutter/internal/gpu/explicit"
	"github.com/rm4n0s/glutter/internal/gpu/gles"
	"github.com/rm4n0s/glutter/internal/gpu/vulkan"
	"github.com/rm4n0s/glutter/internal/netget"
	"github.com/rm4n0s/glutter/internal/platform"
	"github.com/rm4n0s/glutter/internal/platform/linux"
	"github.com/rm4n0s/glutter/internal/platform/linux/filemap"
	"github.com/rm4n0s/glutter/internal/platform/linux/fontconfig"
	"github.com/rm4n0s/glutter/internal/platform/linux/gst"
	"github.com/rm4n0s/glutter/internal/platform/linux/secretservice"
	"github.com/rm4n0s/glutter/internal/platform/linux/wayland"
	"github.com/rm4n0s/glutter/internal/platform/linux/x11"
	"github.com/rm4n0s/glutter/internal/platform/linux/xdgpaths"
	"github.com/rm4n0s/glutter/internal/prefsfile"
	"github.com/rm4n0s/glutter/internal/text"
)

// This file chooses what Run uses on Linux: Wayland or X11 for the platform, OpenGL
// ES for the renderer, fontconfig for the fonts (SPEC §6.3 rules 1 and 5).

// connectDisplay connects to the display server: Wayland or X11, as linux.Select
// chooses.
func connectDisplay(cfg *Config, getenv func(string) string, log *slog.Logger) (connection, error) {
	conn, _, err := linux.Select(linux.Selection{
		Backend: cfg.Backend,
		Getenv:  getenv,
		Wayland: cfg.waylandConnector(),
		X11:     cfg.x11Connector(),
		Logger:  log,
	})
	if err != nil {
		return nil, err
	}
	return conn, nil
}

// screenshotPath is the file of the self-capture: the value of GLUTTER_SCREENSHOT.
func screenshotPath(value string, _ func(string) string) string { return value }

// processStart is when the process started, if the system says.
func processStart() (time.Time, bool) { return linux.ProcessStart() }

// rendererCandidates are the renderers of Linux in the order auto tries them (SPEC §9.6): vulkan, then
// gles, then soft. A Vulkan whose only device is a CPU (lavapipe) does not count: it is used only when asked
// for by name, so auto goes on to GLES. A GLES whose GL_RENDERER names a rasterizer on the CPU (llvmpipe,
// the OpenGL of a virtual machine with no GPU) does not count either, and auto goes on to soft, which draws
// into the window's shared memory and redraws only what changed; GLES by name still uses it. soft is the
// last: with a GPU nothing reaches it, and without libEGL or a usable context it is what is left.
func rendererCandidates() []rendererCandidate {
	return []rendererCandidate{
		{Name: "vulkan", New: newVulkanRenderer},
		{Name: "gles", New: newGLESRenderer},
		{Name: "soft", New: newSoftWindowRenderer},
	}
}

// newSoftWindowRenderer makes the software renderer of the Linux desktop, over the pixel buffers
// of the windows (Wayland's wl_shm, X11's MIT-SHM or XPutImage).
func newSoftWindowRenderer(cfg *Config, log *slog.Logger) renderer {
	r := newSHMRenderer(func(h gpu.SurfaceHandle) (gpu.PixelTarget, bool) {
		if cfg.pixelTarget == nil {
			return nil, false
		}
		return cfg.pixelTarget(h)
	}, log)
	r.frames = cfg.frames()
	return r
}

// newVulkanRenderer makes the explicit renderer over a Vulkan device, which it opens at the
// first frame with the handle of the first window. A device of type CPU (lavapipe) is
// used only when Vulkan was asked for by name (SPEC §9.4).
func newVulkanRenderer(cfg *Config, log *slog.Logger) renderer {
	getenv := cfg.Getenv
	if getenv == nil {
		getenv = os.Getenv
	}
	opts := explicitOptions(cfg, getenv, log)
	var pipelines vulkan.PipelineCache
	if c := newShaderCache(cfg, getenv, log); c != nil {
		pipelines = c
	}
	return explicit.NewRenderer(func(h gpu.SurfaceHandle) (explicit.Device, error) {
		return vulkan.Open(vulkan.Options{
			Logger: log, LogStartup: getenv(FrameStatsEnv) == "1", Getenv: getenv,
			AllowCPU: cfg.rendererNamed, Surface: h, PipelineCache: pipelines,
		})
	}, opts)
}

// waylandConnector returns the function that connects the Wayland backend.
func (c *Config) waylandConnector() func() (linux.Connection, error) {
	if f := c.connector("wayland"); f != nil {
		return asLinux(f)
	}
	return func() (linux.Connection, error) {
		p, err := wayland.New("", wayland.Options{ShmFill: c.ShmFill})
		if err != nil {
			return nil, err
		}
		return p, nil
	}
}

// x11Connector returns the function that connects the X11 backend.
func (c *Config) x11Connector() func() (linux.Connection, error) {
	if f := c.connector("x11"); f != nil {
		return asLinux(f)
	}
	return func() (linux.Connection, error) {
		if c.ShmFill {
			return nil, errors.New(tagShmFillUnsupported, "the shared-memory mode is for Wayland only")
		}
		p, err := x11.New("", x11.Options{
			PixelWindows: c.pixelWindows, PreferNativeVisual: c.preferNativeX11Visual,
		})
		if err != nil {
			return nil, err
		}
		return p, nil
	}
}

// asLinux turns a connector of the engine into one of linux.Selection.
func asLinux(fn func() (connection, error)) func() (linux.Connection, error) {
	return func() (linux.Connection, error) {
		c, err := fn()
		if err != nil {
			return nil, err
		}
		return c, nil
	}
}

// SystemFontMatcher returns the font matcher of the machine: libfontconfig, so that
// the family names, the user's UI font, and the emoji, CJK and per-language
// preferences follow the fontconfig settings, as Flutter's Linux engine does. It
// returns nil, and logs why, when fontconfig is not there; the text.Collection then
// scans the font directories.
//
// Flutter: no counterpart
func SystemFontMatcher(ctx context.Context, log *slog.Logger) text.Matcher {
	if log == nil {
		log = slog.Default()
	}
	m, err := openFontconfig(ctx)
	if err != nil {
		log.Info("fontconfig is not available; scanning the font directories", "err", err)
		return nil
	}
	return m
}

// fontconfigMatcher is a text.Matcher over libfontconfig.
type fontconfigMatcher struct {
	cfg *fontconfig.Config
}

var _ text.Coverer = (*fontconfigMatcher)(nil)

// openFontconfig loads libfontconfig and the user's configuration. It fails like
// fontconfig.Open: with FontconfigLoadFailed when the library is not there.
func openFontconfig(ctx context.Context) (*fontconfigMatcher, error) {
	cfg, err := fontconfig.Open(ctx)
	if err != nil {
		return nil, err
	}
	return &fontconfigMatcher{cfg: cfg}, nil
}

// Match implements text.Matcher.
func (m *fontconfigMatcher) Match(ctx context.Context, family string, weight int, italic bool, lang string) ([]text.FontFile, error) {
	files, err := m.cfg.Match(ctx, family, weight, italic, lang)
	if err != nil {
		return nil, err
	}
	out := make([]text.FontFile, len(files))
	for i, f := range files {
		out[i] = text.FontFile(f)
	}
	return out, nil
}

// Aliases implements text.Aliaser.
func (m *fontconfigMatcher) Aliases(ctx context.Context, family string) ([]string, error) {
	return m.cfg.Aliases(ctx, family)
}

// Covers implements text.Coverer from the character sets that fontconfig keeps for the fonts it listed.
func (m *fontconfigMatcher) Covers(_ context.Context, f text.FontFile, r rune) (has, known bool) {
	return m.cfg.Covers(f.Path, f.Index, r)
}

// Families implements text.Lister.
func (m *fontconfigMatcher) Families(ctx context.Context) ([]string, error) {
	return m.cfg.Families(ctx)
}

// Close releases the configuration. The matcher must not be used after.
func (m *fontconfigMatcher) Close() { m.cfg.Close() }

// newGLESRenderer makes the OpenGL ES renderer of Linux, over EGL.
func newGLESRenderer(cfg *Config, log *slog.Logger) renderer {
	r := newGLRenderer("gles", gles.NewRenderer, true, cfg, log).(*glesRenderer)
	r.rejectSoftware = !cfg.rendererNamed
	return r
}

// The tags of the errors that this file makes (rm4n0s/errors, R5).
const (
	tagShmFillUnsupported = "ShmFillUnsupported"
)

// defaultShaderCacheDir is the directory of the shader cache when Config names none: $XDG_CACHE_HOME or
// ~/.cache, then glutter/shaders (SPEC §9.7).
func defaultShaderCacheDir(getenv func(string) string) string { return shadercache.Dir(getenv) }

// SystemFontMapper returns what maps the system font files into memory for the text.Collection, so that
// the tables of their faces are not copies in the Go heap (step 73.6): mmap.
//
// Flutter: no counterpart
func SystemFontMapper() text.FileMapper { return filemap.Mapper{} }

// processPaths is the folders service of the app on the Linux desktop: XDG and user-dirs.dirs, as path_provider_linux has them
// (step 80.1).
func processPaths(appID string) platform.Paths { return xdgpaths.New(appID, xdgpaths.Env{}) }

// processPrefs is the settings store of the app on the Linux desktop: shared_preferences.json in its support folder (step 80.2).
func processPrefs(appID string) platform.Prefs {
	return prefsfile.New(processPaths(appID), prefsfile.FS{})
}

// processSecrets is the secret store of the Linux desktop: the Secret Service on the session bus (step 81.1).
func processSecrets() platform.Secrets { return secretservice.New() }

// processVideo is the video player of the Linux desktop: GStreamer, loaded by the first video (step 84.2, SPEC §34.3).
func processVideo() platform.Video { return gst.New() }

// processHTTP is the HTTP client of the Linux desktop: Go's net/http (step 83.2).
func processHTTP() platform.HTTP { return netget.New(nil) }

// PageFonts returns nil: only a page gives the program its fonts (step 83.2); the native programs embed them.
//
// Flutter: no counterpart
func PageFonts() []platform.FontFile { return nil }

// FetchPageFont fails with PageFontUnavailable: only a page has font files to fetch (step 83.2).
//
// Flutter: no counterpart
func FetchPageFont(_ context.Context, family string) ([]byte, error) {
	return nil, errors.New(platform.TagPageFontUnavailable, "only a page has font files to fetch", "family", family)
}
