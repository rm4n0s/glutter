package platform

import "image"

// ScreenshotPoster is implemented by a Platform that cannot write files, so that the
// self-capture of the engine (GLUTTER_SCREENSHOT) hands the frame over to it instead: the web
// encodes it as a PNG with the browser and posts it to the server that serves the page (SPEC
// §23.8), so that a web build does not link Go's PNG encoder (step 83.2).
//
// Flutter: no counterpart
type ScreenshotPoster interface {
	// PostScreenshot sends the frame as a PNG to where the host collects it. It returns at
	// once; done is called later, on the UI thread, with the error if the PNG did not arrive.
	PostScreenshot(img *image.RGBA, done func(err error))
}

// ExitController is implemented by a Platform whose app cannot end itself: a web page cannot
// close itself, so the engine does nothing when the app asks to exit (SPEC §23.3).
//
// Flutter: no counterpart
type ExitController interface {
	// CanExit says whether the app may end Run when it asks to exit.
	CanExit() bool
}

// ScriptWaiter is implemented by a Platform that runs a script of synthetic events (GLUTTER_DEV_EVENTS in
// debug builds), so that the self-capture of the engine waits for the script to end before it takes the
// frame: a capture that only counted time took the frame before the script's keys had come when the machine
// was busy.
//
// Flutter: no counterpart
type ScriptWaiter interface {
	// ScriptPending says that a script was given and has not run its last step yet.
	ScriptPending() bool
}
