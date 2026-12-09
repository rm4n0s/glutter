//go:build linux && !android

package gst

import (
	"unsafe"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/glutter/internal/platform/linux/dl"
)

// LibraryEnv names the environment variable that overrides the path of libgstreamer-1.0, for setups such as NixOS (SPEC §8.1).
const LibraryEnv = "GLUTTER_GSTREAMER_LIBRARY"

// Constants from GStreamer's headers (gst/gstelement.h, gstmessage.h, gstevent.h, gstformat.h, gstclock.h, gstbuffer.h,
// gsterror.h) and from playbin's GstPlayFlags.
const (
	stateNull    = 1 // GST_STATE_NULL
	statePaused  = 3 // GST_STATE_PAUSED
	statePlaying = 4 // GST_STATE_PLAYING

	formatTime = 3 // GST_FORMAT_TIME

	seekFlagFlush    = 1 << 0 // GST_SEEK_FLAG_FLUSH
	seekFlagAccurate = 1 << 1 // GST_SEEK_FLAG_ACCURATE
	seekTypeNone     = 0      // GST_SEEK_TYPE_NONE
	seekTypeSet      = 1      // GST_SEEK_TYPE_SET

	mapRead = 1 << 0 // GST_MAP_READ

	clockTimeNone = ^uint64(0) // GST_CLOCK_TIME_NONE

	messageEOS       = 1 << 0  // GST_MESSAGE_EOS
	messageError     = 1 << 1  // GST_MESSAGE_ERROR
	messageTag       = 1 << 4  // GST_MESSAGE_TAG
	messageBuffering = 1 << 5  // GST_MESSAGE_BUFFERING
	messageClockLost = 1 << 10 // GST_MESSAGE_CLOCK_LOST
	messageElement   = 1 << 15 // GST_MESSAGE_ELEMENT
	messageAsyncDone = 1 << 21 // GST_MESSAGE_ASYNC_DONE

	// streamErrorCodecNotFound is GST_STREAM_ERROR_CODEC_NOT_FOUND: no decoder for a stream (the domain GST_STREAM_ERROR).
	streamErrorCodecNotFound = 6

	// playFlags is GST_PLAY_FLAG_VIDEO | AUDIO | SOFT_VOLUME | DEINTERLACE | SOFT_COLORBALANCE: playbin's default without the
	// subtitles of the stream, which package video shows itself.
	playFlags = 0x1 | 0x2 | 0x10 | 0x200 | 0x400
)

// The fundamental types of GObject (gobject/gtype.h: G_TYPE_MAKE_FUNDAMENTAL(n) is n << 2).
const (
	gTypeBoolean = 5 << 2
	gTypeDouble  = 15 << 2
	gTypeString  = 16 << 2
)

// The offsets of the fields of GStreamer's structures that are read without a function: the type and the source of a GstMessage
// and the presentation time of a GstBuffer, after their GstMiniObject of 64 bytes (gst/gstminiobject.h, gstmessage.h,
// gstbuffer.h; the layout test checks them against the library).
const (
	messageTypeOffset = 64
	messageSrcOffset  = 80
	bufferPTSOffset   = 72
)

// gValue mirrors GValue (gobject/gvalue.h): the type and two words of data.
type gValue struct {
	gType uintptr
	data  [2]uint64
}

// gError mirrors GError (glib/gerror.h).
type gError struct {
	domain  uint32
	code    int32
	message uintptr
}

// mapInfo mirrors GstMapInfo (gst/gstmemory.h).
type mapInfo struct {
	memory   uintptr
	flags    int32
	_        [4]byte
	data     uintptr
	size     uintptr
	maxsize  uintptr
	userData [4]uintptr
	_        [4]uintptr
}

