// Package corevideo is the part of Core Video that the video player and the Metal renderer of macOS and iOS share (step
// 88.1, SPEC §34.3): the CVPixelBuffer of a frame that AVFoundation decoded, its size and its pixels, and
// CVMetalTextureCache, which makes a Metal texture of a buffer without a copy.
//
// # Reference counting
//
// A PixelBuffer and a Texture are Core Foundation objects and follow the Create rule of package cf: the functions that
// return one that the caller owns say so, and the owner gives it back with Release, from any goroutine.
//
// The package has files for darwin only; this file keeps it listed on every OS.
//
// Flutter: no counterpart.
package corevideo
