//go:build windows

package win32

import "unsafe"

// KnownFolderPath is the path of a known folder (SHGetKnownFolderPath with KF_FLAG_DEFAULT), such as RoamingAppData. The HRESULT
// is the function's; the path is empty when it failed. The error is the one of a shell32 that cannot be loaded.
//
// Flutter: no counterpart (path_provider_windows: path_provider_windows_real.dart PathProviderWindows.getPath)
func KnownFolderPath(id *GUID) (string, HRESULT, error) {
	var out uintptr
	r, _, err := shell32.call("SHGetKnownFolderPath", uintptr(unsafe.Pointer(id)), 0, 0, uintptr(unsafe.Pointer(&out)))
	if err != nil {
		return "", 0, err
	}
	hr := FromResult(r)
	// The text is allocated by COM, even when the call fails.
	defer CoTaskMemFree(out)
	if hr.Failed() {
		return "", hr, nil
	}
	return UTF16PtrToString(View[uint16](out)), hr, nil
}

// FileVersionString reads a string of the version resource of the file at path (GetFileVersionInfoW and VerQueryValueW of
// \StringFileInfo\<language><codepage>\<key>), such as ProductName for language "0409" and code page "04b0". ok is false when the
// file has no version resource or the resource has no such string.
//
// Flutter: no counterpart (path_provider_windows: path_provider_windows_real.dart VersionInfoQuerier.getStringValue)
func FileVersionString(path, key, language, codepage string) (value string, ok bool) {
	p, err := UTF16PtrFromString(path)
	if err != nil {
		return "", false
	}
	size, _, err := versionDLL.call("GetFileVersionInfoSizeW", uintptr(unsafe.Pointer(p)), 0)
	if err != nil || size == 0 {
		return "", false
	}
	data := make([]byte, size)
	r, _, err := versionDLL.call("GetFileVersionInfoW", uintptr(unsafe.Pointer(p)), 0, size, uintptr(unsafe.Pointer(&data[0])))
	if err != nil || r == 0 {
		return "", false
	}
	sub, err := UTF16PtrFromString(`\StringFileInfo\` + language + codepage + `\` + key)
	if err != nil {
		return "", false
	}
	var text *uint16
	var length uint32
	r, _, err = versionDLL.call("VerQueryValueW", uintptr(unsafe.Pointer(&data[0])), uintptr(unsafe.Pointer(sub)),
		uintptr(unsafe.Pointer(&text)), uintptr(unsafe.Pointer(&length)))
	if err != nil || r == 0 || text == nil {
		return "", false
	}
	// text points into data, which is alive here; length counts the characters with the NUL.
	return UTF16PtrToString(text), true
}
