//go:build !amd64 && !arm64

package goid

import "testing"

// Without the assembly the token is ID, which walks the stack: it is never cheap.
func TestTheTokenIsNotCheapWithoutTheAssembly(t *testing.T) {
	if TokenIsCheap() {
		t.Error("TokenIsCheap is true where Token walks the stack")
	}
	if Token() != ID() {
		t.Error("Token is not ID")
	}
}
