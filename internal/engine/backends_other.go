//go:build !linux && !js && !windows && !darwin

package engine

import (
	"context"
	"github.com/rm4n0s/glutter/internal/gpu/shadercache"
	"log/slog"
	"time"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/glutter/internal/netget"
	"github.com/rm4n0s/glutter/internal/platform"
	"github.com/rm4n0s/glutter/internal/text"
)

// This file is what Run uses on an operating system that has no backend yet: no platform backend yet, so Run fails.

// connectDisplay fails: this build has no platform backend.
func connectDisplay(*Config, func(string) string, *slog.Logger) (connection, error) {
	return nil, errors.New(tagBackendUnavailable, "this build has no platform backend for this operating system")
}

// screenshotPath is the file of the self-capture: the value of GLUTTER_SCREENSHOT.
func screenshotPath(value string, _ func(string) string) string { return value }

// processStart says it does not know when the process started.
func processStart() (time.Time, bool) { return time.Time{}, false }

// rendererCandidates is empty: Run fails before it needs a renderer.
func rendererCandidates() []rendererCandidate { return nil }

// SystemFontMatcher returns nil: the text.Collection scans the font directories.
//
// Flutter: no counterpart
func SystemFontMatcher(context.Context, *slog.Logger) text.Matcher { return nil }

// The tags of the errors that this file makes (rm4n0s/errors, R5).
const (
	tagBackendUnavailable = "BackendUnavailable"
)

// defaultShaderCacheDir is the directory of the shader cache when Config names none: the environment's
// (SPEC §9.7).
func defaultShaderCacheDir(getenv func(string) string) string { return shadercache.Dir(getenv) }

// SystemFontMapper returns nil: the text.Collection reads the system font files (step 73.6 maps them on
// Linux and Android).
//
// Flutter: no counterpart
func SystemFontMapper() text.FileMapper { return nil }

// processPaths is the folders service of a system that Glutter has no platform for: none.
func processPaths(string) platform.Paths { return platform.UnavailablePaths{Name: "other"} }

// processPrefs is the settings store of a system that Glutter has no platform for: none.
func processPrefs(string) platform.Prefs { return platform.UnavailablePrefs{Name: "other"} }

// processSecrets is the secret store of a system that Glutter has no platform for: none.
func processSecrets() platform.Secrets { return platform.UnavailableSecrets{Name: "other"} }

// processVideo is the video player of the platform (step 84.1, SPEC §34): none yet; a later step of M84 adds it.
func processVideo() platform.Video { return platform.UnavailableVideo{Name: "other"} }

// processHTTP is the HTTP client of a system that Glutter has no platform for: Go's net/http (step 83.2).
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