// library holds the bound functions of GStreamer, its app library, its plugins-base utilities, GObject and GLib. Objects are
// uintptr; out-parameters and GValues are Go memory passed as unsafe.Pointer for the length of a call; strings that go in are C
// strings (dl.CString).
type library struct {
	initCheck            func(argc, argv, err unsafe.Pointer) int32
	elementFactoryMake   func(factory, name uintptr) uintptr
	elementFactoryFind   func(name uintptr) uintptr
	objectUnref          func(o uintptr)
	elementSetState      func(e uintptr, state int32) int32
	elementGetBus        func(e uintptr) uintptr
	elementQueryPosition func(e uintptr, format int32, cur unsafe.Pointer) int32
	elementQueryDuration func(e uintptr, format int32, dur unsafe.Pointer) int32
	elementSeek          func(e uintptr, rate float64, format, flags, startType int32, start int64, stopType int32, stop int64) int32
	elementGetStaticPad  func(e, name uintptr) uintptr
	padGetCurrentCaps    func(pad uintptr) uintptr
	elementGetType       func() uintptr
	busTimedPop          func(bus uintptr, timeout uint64) uintptr
	miniObjectUnref      func(o uintptr)
	messageParseError    func(msg uintptr, gerr, debug unsafe.Pointer)
	messageParseBuffer   func(msg uintptr, percent unsafe.Pointer)
	messageParseTag      func(msg uintptr, tags unsafe.Pointer)
	messageTypeGetName   func(t uint32) uintptr
	messageNewEOS        func(src uintptr) uintptr
	tagListGetString     func(list, tag uintptr, value unsafe.Pointer) int32
	capsFromString       func(s uintptr) uintptr
	capsGetStructure     func(caps uintptr, index uint32) uintptr
	structureGetInt      func(s, field uintptr, value unsafe.Pointer) int32
	structureNewEmpty    func(name uintptr) uintptr
	structureSetValue    func(s, field uintptr, value unsafe.Pointer)
	structureFree        func(s uintptr)
	structureGetType     func() uintptr
	sampleGetBuffer      func(sample uintptr) uintptr
	sampleGetCaps        func(sample uintptr) uintptr
	sampleGetSegment     func(sample uintptr) uintptr
	segmentToStreamTime  func(segment uintptr, format int32, position uint64) uint64
	bufferNew            func() uintptr
	bufferMap            func(buf uintptr, info unsafe.Pointer, flags int32) int32
	bufferUnmap          func(buf uintptr, info unsafe.Pointer)
	streamErrorQuark     func() uint32

	appSinkSetCaps        func(sink, caps uintptr)
	appSinkSetMaxBuffers  func(sink uintptr, max uint32)
	appSinkSetDrop        func(sink uintptr, drop int32)
	appSinkTryPullSample  func(sink uintptr, timeout uint64) uintptr
	appSinkTryPullPreroll func(sink uintptr, timeout uint64) uintptr
	appSinkIsEOS          func(sink uintptr) int32

	isMissingPluginMessage          func(msg uintptr) int32
	missingPluginMessageDescription func(msg uintptr) uintptr

	valueInit               func(v unsafe.Pointer, gtype uintptr) uintptr
	valueSetString          func(v unsafe.Pointer, s uintptr)
	valueSetObject          func(v unsafe.Pointer, o uintptr)
	valueSetDouble          func(v unsafe.Pointer, d float64)
	valueSetBoolean         func(v unsafe.Pointer, b int32)
	valueSetFlags           func(v unsafe.Pointer, f uint32)
	valueSetBoxed           func(v unsafe.Pointer, p uintptr)
	valueUnset              func(v unsafe.Pointer)
	objectSetProperty       func(o, name uintptr, v unsafe.Pointer)
	objectClassFindProperty func(class, name uintptr) uintptr
	signalConnectData       func(instance, signal, handler, data, destroy uintptr, flags int32) uint64
	typeFromName            func(name uintptr) uintptr

	free      func(p uintptr)
	errorFree func(e uintptr)
}

