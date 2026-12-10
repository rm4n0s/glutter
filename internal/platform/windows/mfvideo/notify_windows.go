//go:build windows

package mfvideo

import (
	"log/slog"
	"runtime/debug"
	"sync"

	"github.com/rm4n0s/glutter/internal/platform/windows/win32"
)

// notifyEnv is the Host that makes the engines' callbacks and their interface type, made once for the process: the callbacks of a
// process are never freed (SPEC §6.3 rule 11), so the one method of IMFMediaEngineNotify and the three of IUnknown are made one
// time, and each player's object finds its player through its implementation (SPEC §25.2).
type notifyEnv struct {
	host *win32.Host
	typ  *win32.InterfaceType
}

var sharedNotifyEnv = sync.OnceValues(newNotifyEnv)

// newNotifyEnv makes the Host and the interface type of IMFMediaEngineNotify.
func newNotifyEnv() (*notifyEnv, error) {
	host, err := win32.NewHost(nil)
	if err != nil {
		return nil, err
	}
	typ, err := host.NewInterface(win32.InterfaceDef{Name: "IMFMediaEngineNotify", IID: win32.IIDMFMediaEngineNotify, Methods: []win32.MethodDef{
		// EventNotify(DWORD event, DWORD_PTR param1, DWORD param2).
		{Name: "EventNotify", Args: 3, Fn: func(impl any, a []uintptr) uintptr {
			impl.(*notifyTarget).notify(uint32(a[0]), uint32(a[1]), uint32(a[2]))
			return win32.Result(win32.SOK)
		}},
	}})
	if err != nil {
		return nil, err
	}
	return &notifyEnv{host: host, typ: typ}, nil
}

// notifyTarget is the Go value behind the callback of one engine: its method runs on a thread of Media Foundation.
type notifyTarget struct {
	events func(event, param1, param2 uint32)
}

// notify hands an event to the player under a guard that keeps a panic from unwinding through the frames of Windows.
func (n *notifyTarget) notify(kind, param1, param2 uint32) {
	defer func() {
		if r := recover(); r != nil {
			slog.Error("video: an event of the media engine panicked", "event", kind, "panic", r, "stack", string(debug.Stack()))
		}
	}()
	n.events(kind, param1, param2)
}
