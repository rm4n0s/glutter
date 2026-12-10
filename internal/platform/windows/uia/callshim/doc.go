// Package callshim calls a function of the Windows calling convention with floating-point arguments (SPEC §25.2):
// syscall.SyscallN passes integers only, and a COM method that takes a double
// (IRawElementProviderFragmentRoot::ElementProviderFromPoint, IRangeValueProvider::SetValue, and the client's SetValue and
// SetScrollPercent) gets it in a floating register. The shim is a function in Go assembly that SyscallN calls with the bits
// of the doubles; it moves them into the registers and calls the method. Besides the tests of UI Automation, the video
// player of Windows (mfvideo, step 84.5) calls the media engine's SetCurrentTime, SetVolume and SetPlaybackRate with it.
//
// Flutter: no counterpart
package callshim
