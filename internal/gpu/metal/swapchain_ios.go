//go:build ios

package metal

import "github.com/ebitengine/purego/objc"

// followSuperlayer does nothing on iOS: a CALayer of iOS has no autoresizing mask (setAutoresizingMask: is AppKit's;
// a real iPhone raises NSInvalidArgumentException at it, where the Simulator answers it; step 64.1). The layer takes
// the view's bounds in Configure instead.
func followSuperlayer(objc.ID) {}
