package engine

import "github.com/rm4n0s/glutter/internal/platform"

// Audio implements platform.AudioHost: the audio service of the platform, or nil when it has none (SPEC §28.3).
func (h *handler) Audio() platform.Audio {
	svc := h.conn.Services()
	if svc == nil {
		return nil
	}
	return svc.Audio()
}

// Sensors implements platform.SensorsHost: the motion sensors service of the platform, or nil when it has none (SPEC §28.4).
func (h *handler) Sensors() platform.Sensors {
	svc := h.conn.Services()
	if svc == nil {
		return nil
	}
	return svc.Sensors()
}

// AddReleaseHook implements platform.AudioHost and platform.SensorsHost: fn runs when the app ends, so that the audio devices that the app left open are
// closed before the process leaves. It is called on the UI thread.
func (h *handler) AddReleaseHook(fn func()) { h.releaseHooks = append(h.releaseHooks, fn) }

// runReleaseHooks runs the functions of AddReleaseHook once.
func (h *handler) runReleaseHooks() {
	hooks := h.releaseHooks
	h.releaseHooks = nil
	for _, fn := range hooks {
		fn()
	}
}

// Paths implements platform.PathsHost: the folders of the app, named after its application ID (step 80.1).
func (h *handler) Paths() platform.Paths { return processPaths(h.appID) }

// PathsFor returns the folders service of the platform the program runs on, for an app with the application ID (RunAppOpts.AppID),
// for code that has no binding (pathprovider.ForApp). It needs no window: on Android it needs only the Java side of the process.
//
// Flutter: no counterpart
func PathsFor(appID string) platform.Paths { return processPaths(appID) }

// Prefs implements platform.PrefsHost: the settings store of the app, named after its application ID (step 80.2).
func (h *handler) Prefs() platform.Prefs { return processPrefs(h.appID) }

// PrefsFor returns the settings store of the platform the program runs on, for an app with the application ID, for code that has no
// binding (prefs.AsyncForApp).
//
// Flutter: no counterpart
func PrefsFor(appID string) platform.Prefs { return processPrefs(appID) }

// HTTP implements platform.HTTPHost: the HTTP client of the platform, which the images and the SVG pictures of the network
// request with when the app gives none (step 83.2).
func (h *handler) HTTP() platform.HTTP { return processHTTP() }

// Secrets implements platform.SecretsHost: the secret store of the platform (step 81.1).
func (h *handler) Secrets() platform.Secrets { return processSecrets() }

// SecretsFor returns the secret store of the platform the program runs on, for code that has no binding (securestorage.ForApp).
//
// Flutter: no counterpart
func SecretsFor() platform.Secrets { return processSecrets() }
