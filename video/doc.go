// Package video plays videos (step 84.1, SPEC §34): Flutter's video_player package. A VideoPlayerController opens a
// video (an asset, a URL or a file) with the platform's own player, which decodes it and plays its sound, and tells its
// state as a VideoPlayerValue; a VideoPlayer widget shows its frames, which every renderer draws as a texture layer.
// VideoProgressIndicator, VideoScrubber and ClosedCaption are the widgets around it, and SubRipCaptionFile and
// WebVTTCaptionFile read captions. Which codecs play depends on the platform (SPEC §34). Under gluttertest the player
// is the tester's (Tester.Video), whose frames are pictures made from numbers.
//
// The doc comments end with "// video_player: <file> <Name>", the source in Flutter's video_player package.
package video
