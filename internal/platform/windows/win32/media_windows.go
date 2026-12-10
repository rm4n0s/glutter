//go:build windows

package win32

import "unsafe"

// The bindings of Media Foundation (mfplat.dll) and of the memory stream of shlwapi.dll that the video player needs (step 84.5,
// SPEC §34.3). The media engine itself is a COM object (CLSIDMFMediaEngineClassFactory) whose methods are called through
// Object.Call. Each function is for a caller that tells the failures itself, as CoCreateInstanceHR: the result is the HRESULT as
// it came, and EFail when the library or the function cannot be loaded (an N edition of Windows without its Media Feature Pack
// has no mfplat.dll).
var (
	mfplat  = &dllTable{name: "mfplat.dll"}
	shlwapi = &dllTable{name: "shlwapi.dll"}
)

// MFStartup starts Media Foundation for the process (MF_VERSION, MFSTARTUP_FULL). The video player calls it once and never
// calls MFShutdown, which waits for the pending work of every media engine (mfvideo's startMediaFoundation says why).
//
// Flutter: no counterpart
func MFStartup() HRESULT {
	r, _, err := mfplat.call("MFStartup", MFVersion, MFStartupFull)
	if err != nil {
		return EFail
	}
	return FromResult(r)
}

// MFCreateAttributes makes an empty attribute store (IMFAttributes) with room for size items. The object is a new reference to
// release.
//
// Flutter: no counterpart
func MFCreateAttributes(size uint32) (Object, HRESULT) {
	var out uintptr
	r, _, err := mfplat.call("MFCreateAttributes", uintptr(unsafe.Pointer(&out)), uintptr(size))
	if err != nil {
		return Object{}, EFail
	}
	return Object{ptr: out}, FromResult(r)
}

// MFCreateByteStreamOnStream makes a Media Foundation byte stream (IMFByteStream) that reads an IStream. The object is a new
// reference to release.
//
// Flutter: no counterpart
func MFCreateByteStreamOnStream(stream Object) (Object, HRESULT) {
	var out uintptr
	r, _, err := mfplat.call("MFCreateMFByteStreamOnStream", stream.Ptr(), uintptr(unsafe.Pointer(&out)))
	if err != nil {
		return Object{}, EFail
	}
	return Object{ptr: out}, FromResult(r)
}

// SHCreateMemStream makes a stream (IStream) in memory with a copy of the bytes. The object is a new reference to release; the
// result is EOutOfMemory when Windows has no memory for the copy.
//
// Flutter: no counterpart
func SHCreateMemStream(data []byte) (Object, HRESULT) {
	var p *byte
	if len(data) > 0 {
		p = &data[0]
	}
	r, _, err := shlwapi.call("SHCreateMemStream", uintptr(unsafe.Pointer(p)), uintptr(len(data)))
	if err != nil {
		return Object{}, EFail
	}
	if r == 0 {
		return Object{}, EOutOfMemory
	}
	return Object{ptr: r}, SOK
}

// CoInitializeExHR is CoInitializeEx for a caller that tells the failures itself: the result is the HRESULT as it came (S_FALSE
// when the thread was in the apartment already; EFail when ole32.dll cannot be loaded). A result that did not fail is matched by
// CoUninitialize.
//
// Flutter: no counterpart
func CoInitializeExHR(flags uint32) HRESULT {
	r, _, err := ole32.call("CoInitializeEx", 0, uintptr(flags))
	if err != nil {
		return EFail
	}
	return FromResult(r)
}
