package win32

// The constants of Media Foundation's media engine and of the Windows Imaging Component that the video player uses (step 84.5,
// SPEC §34.3): the class and interface IDs, the positions of the methods in the vtables, the events, the errors and the flags.
// The layout test checks the indexes and the numbers against the mingw-w64 headers; the IDs are copied from them, and the live
// tests under Wine prove them (a wrong ID makes CoCreateInstance or QueryInterface fail).

// The class, interface and attribute IDs.
var (
	// CLSIDMFMediaEngineClassFactory is the class ID of the media engine's class factory.
	//
	// Flutter: no counterpart
	CLSIDMFMediaEngineClassFactory = MustParseGUID("{B44392DA-499B-446B-A4CB-005FEAD0E6D5}")
	// IIDMFMediaEngineClassFactory is the interface ID of IMFMediaEngineClassFactory.
	//
	// Flutter: no counterpart
	IIDMFMediaEngineClassFactory = MustParseGUID("{4D645ACE-26AA-4688-9BE1-DF3516990B93}")
	// IIDMFMediaEngineEx is the interface ID of IMFMediaEngineEx.
	//
	// Flutter: no counterpart
	IIDMFMediaEngineEx = MustParseGUID("{83015EAD-B1E6-40D0-A98A-37145FFE1AD1}")
	// IIDMFMediaEngineNotify is the interface ID of IMFMediaEngineNotify, which Go implements.
	//
	// Flutter: no counterpart
	IIDMFMediaEngineNotify = MustParseGUID("{FEE7C112-E776-42B5-9BBF-0048524E2BD5}")
	// MFMediaEngineCallback is the attribute MF_MEDIA_ENGINE_CALLBACK: the IMFMediaEngineNotify of the engine.
	//
	// Flutter: no counterpart
	MFMediaEngineCallback = MustParseGUID("{C60381B8-83A4-41F8-A3D0-DE05076849A9}")
	// MFMediaEngineVideoOutputFormat is the attribute MF_MEDIA_ENGINE_VIDEO_OUTPUT_FORMAT: the DXGI format of the frames, which
	// with no window and no DXGI manager puts the engine in frame-server mode.
	//
	// Flutter: no counterpart
	MFMediaEngineVideoOutputFormat = MustParseGUID("{5066893C-8CF9-42BC-8B8A-472212E52726}")
	// CLSIDWICImagingFactory is the class ID of the imaging factory of the Windows Imaging Component.
	//
	// Flutter: no counterpart
	CLSIDWICImagingFactory = MustParseGUID("{CACAF262-9370-4615-A13B-9F5539DA4C0A}")
	// IIDWICImagingFactory is the interface ID of IWICImagingFactory.
	//
	// Flutter: no counterpart
	IIDWICImagingFactory = MustParseGUID("{EC5EC8A9-C395-4314-9C77-54D7A935FF70}")
	// GUIDWICPixelFormat32bppBGRA is the pixel format of 32-bit BGRA pixels, not premultiplied.
	//
	// Flutter: no counterpart
	GUIDWICPixelFormat32bppBGRA = MustParseGUID("{6FDDC324-4E03-4BFE-B185-3D77768DC90F}")
)

