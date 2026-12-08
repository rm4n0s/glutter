package android

// NewPaths returns the folders service of the app: the folders of its Context, which the Java side of this process gives.
//
// path_provider: path_provider_android/lib/src/path_provider_android_real.dart PathProviderAndroid
func NewPaths() *Paths { return &Paths{b: process, h: nativeHost{}} }
