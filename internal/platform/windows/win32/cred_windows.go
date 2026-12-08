//go:build windows

package win32

import (
	"unsafe"
)

// The functions of Credential Manager in advapi32 (step 81.2). They return the Win32 error code of a call that failed (0 when it
// succeeded) and an error only when advapi32 cannot be used, so that the caller gives the failure its own tag.

// CredentialEntry is what CredEnumerate tells of a credential: its name and its username.
//
// Flutter: no counterpart
type CredentialEntry struct {
	// TargetName is the credential's name.
	TargetName string
	// UserName is the credential's username.
	UserName string
}

// CredWrite writes a generic credential (CredWriteW), replacing the one with the same name; it persists on this computer
// (CRED_PERSIST_LOCAL_MACHINE).
//
// Flutter: no counterpart
func CredWrite(target, userName, comment string, blob []byte) (code uint32, err error) {
	t, err := UTF16PtrFromString(target)
	if err != nil {
		return 0, err
	}
	u, err := UTF16PtrFromString(userName)
	if err != nil {
		return 0, err
	}
	c, err := UTF16PtrFromString(comment)
	if err != nil {
		return 0, err
	}
	cred := Credential{
		Type:               CredTypeGeneric,
		TargetName:         t,
		Comment:            c,
		CredentialBlobSize: uint32(len(blob)),
		Persist:            CredPersistLocalMachine,
		UserName:           u,
	}
	if len(blob) > 0 {
		cred.CredentialBlob = &blob[0]
	}
	r, errno, err := advapi32.call("CredWriteW", uintptr(unsafe.Pointer(&cred)), 0)
	if err != nil {
		return 0, err
	}
	if r == 0 {
		return uint32(errno), nil
	}
	return 0, nil
}

// CredRead reads the generic credential with the name (CredReadW): its secret and its username. code is ErrorNotFound when there is
// none.
//
// Flutter: no counterpart
func CredRead(target string) (blob []byte, userName string, code uint32, err error) {
	t, err := UTF16PtrFromString(target)
	if err != nil {
		return nil, "", 0, err
	}
	var out uintptr
	r, errno, err := advapi32.call("CredReadW", uintptr(unsafe.Pointer(t)), CredTypeGeneric, 0, uintptr(unsafe.Pointer(&out)))
	if err != nil {
		return nil, "", 0, err
	}
	if r == 0 {
		return nil, "", uint32(errno), nil
	}
	defer credFree(out)
	cred := View[Credential](out)
	if cred.CredentialBlobSize > 0 && cred.CredentialBlob != nil {
		blob = make([]byte, cred.CredentialBlobSize)
		copy(blob, unsafe.Slice(cred.CredentialBlob, cred.CredentialBlobSize))
	} else {
		blob = []byte{}
	}
	return blob, UTF16PtrToString(cred.UserName), 0, nil
}

// CredEnumerate lists the credentials whose names match the filter (CredEnumerateW; a filter ends with * to match a prefix). code is
// ErrorNotFound when none does.
//
// Flutter: no counterpart
func CredEnumerate(filter string) (entries []CredentialEntry, code uint32, err error) {
	f, err := UTF16PtrFromString(filter)
	if err != nil {
		return nil, 0, err
	}
	var count uint32
	var list uintptr
	r, errno, err := advapi32.call("CredEnumerateW", uintptr(unsafe.Pointer(f)), 0, uintptr(unsafe.Pointer(&count)),
		uintptr(unsafe.Pointer(&list)))
	if err != nil {
		return nil, 0, err
	}
	if r == 0 {
		return nil, uint32(errno), nil
	}
	defer credFree(list)
	for _, p := range unsafe.Slice(View[uintptr](list), count) {
		cred := View[Credential](p)
		if cred.Type != CredTypeGeneric {
			continue
		}
		entries = append(entries, CredentialEntry{TargetName: UTF16PtrToString(cred.TargetName), UserName: UTF16PtrToString(cred.UserName)})
	}
	return entries, 0, nil
}

// CredDelete deletes the generic credential with the name (CredDeleteW). code is ErrorNotFound when there is none.
//
// Flutter: no counterpart
func CredDelete(target string) (code uint32, err error) {
	t, err := UTF16PtrFromString(target)
	if err != nil {
		return 0, err
	}
	r, errno, err := advapi32.call("CredDeleteW", uintptr(unsafe.Pointer(t)), CredTypeGeneric, 0)
	if err != nil {
		return 0, err
	}
	if r == 0 {
		return uint32(errno), nil
	}
	return 0, nil
}

// credFree frees what CredReadW or CredEnumerateW gave (CredFree).
func credFree(p uintptr) { _, _, _ = advapi32.call("CredFree", p) }
