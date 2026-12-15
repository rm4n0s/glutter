//go:build linux && !android

package gst

import (
	"log/slog"
	"sort"
	"sync"
	"unsafe"

	"github.com/rm4n0s/glutter/internal/platform/linux/dl"
)

// The C→Go callback of playbin's source-setup signal is made once for the process (SPEC §8.1 rule 2) and finds its player by
// the user data, the handle of the player in the table below (precedent: pulse). GStreamer calls it on a thread of its own.

// handleTable maps the user data of the callback to its player. Nothing else is process-wide.
var handleTable struct {
	sync.Mutex
	next uintptr
	m    map[uintptr]*player
}

func addHandle(p *player) uintptr {
	handleTable.Lock()
	defer handleTable.Unlock()
	if handleTable.m == nil {
		handleTable.m = make(map[uintptr]*player)
	}
	handleTable.next++
	h := handleTable.next
	handleTable.m[h] = p
	return h
}

func getHandle(h uintptr) *player {
	handleTable.Lock()
	defer handleTable.Unlock()
	return handleTable.m[h]
}

func removeHandle(h uintptr) {
	handleTable.Lock()
	defer handleTable.Unlock()
	delete(handleTable.m, h)
}

// handleCount returns how many players are registered, for tests.
func handleCount() int {
	handleTable.Lock()
	defer handleTable.Unlock()
	return len(handleTable.m)
}

// callbackSet holds the C function pointers of the callbacks.
type callbackSet struct {
	sourceSetup uintptr // void (GstElement *playbin, GstElement *source, gpointer userdata)
}

var callbackCache struct {
	once sync.Once
	get  func() callbackSet
}

// callbacks makes the set on first use. A package initializer would keep the
// callback code linked even in programs that never open a video.
func callbacks() callbackSet {
	callbackCache.once.Do(func() {
		callbackCache.get = sync.OnceValue(func() callbackSet {
			return callbackSet{sourceSetup: dl.Callback(onSourceSetup)}
		})
	})
	return callbackCache.get()
}

// onSourceSetup gives the source element of a URL the headers of the request: souphttpsrc's extra-headers, and its
// user-agent for a User-Agent header.
func onSourceSetup(playbin, source, userdata uintptr) {
	defer func() {
		if r := recover(); r != nil {
			slog.Error("video: a callback panicked", "callback", "source-setup", "panic", r)
		}
	}()
	p := getHandle(userdata)
	if p == nil || source == 0 {
		return
	}
	l := p.lib
	headers := p.src.HTTPHeaders
	names := make([]string, 0, len(headers))
	for k := range headers {
		names = append(names, k)
	}
	sort.Strings(names)
	if ua, ok := headers["User-Agent"]; ok && l.hasProperty(source, "user-agent") {
		l.setString(source, "user-agent", ua)
	}
	if !l.hasProperty(source, "extra-headers") {
		return
	}
	s := cString("extra-headers", l.structureNewEmpty)
	for _, k := range names {
		var v gValue
		l.valueInit(unsafe.Pointer(&v), gTypeString)
		cv := dl.CString(headers[k])
		l.valueSetString(unsafe.Pointer(&v), cv)
		dl.Free(cv)
		cString(k, func(f uintptr) struct{} { l.structureSetValue(s, f, unsafe.Pointer(&v)); return struct{}{} })
		l.valueUnset(unsafe.Pointer(&v))
	}
	var v gValue
	l.valueInit(unsafe.Pointer(&v), l.structureGetType())
	l.valueSetBoxed(unsafe.Pointer(&v), s) // copies the structure
	l.structureFree(s)
	cString("extra-headers", func(n uintptr) struct{} { l.objectSetProperty(source, n, unsafe.Pointer(&v)); return struct{}{} })
	l.valueUnset(unsafe.Pointer(&v))
}