// loadLibrary opens the libraries and binds the functions, and initializes GStreamer. It fails with VideoUnsupported, with the
// packages to install, when a library cannot be loaded or lacks a function, or when GStreamer does not initialize.
func loadLibrary() (*library, error) {
	gst, err := dl.OpenOverride(LibraryEnv, "libgstreamer-1.0.so.0", "libgstreamer-1.0.so")
	if err != nil {
		return nil, errors.New(tagVideoUnsupported, "GStreamer is not installed", "platform", platformName, "codec", "",
			"install", installGStreamer, "library", "libgstreamer-1.0.so.0", "dlerror", dlerror(err))
	}
	libs := map[string]*dl.Lib{"gst": gst}
	for _, l := range []struct{ key, name string }{
		{"app", "libgstapp-1.0.so.0"}, {"pbutils", "libgstpbutils-1.0.so.0"},
		{"gobject", "libgobject-2.0.so.0"}, {"glib", "libglib-2.0.so.0"},
	} {
		lib, err := dl.Open(l.name)
		if err != nil {
			return nil, errors.New(tagVideoUnsupported, "a library of GStreamer is not installed", "platform", platformName,
				"codec", "", "install", installGStreamer, "library", l.name, "dlerror", dlerror(err))
		}
		libs[l.key] = lib
	}
	l := new(library)
	for _, b := range []struct {
		lib    string
		fptr   any
		symbol string
	}{
		{"gst", &l.initCheck, "gst_init_check"},
		{"gst", &l.elementFactoryMake, "gst_element_factory_make"},
		{"gst", &l.elementFactoryFind, "gst_element_factory_find"},
		{"gst", &l.objectUnref, "gst_object_unref"},
		{"gst", &l.elementSetState, "gst_element_set_state"},
		{"gst", &l.elementGetBus, "gst_element_get_bus"},
		{"gst", &l.elementQueryPosition, "gst_element_query_position"},
		{"gst", &l.elementQueryDuration, "gst_element_query_duration"},
		{"gst", &l.elementSeek, "gst_element_seek"},
		{"gst", &l.elementGetStaticPad, "gst_element_get_static_pad"},
		{"gst", &l.padGetCurrentCaps, "gst_pad_get_current_caps"},
		{"gst", &l.elementGetType, "gst_element_get_type"},
		{"gst", &l.busTimedPop, "gst_bus_timed_pop"},
		{"gst", &l.miniObjectUnref, "gst_mini_object_unref"},
		{"gst", &l.messageParseError, "gst_message_parse_error"},
		{"gst", &l.messageParseBuffer, "gst_message_parse_buffering"},
		{"gst", &l.messageParseTag, "gst_message_parse_tag"},
		{"gst", &l.messageTypeGetName, "gst_message_type_get_name"},
		{"gst", &l.messageNewEOS, "gst_message_new_eos"},
		{"gst", &l.tagListGetString, "gst_tag_list_get_string"},
		{"gst", &l.capsFromString, "gst_caps_from_string"},
		{"gst", &l.capsGetStructure, "gst_caps_get_structure"},
		{"gst", &l.structureGetInt, "gst_structure_get_int"},
		{"gst", &l.structureNewEmpty, "gst_structure_new_empty"},
		{"gst", &l.structureSetValue, "gst_structure_set_value"},
		{"gst", &l.structureFree, "gst_structure_free"},
		{"gst", &l.structureGetType, "gst_structure_get_type"},
		{"gst", &l.sampleGetBuffer, "gst_sample_get_buffer"},
		{"gst", &l.sampleGetCaps, "gst_sample_get_caps"},
		{"gst", &l.sampleGetSegment, "gst_sample_get_segment"},
		{"gst", &l.segmentToStreamTime, "gst_segment_to_stream_time"},
		{"gst", &l.bufferNew, "gst_buffer_new"},
		{"gst", &l.bufferMap, "gst_buffer_map"},
		{"gst", &l.bufferUnmap, "gst_buffer_unmap"},
		{"gst", &l.streamErrorQuark, "gst_stream_error_quark"},
		{"app", &l.appSinkSetCaps, "gst_app_sink_set_caps"},
		{"app", &l.appSinkSetMaxBuffers, "gst_app_sink_set_max_buffers"},
		{"app", &l.appSinkSetDrop, "gst_app_sink_set_drop"},
		{"app", &l.appSinkTryPullSample, "gst_app_sink_try_pull_sample"},
		{"app", &l.appSinkTryPullPreroll, "gst_app_sink_try_pull_preroll"},
		{"app", &l.appSinkIsEOS, "gst_app_sink_is_eos"},
		{"pbutils", &l.isMissingPluginMessage, "gst_is_missing_plugin_message"},
		{"pbutils", &l.missingPluginMessageDescription, "gst_missing_plugin_message_get_description"},
		{"gobject", &l.valueInit, "g_value_init"},
		{"gobject", &l.valueSetString, "g_value_set_string"},
		{"gobject", &l.valueSetObject, "g_value_set_object"},
		{"gobject", &l.valueSetDouble, "g_value_set_double"},
		{"gobject", &l.valueSetBoolean, "g_value_set_boolean"},
		{"gobject", &l.valueSetFlags, "g_value_set_flags"},
		{"gobject", &l.valueSetBoxed, "g_value_set_boxed"},
		{"gobject", &l.valueUnset, "g_value_unset"},
		{"gobject", &l.objectSetProperty, "g_object_set_property"},
		{"gobject", &l.objectClassFindProperty, "g_object_class_find_property"},
		{"gobject", &l.signalConnectData, "g_signal_connect_data"},
		{"gobject", &l.typeFromName, "g_type_from_name"},
		{"glib", &l.free, "g_free"},
		{"glib", &l.errorFree, "g_error_free"},
	} {
		if err := libs[b.lib].Bind(b.fptr, b.symbol); err != nil {
			return nil, errors.New(tagVideoUnsupported, "a library of GStreamer lacks a function", "platform", platformName,
				"codec", "", "install", installGStreamer, "library", libs[b.lib].Name(), "symbol", b.symbol)
		}
	}
	var gerr uintptr
	if l.initCheck(nil, nil, unsafe.Pointer(&gerr)) == 0 {
		reason := "gst_init_check failed"
		if gerr != 0 {
			reason = dl.GoString((*gError)(dl.Pointer(gerr)).message)
			l.errorFree(gerr)
		}
		return nil, errors.New(tagVideoUnsupported, "GStreamer did not initialize", "platform", platformName, "codec", "",
			"install", installGStreamer, "reason", reason)
	}
	return l, nil
}

