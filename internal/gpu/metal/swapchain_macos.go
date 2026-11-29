//go:build darwin && !ios

package metal

import "github.com/ebitengine/purego/objc"

// The autoresizing mask of a layer that follows the size of its superlayer (kCALayerWidthSizable and
// kCALayerHeightSizable).
const layerSizable uint64 = 2 | 16

// followSuperlayer has the swap chain's layer follow the size of the view's layer with AppKit's autoresizing mask, so
// that it keeps up with the window's frame in the transaction of a live resize, between two Configures.
func followSuperlayer(layer objc.ID) { call(layer, "setAutoresizingMask:", layerSizable) }
