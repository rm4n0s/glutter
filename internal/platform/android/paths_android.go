package android

// NewPaths returns the folders service of the app: the folders of its Context, which the Java side of this process gives.
//
// path_provider: path_provider_android/lib/src/path_provider_android_real.dart PathProviderAndroid
func NewPaths() *Paths { return &Paths{b: process, h: nativeHost{}} }

// NewPrefs returns the settings store of the app: its SharedPreferences FlutterSharedPreferences, which the Java side of this process
// reads and writes.
//
// shared_preferences: shared_preferences_android/lib/src/shared_preferences_android.dart SharedPreferencesAndroid
func NewPrefs() *Prefs { return &Prefs{b: process, h: nativeHost{}} }