// The positions of the methods in the vtables.
const (
	// IMFAttributesSetUINT32 is the index of IMFAttributes::SetUINT32.
	//
	// Flutter: no counterpart
	IMFAttributesSetUINT32 = 21
	// IMFAttributesSetUnknown is the index of IMFAttributes::SetUnknown.
	//
	// Flutter: no counterpart
	IMFAttributesSetUnknown = 27

	// IMFMediaEngineClassFactoryCreateInstance is the index of IMFMediaEngineClassFactory::CreateInstance.
	//
	// Flutter: no counterpart
	IMFMediaEngineClassFactoryCreateInstance = 3

	// IMFMediaEngineGetError is the index of IMFMediaEngine::GetError.
	//
	// Flutter: no counterpart
	IMFMediaEngineGetError = 3
	// IMFMediaEngineSetSource is the index of IMFMediaEngine::SetSource.
	//
	// Flutter: no counterpart
	IMFMediaEngineSetSource = 6
	// IMFMediaEngineGetBuffered is the index of IMFMediaEngine::GetBuffered.
	//
	// Flutter: no counterpart
	IMFMediaEngineGetBuffered = 11
	// IMFMediaEngineSetCurrentTime is the index of IMFMediaEngine::SetCurrentTime, which takes a double.
	//
	// Flutter: no counterpart
	IMFMediaEngineSetCurrentTime = 17
	// IMFMediaEngineSetPlaybackRate is the index of IMFMediaEngine::SetPlaybackRate, which takes a double.
	//
	// Flutter: no counterpart
	IMFMediaEngineSetPlaybackRate = 24
	// IMFMediaEngineGetSeekable is the index of IMFMediaEngine::GetSeekable.
	//
	// Flutter: no counterpart
	IMFMediaEngineGetSeekable = 26
	// IMFMediaEngineSetLoop is the index of IMFMediaEngine::SetLoop.
	//
	// Flutter: no counterpart
	IMFMediaEngineSetLoop = 31
	// IMFMediaEnginePlay is the index of IMFMediaEngine::Play.
	//
	// Flutter: no counterpart
	IMFMediaEnginePlay = 32
	// IMFMediaEnginePause is the index of IMFMediaEngine::Pause.
	//
	// Flutter: no counterpart
	IMFMediaEnginePause = 33
	// IMFMediaEngineSetVolume is the index of IMFMediaEngine::SetVolume, which takes a double.
	//
	// Flutter: no counterpart
	IMFMediaEngineSetVolume = 37
	// IMFMediaEngineGetNativeVideoSize is the index of IMFMediaEngine::GetNativeVideoSize.
	//
	// Flutter: no counterpart
	IMFMediaEngineGetNativeVideoSize = 40
	// IMFMediaEngineShutdown is the index of IMFMediaEngine::Shutdown.
	//
	// Flutter: no counterpart
	IMFMediaEngineShutdown = 42
	// IMFMediaEngineTransferVideoFrame is the index of IMFMediaEngine::TransferVideoFrame.
	//
	// Flutter: no counterpart
	IMFMediaEngineTransferVideoFrame = 43
	// IMFMediaEngineOnVideoStreamTick is the index of IMFMediaEngine::OnVideoStreamTick.
	//
	// Flutter: no counterpart
	IMFMediaEngineOnVideoStreamTick = 44
	// IMFMediaEngineExSetSourceFromByteStream is the index of IMFMediaEngineEx::SetSourceFromByteStream.
	//
	// Flutter: no counterpart
	IMFMediaEngineExSetSourceFromByteStream = 45

	// IMFMediaTimeRangeGetLength is the index of IMFMediaTimeRange::GetLength.
	//
	// Flutter: no counterpart
	IMFMediaTimeRangeGetLength = 3
	// IMFMediaTimeRangeGetStart is the index of IMFMediaTimeRange::GetStart.
	//
	// Flutter: no counterpart
	IMFMediaTimeRangeGetStart = 4
	// IMFMediaTimeRangeGetEnd is the index of IMFMediaTimeRange::GetEnd.
	//
	// Flutter: no counterpart
	IMFMediaTimeRangeGetEnd = 5

	// IMFMediaErrorGetErrorCode is the index of IMFMediaError::GetErrorCode.
	//
	// Flutter: no counterpart
	IMFMediaErrorGetErrorCode = 3
	// IMFMediaErrorGetExtendedErrorCode is the index of IMFMediaError::GetExtendedErrorCode.
	//
	// Flutter: no counterpart
	IMFMediaErrorGetExtendedErrorCode = 4

	// IWICImagingFactoryCreateBitmap is the index of IWICImagingFactory::CreateBitmap.
	//
	// Flutter: no counterpart
	IWICImagingFactoryCreateBitmap = 17
	// IWICBitmapLock is the index of IWICBitmap::Lock.
	//
	// Flutter: no counterpart
	IWICBitmapLock = 8
	// IWICBitmapLockGetStride is the index of IWICBitmapLock::GetStride.
	//
	// Flutter: no counterpart
	IWICBitmapLockGetStride = 4
	// IWICBitmapLockGetDataPointer is the index of IWICBitmapLock::GetDataPointer.
	//
	// Flutter: no counterpart
	IWICBitmapLockGetDataPointer = 5
)

