// Package wincred keeps secrets in Windows' Credential Manager (step 81.2): each value is a generic credential (CRED_TYPE_GENERIC)
// that persists on the computer (CRED_PERSIST_LOCAL_MACHINE), with a name that a person can read in Control Panel's Credential
// Manager. It is plain Go over a System, so its tests run on any host; system_windows.go has the real calls.
package wincred

import (
	"context"
	"strings"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/glutter/internal/platform"
)

// The Win32 errors that the store tells apart (win32.ErrorNotFound, win32.ErrorNoSuchLogonSession), and the most bytes of a secret
// (win32.CredMaxCredentialBlobSize). They are repeated here, where no Windows package can be imported; system_windows.go checks that
// they are the same.
const (
	errorNotFound           = 1168
	errorNoSuchLogonSession = 1312
	// MaxSecretBytes is the most bytes a value can have in Credential Manager.
	//
	// Flutter: no counterpart
	MaxSecretBytes = 2560
)

// Entry is a credential that System.Enumerate lists.
//
// Flutter: no counterpart
type Entry struct {
	// Target is the credential's name.
	Target string
	// UserName is its username.
	UserName string
}

// System is the part of Credential Manager the store uses. Each method returns the Win32 error code of a call that failed (0 when it
// succeeded, errorNotFound when there is no such credential), and an error only when Credential Manager cannot be used at all.
//
// Flutter: no counterpart
type System interface {
	// Write writes the generic credential with the name, replacing it.
	Write(target, userName, comment string, secret []byte) (code uint32, err error)
	// Read reads the generic credential with the name.
	Read(target string) (secret []byte, userName string, code uint32, err error)
	// Enumerate lists the generic credentials whose names start with prefix.
	Enumerate(prefix string) (entries []Entry, code uint32, err error)
	// Delete deletes the generic credential with the name.
	Delete(target string) (code uint32, err error)
}

// Store is the platform.Secrets of Windows.
//
// An item's name is made of its attributes, each escaped (% / and * as %25, %2F and %2A), so that a name is read back into them:
// <application>/<key> for a value, <application>/<service>/<username> for a credential, whose username is also the credential's
// UserName. Only those two sets of attributes, and the subsets that securestorage searches by ({application}, {application,
// service}), are taken; another set fails with SecureStorageFailed.
//
// Flutter: no counterpart (flutter_secure_storage_windows FlutterSecureStorageWindowsPlugin)
type Store struct {
	sys System
}

var _ platform.Secrets = (*Store)(nil)

// NewWithSystem makes a Store over sys.
//
// Flutter: no counterpart
func NewWithSystem(sys System) *Store { return &Store{sys: sys} }

// Platform implements platform.Secrets: "windows".
func (s *Store) Platform() string { return "windows" }

// The attributes that package securestorage gives.
const (
	attrApplication = "application"
	attrKey         = "key"
	attrService     = "service"
	attrUsername    = "username"
)

var escaper = strings.NewReplacer("%", "%25", "/", "%2F", "*", "%2A")

var unescaper = strings.NewReplacer("%25", "%", "%2F", "/", "%2A", "*")

// hasOnly says whether attrs has exactly these names.
func hasOnly(attrs map[string]string, names ...string) bool {
	if len(attrs) != len(names) {
		return false
	}
	for _, n := range names {
		if _, ok := attrs[n]; !ok {
			return false
		}
	}
	return true
}

// target returns the name of the item with exactly these attributes, or ok false for another set.
func target(attrs map[string]string) (string, bool) {
	switch {
	case hasOnly(attrs, attrApplication, attrKey):
		return escaper.Replace(attrs[attrApplication]) + "/" + escaper.Replace(attrs[attrKey]), true
	case hasOnly(attrs, attrApplication, attrService, attrUsername):
		return escaper.Replace(attrs[attrApplication]) + "/" + escaper.Replace(attrs[attrService]) + "/" +
			escaper.Replace(attrs[attrUsername]), true
	}
	return "", false
}

// prefix returns the beginning of the names of the items whose attributes include these, or ok false for a set the store does not
// search by.
func prefix(attrs map[string]string) (string, bool) {
	switch {
	case hasOnly(attrs, attrApplication):
		return escaper.Replace(attrs[attrApplication]) + "/", true
	case hasOnly(attrs, attrApplication, attrService):
		return escaper.Replace(attrs[attrApplication]) + "/" + escaper.Replace(attrs[attrService]) + "/", true
	}
	return "", false
}

// attributes reads a name back into its attributes; ok is false for a name that the store did not make.
func attributes(name string) (map[string]string, bool) {
	parts := strings.Split(name, "/")
	for i, p := range parts {
		parts[i] = unescaper.Replace(p)
	}
	switch len(parts) {
	case 2:
		return map[string]string{attrApplication: parts[0], attrKey: parts[1]}, true
	case 3:
		return map[string]string{attrApplication: parts[0], attrService: parts[1], attrUsername: parts[2]}, true
	}
	return nil, false
}

