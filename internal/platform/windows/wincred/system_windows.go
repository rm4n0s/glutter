//go:build windows

package wincred

import "github.com/rm4n0s/glutter/internal/platform/windows/win32"

// The constants of wincred.go are Windows' own.
var (
	_ = [1]struct{}{}[errorNotFound-win32.ErrorNotFound]
	_ = [1]struct{}{}[win32.ErrorNotFound-errorNotFound]
	_ = [1]struct{}{}[errorNoSuchLogonSession-win32.ErrorNoSuchLogonSession]
	_ = [1]struct{}{}[win32.ErrorNoSuchLogonSession-errorNoSuchLogonSession]
	_ = [1]struct{}{}[MaxSecretBytes-win32.CredMaxCredentialBlobSize]
	_ = [1]struct{}{}[win32.CredMaxCredentialBlobSize-MaxSecretBytes]
)

// New makes the Store of this Windows' Credential Manager.
//
// Flutter: no counterpart
func New() *Store { return NewWithSystem(realSystem{}) }

// realSystem is System over advapi32.
type realSystem struct{}

func (realSystem) Write(target, userName, comment string, secret []byte) (uint32, error) {
	return win32.CredWrite(target, userName, comment, secret)
}

func (realSystem) Read(target string) ([]byte, string, uint32, error) { return win32.CredRead(target) }

func (realSystem) Enumerate(prefix string) ([]Entry, uint32, error) {
	found, code, err := win32.CredEnumerate(prefix + "*")
	if err != nil || code != 0 {
		return nil, code, err
	}
	out := make([]Entry, len(found))
	for i, e := range found {
		out[i] = Entry{Target: e.TargetName, UserName: e.UserName}
	}
	return out, 0, nil
}

func (realSystem) Delete(target string) (uint32, error) { return win32.CredDelete(target) }