// dlerror is the "dlerror" of an error of package dl.
func dlerror(err error) any {
	if appErr, ok := errors.FromError(err); ok {
		return appErr.Metadata["dlerror"]
	}
	return nil
}

// cString calls fn with s as a C string, which is freed after.
func cString[T any](s string, fn func(uintptr) T) T {
	p := dl.CString(s)
	defer dl.Free(p)
	return fn(p)
}

// takeString copies a C string that GLib allocated and frees it.
func (l *library) takeString(p uintptr) string {
	if p == 0 {
		return ""
	}
	s := dl.GoString(p)
	l.free(p)
	return s
}

// setString sets a property of type string.
func (l *library) setString(obj uintptr, name, value string) {
	var v gValue
	l.valueInit(unsafe.Pointer(&v), gTypeString)
	cv := dl.CString(value)
	l.valueSetString(unsafe.Pointer(&v), cv)
	dl.Free(cv)
	cString(name, func(n uintptr) struct{} { l.objectSetProperty(obj, n, unsafe.Pointer(&v)); return struct{}{} })
	l.valueUnset(unsafe.Pointer(&v))
}

// setDouble sets a property of type double.
func (l *library) setDouble(obj uintptr, name string, value float64) {
	var v gValue
	l.valueInit(unsafe.Pointer(&v), gTypeDouble)
	l.valueSetDouble(unsafe.Pointer(&v), value)
	cString(name, func(n uintptr) struct{} { l.objectSetProperty(obj, n, unsafe.Pointer(&v)); return struct{}{} })
	l.valueUnset(unsafe.Pointer(&v))
}

// setBool sets a property of type gboolean.
func (l *library) setBool(obj uintptr, name string, value bool) {
	var v gValue
	l.valueInit(unsafe.Pointer(&v), gTypeBoolean)
	b := int32(0)
	if value {
		b = 1
	}
	l.valueSetBoolean(unsafe.Pointer(&v), b)
	cString(name, func(n uintptr) struct{} { l.objectSetProperty(obj, n, unsafe.Pointer(&v)); return struct{}{} })
	l.valueUnset(unsafe.Pointer(&v))
}

// setElement sets a property whose type is an element.
func (l *library) setElement(obj uintptr, name string, element uintptr) {
	var v gValue
	l.valueInit(unsafe.Pointer(&v), l.elementGetType())
	l.valueSetObject(unsafe.Pointer(&v), element)
	cString(name, func(n uintptr) struct{} { l.objectSetProperty(obj, n, unsafe.Pointer(&v)); return struct{}{} })
	l.valueUnset(unsafe.Pointer(&v))
}

// setFlags sets a property of the flags type that typeName names; it does nothing when GObject has no such type.
func (l *library) setFlags(obj uintptr, name, typeName string, flags uint32) {
	t := cString(typeName, l.typeFromName)
	if t == 0 {
		return
	}
	var v gValue
	l.valueInit(unsafe.Pointer(&v), t)
	l.valueSetFlags(unsafe.Pointer(&v), flags)
	cString(name, func(n uintptr) struct{} { l.objectSetProperty(obj, n, unsafe.Pointer(&v)); return struct{}{} })
	l.valueUnset(unsafe.Pointer(&v))
}

// hasProperty reports whether a GObject has a property: G_OBJECT_GET_CLASS reads the class from the first word of the instance.
func (l *library) hasProperty(obj uintptr, name string) bool {
	class := *(*uintptr)(dl.Pointer(obj))
	return cString(name, func(n uintptr) uintptr { return l.objectClassFindProperty(class, n) }) != 0
}

// makeElement makes an element of a factory; 0 when GStreamer has no such factory.
func (l *library) makeElement(factory string) uintptr {
	return cString(factory, func(f uintptr) uintptr { return l.elementFactoryMake(f, 0) })
}

// hasFactory reports whether GStreamer has an element factory.
func (l *library) hasFactory(name string) bool {
	f := cString(name, l.elementFactoryFind)
	if f == 0 {
		return false
	}
	l.objectUnref(f)
	return true
}

// messageType reads the type of a GstMessage.
func messageType(msg uintptr) uint32 { return *(*uint32)(dl.Pointer(msg + messageTypeOffset)) }

// messageSrc reads the source object of a GstMessage.
func messageSrc(msg uintptr) uintptr { return *(*uintptr)(dl.Pointer(msg + messageSrcOffset)) }

// bufferPTS reads the presentation time of a GstBuffer, in nanoseconds; clockTimeNone when it has none.
func bufferPTS(buf uintptr) uint64 { return *(*uint64)(dl.Pointer(buf + bufferPTSOffset)) }
