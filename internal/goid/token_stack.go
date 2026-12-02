//go:build !amd64 && !arm64

package goid

// Token is a value that tells the calling goroutine from every other goroutine,
// alive or ended. Here (not amd64 or arm64, so no assembly) it is the goroutine's
// number, [ID], which costs microseconds; the number of a goroutine is never
// reused, so a token can be kept after its goroutine ended.
//
// Flutter: no counterpart
func Token() uint64 { return ID() }

// TokenIsCheap says whether [Token] costs nanoseconds: never here, where it walks the stack (on wasm a debug frame of a
// game spent 91% of its time in it, from the checks of package gpu). A check that runs for every command of a pass is
// made only when it is.
//
// Flutter: no counterpart
func TokenIsCheap() bool { return false }