// Search implements platform.Secrets.
func (s *Store) Search(_ context.Context, attrs map[string]string) ([]map[string]string, error) {
	if name, ok := target(attrs); ok {
		secret, _, code, err := s.sys.Read(name)
		clear(secret) // only whether there is one is asked
		if err != nil {
			return nil, errors.New(platform.TagSecureStorageUnavailable, "Credential Manager cannot be used",
				"platform", "windows", "reason", err.Error())
		}
		switch code {
		case 0:
			return []map[string]string{attrs}, nil
		case errorNotFound:
			return nil, nil
		case errorNoSuchLogonSession:
			return nil, errors.New(platform.TagSecureStorageUnavailable, "the session has no profile to keep credentials in",
				"platform", "windows", "function", "CredReadW", "code", int(code))
		}
		return nil, errors.New(platform.TagSecureStorageFailed, "Credential Manager refused to read",
			"platform", "windows", "reason", "CredReadW failed", "function", "CredReadW", "code", int(code))
	}
	start, ok := prefix(attrs)
	if !ok {
		return nil, errors.New(platform.TagSecureStorageFailed, "Credential Manager keeps no items with these attributes",
			"platform", "windows", "reason", "attributes", "attributes", len(attrs))
	}
	entries, code, err := s.sys.Enumerate(start)
	if err != nil {
		return nil, errors.New(platform.TagSecureStorageUnavailable, "Credential Manager cannot be used",
			"platform", "windows", "reason", err.Error())
	}
	switch code {
	case 0:
	case errorNotFound:
		return nil, nil
	case errorNoSuchLogonSession:
		return nil, errors.New(platform.TagSecureStorageUnavailable, "the session has no profile to keep credentials in",
			"platform", "windows", "function", "CredEnumerateW", "code", int(code))
	default:
		return nil, errors.New(platform.TagSecureStorageFailed, "Credential Manager refused to list the credentials",
			"platform", "windows", "reason", "CredEnumerateW failed", "function", "CredEnumerateW", "code", int(code))
	}
	var out []map[string]string
	for _, e := range entries {
		if !strings.HasPrefix(e.Target, start) {
			continue // Enumerate's filter does not tell case apart
		}
		found, ok := attributes(e.Target)
		if !ok || found[attrApplication] != attrs[attrApplication] {
			continue
		}
		if svc, ok := attrs[attrService]; ok && found[attrService] != svc {
			continue // a value whose key happens to look like a service
		}
		out = append(out, found)
	}
	return out, nil
}

// Get implements platform.Secrets.
func (s *Store) Get(_ context.Context, attrs map[string]string) ([]byte, bool, error) {
	name, ok := target(attrs)
	if !ok {
		return nil, false, errors.New(platform.TagSecureStorageFailed, "Credential Manager keeps no items with these attributes",
			"platform", "windows", "reason", "attributes", "attributes", len(attrs))
	}
	secret, _, code, err := s.sys.Read(name)
	if err != nil {
		return nil, false, errors.New(platform.TagSecureStorageUnavailable, "Credential Manager cannot be used",
			"platform", "windows", "reason", err.Error())
	}
	switch code {
	case 0:
		return secret, true, nil
	case errorNotFound:
		return nil, false, nil
	case errorNoSuchLogonSession:
		return nil, false, errors.New(platform.TagSecureStorageUnavailable, "the session has no profile to keep credentials in",
			"platform", "windows", "function", "CredReadW", "code", int(code))
	}
	return nil, false, errors.New(platform.TagSecureStorageFailed, "Credential Manager refused to read",
		"platform", "windows", "reason", "CredReadW failed", "function", "CredReadW", "code", int(code))
}

// Put implements platform.Secrets.
func (s *Store) Put(_ context.Context, attrs map[string]string, label string, secret []byte) error {
	name, ok := target(attrs)
	if !ok {
		return errors.New(platform.TagSecureStorageFailed, "Credential Manager keeps no items with these attributes",
			"platform", "windows", "reason", "attributes", "attributes", len(attrs))
	}
	if len(secret) > MaxSecretBytes {
		return errors.New(platform.TagSecureStorageFailed, "the value is longer than Credential Manager's 2,560 bytes",
			"platform", "windows", "reason", "too long", "bytes", len(secret), "max", MaxSecretBytes)
	}
	code, err := s.sys.Write(name, attrs[attrUsername], label, secret)
	if err != nil {
		return errors.New(platform.TagSecureStorageUnavailable, "Credential Manager cannot be used",
			"platform", "windows", "reason", err.Error())
	}
	switch code {
	case 0:
		return nil
	case errorNoSuchLogonSession:
		return errors.New(platform.TagSecureStorageUnavailable, "the session has no profile to keep credentials in",
			"platform", "windows", "function", "CredWriteW", "code", int(code))
	}
	return errors.New(platform.TagSecureStorageFailed, "Credential Manager refused to write",
		"platform", "windows", "reason", "CredWriteW failed", "function", "CredWriteW", "code", int(code))
}

// Delete implements platform.Secrets.
func (s *Store) Delete(ctx context.Context, attrs map[string]string) error {
	var names []string
	if name, ok := target(attrs); ok {
		names = []string{name}
	} else {
		found, err := s.Search(ctx, attrs)
		if err != nil {
			return err
		}
		for _, a := range found {
			if name, ok := target(a); ok {
				names = append(names, name)
			}
		}
	}
	for _, name := range names {
		code, err := s.sys.Delete(name)
		if err != nil {
			return errors.New(platform.TagSecureStorageUnavailable, "Credential Manager cannot be used",
				"platform", "windows", "reason", err.Error())
		}
		switch code {
		case 0, errorNotFound:
		case errorNoSuchLogonSession:
			return errors.New(platform.TagSecureStorageUnavailable, "the session has no profile to keep credentials in",
				"platform", "windows", "function", "CredDeleteW", "code", int(code))
		default:
			return errors.New(platform.TagSecureStorageFailed, "Credential Manager refused to delete",
				"platform", "windows", "reason", "CredDeleteW failed", "function", "CredDeleteW", "code", int(code))
		}
	}
	return nil
}