// The events of IMFMediaEngineNotify::EventNotify (MF_MEDIA_ENGINE_EVENT) that the player reads.
const (
	// MFMediaEngineEventProgress is MF_MEDIA_ENGINE_EVENT_PROGRESS: more of the source was loaded.
	//
	// Flutter: no counterpart
	MFMediaEngineEventProgress = 2
	// MFMediaEngineEventError is MF_MEDIA_ENGINE_EVENT_ERROR: param1 is the MF_MEDIA_ENGINE_ERR, param2 the HRESULT.
	//
	// Flutter: no counterpart
	MFMediaEngineEventError = 5
	// MFMediaEngineEventLoadedMetadata is MF_MEDIA_ENGINE_EVENT_LOADEDMETADATA: the size and the length are known.
	//
	// Flutter: no counterpart
	MFMediaEngineEventLoadedMetadata = 10
	// MFMediaEngineEventSeeked is MF_MEDIA_ENGINE_EVENT_SEEKED: a seek is done.
	//
	// Flutter: no counterpart
	MFMediaEngineEventSeeked = 17
	// MFMediaEngineEventEnded is MF_MEDIA_ENGINE_EVENT_ENDED: the playback reached the end and does not loop.
	//
	// Flutter: no counterpart
	MFMediaEngineEventEnded = 19
	// MFMediaEngineEventFormatChange is MF_MEDIA_ENGINE_EVENT_FORMATCHANGE: the size of the frames may have changed.
	//
	// Flutter: no counterpart
	MFMediaEngineEventFormatChange = 1000
	// MFMediaEngineEventDownloadComplete is MF_MEDIA_ENGINE_EVENT_DOWNLOADCOMPLETE: the whole source was loaded.
	//
	// Flutter: no counterpart
	MFMediaEngineEventDownloadComplete = 1004
	// MFMediaEngineEventBufferingStarted is MF_MEDIA_ENGINE_EVENT_BUFFERINGSTARTED: the playback waits for data.
	//
	// Flutter: no counterpart
	MFMediaEngineEventBufferingStarted = 1005
	// MFMediaEngineEventBufferingEnded is MF_MEDIA_ENGINE_EVENT_BUFFERINGENDED: it has enough again.
	//
	// Flutter: no counterpart
	MFMediaEngineEventBufferingEnded = 1006
)

// The codes of MF_MEDIA_ENGINE_ERR, in the event of an error.
const (
	// MFMediaEngineErrAborted is MF_MEDIA_ENGINE_ERR_ABORTED.
	//
	// Flutter: no counterpart
	MFMediaEngineErrAborted = 1
	// MFMediaEngineErrNetwork is MF_MEDIA_ENGINE_ERR_NETWORK.
	//
	// Flutter: no counterpart
	MFMediaEngineErrNetwork = 2
	// MFMediaEngineErrDecode is MF_MEDIA_ENGINE_ERR_DECODE.
	//
	// Flutter: no counterpart
	MFMediaEngineErrDecode = 3
	// MFMediaEngineErrSrcNotSupported is MF_MEDIA_ENGINE_ERR_SRC_NOT_SUPPORTED.
	//
	// Flutter: no counterpart
	MFMediaEngineErrSrcNotSupported = 4
	// MFMediaEngineErrEncrypted is MF_MEDIA_ENGINE_ERR_ENCRYPTED.
	//
	// Flutter: no counterpart
	MFMediaEngineErrEncrypted = 5
)

// The numbers of Media Foundation and of the imaging component.
const (
	// MFVersion is MF_VERSION, the version that MFStartup is given.
	//
	// Flutter: no counterpart
	MFVersion = 0x20070
	// MFStartupFull is MFSTARTUP_FULL.
	//
	// Flutter: no counterpart
	MFStartupFull = 0
	// DXGIFormatB8G8R8A8Unorm is DXGI_FORMAT_B8G8R8A8_UNORM, the format of the frames of the engine.
	//
	// Flutter: no counterpart
	DXGIFormatB8G8R8A8Unorm = 87
	// WICBitmapCacheOnLoad is WICBitmapCacheOnLoad: the bitmap keeps its own pixels.
	//
	// Flutter: no counterpart
	WICBitmapCacheOnLoad = 2
	// WICBitmapLockRead is WICBitmapLockRead.
	//
	// Flutter: no counterpart
	WICBitmapLockRead = 1
)
