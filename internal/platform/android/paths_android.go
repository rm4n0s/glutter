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

// NewSecrets returns the secret store of the app: values encrypted with a key of the Android Keystore in its SharedPreferences
// glutter_secure_storage, which the Java side of this process keeps (step 81.2).
//
// Flutter: no counterpart (flutter_secure_storage_android FlutterSecureStoragePlugin)
func NewSecrets() *Secrets { return &Secrets{b: process, h: nativeHost{}} }

// NewVideo returns the video player of the app: a MediaPlayer for each video, into an ImageReader whose images become frames, which
// the Java side of this process keeps (step 84.4).
//
// Flutter: no counterpart (video_player_android AndroidVideoPlayer)
func NewVideo() *Video { return &Video{b: process, h: nativeHost{}} }
