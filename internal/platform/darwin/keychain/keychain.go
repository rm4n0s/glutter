// Package keychain keeps secrets in the Keychain of macOS and iOS (step 86.1): each value and each credential is a generic password
// (kSecClassGenericPassword) that a person can find in Keychain Access, accessible after the first unlock. It is plain Go over a
// System, so its tests run on any host; system_darwin.go has the real calls to Keychain Services.
package keychain

import (
	"context"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/glutter/internal/platform"
)

// The OSStatus results of Keychain Services that the store tells apart (Security/SecBase.h).
const (
	// StatusSuccess is errSecSuccess.
	StatusSuccess int32 = 0
	// StatusItemNotFound is errSecItemNotFound.
	StatusItemNotFound int32 = -25300
	// StatusDuplicateItem is errSecDuplicateItem.
	StatusDuplicateItem int32 = -25299
	// StatusUserCanceled is errSecUserCanceled: the user closed the prompt.
	StatusUserCanceled int32 = -128
	// StatusAuthFailed is errSecAuthFailed: the password of the prompt was wrong.
	StatusAuthFailed int32 = -25293
	// StatusInteractionNotAllowed is errSecInteractionNotAllowed: the device is locked (before the first unlock), or no prompt may
	// be shown.
	StatusInteractionNotAllowed int32 = -25308
	// StatusNotAvailable is errSecNotAvailable: there is no keychain.
	StatusNotAvailable int32 = -25291
	// StatusNoSuchKeychain is errSecNoSuchKeychain.
	StatusNoSuchKeychain int32 = -25294
	// StatusMissingEntitlement is errSecMissingEntitlement: the program is not signed with the entitlement that the keychain needs.
	StatusMissingEntitlement int32 = -34018
)

// Item is the attributes of a generic password that the store reads and writes.
//
// Flutter: no counterpart
type Item struct {
	// Service is kSecAttrService.
	Service string
	// Account is kSecAttrAccount.
	Account string
	// Generic is kSecAttrGeneric: the application ID of the app whose item it is.
	Generic string
	// Label is kSecAttrLabel, the name that Keychain Access shows (written, not matched).
	Label string
}

// System is the part of Keychain Services the store uses. In a query an empty field matches any value. Each method returns the
// OSStatus of the call.
//
// Flutter: no counterpart
type System interface {
	// Find returns the attributes of every generic password that matches the query (SecItemCopyMatching with kSecMatchLimitAll and
	// kSecReturnAttributes).
	Find(q Item) ([]Item, int32)
	// Get returns the data of the generic password that matches the query (kSecMatchLimitOne and kSecReturnData).
	Get(q Item) ([]byte, int32)
	// Add adds a generic password with the attributes and the data (SecItemAdd), accessible after the first unlock.
	Add(it Item, secret []byte) int32
	// Update sets the label and the data of the generic passwords that match the query (SecItemUpdate).
	Update(q Item, label string, secret []byte) int32
	// Delete deletes the generic passwords that match the query (SecItemDelete).
	Delete(q Item) int32
}

// Store is the platform.Secrets of macOS and iOS.
//
// A value is the generic password whose service is the app's ID and whose account is the key; a credential is the one whose service
// is the credential's service and whose account is the username. Both have the app's ID as kSecAttrGeneric, which ties them to the
// app (several programs share the login keychain of a Mac), so an item is found by the app's ID and read back into its attributes:
// the service tells a value from a credential, and a credential whose service is the app's ID is refused. Only these sets of
// attributes, and the subsets that securestorage searches by ({application}, {application, service}), are taken; another set fails
// with SecureStorageFailed.
//
// Flutter: no counterpart (flutter_secure_storage_darwin FlutterSecureStorage)
type Store struct {
	platform string
	sys      System
}

var _ platform.Secrets = (*Store)(nil)

// NewWithSystem makes a Store over sys; platformName is "macos" or "ios".
//
// Flutter: no counterpart
func NewWithSystem(platformName string, sys System) *Store {
	return &Store{platform: platformName, sys: sys}
}

// Platform implements platform.Secrets: "macos" or "ios".
func (s *Store) Platform() string { return s.platform }

// The attributes that package securestorage gives.
const (
	attrApplication = "application"
	attrKey         = "key"
	attrService     = "service"
	attrUsername    = "username"
)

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

// shape tells what the attributes name: one item (exact), the items of a search, or a set the store does not keep (ok false).
type shape struct {
	query      Item
	exact      bool
	credential bool
}

// shapeOf returns the query of the attributes.
func shapeOf(attrs map[string]string) (shape, bool) {
	app := attrs[attrApplication]
	switch {
	case hasOnly(attrs, attrApplication, attrKey):
		return shape{query: Item{Service: app, Account: attrs[attrKey], Generic: app}, exact: true}, true
	case hasOnly(attrs, attrApplication, attrService, attrUsername):
		if attrs[attrService] == app {
			return shape{}, false
		}
		return shape{query: Item{Service: attrs[attrService], Account: attrs[attrUsername], Generic: app}, exact: true,
			credential: true}, true
	case hasOnly(attrs, attrApplication):
		return shape{query: Item{Generic: app}}, true
	case hasOnly(attrs, attrApplication, attrService):
		if attrs[attrService] == app {
			return shape{}, false
		}
		return shape{query: Item{Service: attrs[attrService], Generic: app}, credential: true}, true
	}
	return shape{}, false
}

// attributes reads an item of the app back into its attributes.
func attributes(it Item) map[string]string {
	if it.Service == it.Generic {
		return map[string]string{attrApplication: it.Generic, attrKey: it.Account}
	}
	return map[string]string{attrApplication: it.Generic, attrService: it.Service, attrUsername: it.Account}
}

// Search implements platform.Secrets.
func (s *Store) Search(_ context.Context, attrs map[string]string) ([]map[string]string, error) {
	sh, ok := shapeOf(attrs)
	if !ok {
		return nil, errors.New(platform.TagSecureStorageFailed, "the Keychain keeps no items with these attributes",
			"platform", s.platform, "reason", "attributes", "attributes", len(attrs))
	}
	items, status := s.sys.Find(sh.query)
	switch status {
	case StatusSuccess:
	case StatusItemNotFound:
		return nil, nil
	case StatusUserCanceled, StatusAuthFailed, StatusInteractionNotAllowed:
		return nil, errors.New(platform.TagSecureStorageLocked, "the Keychain is locked", "platform", s.platform,
			"function", "SecItemCopyMatching", "status", int(status))
	case StatusNotAvailable, StatusNoSuchKeychain, StatusMissingEntitlement:
		return nil, errors.New(platform.TagSecureStorageUnavailable, "the program has no keychain", "platform", s.platform,
			"function", "SecItemCopyMatching", "status", int(status))
	default:
		return nil, errors.New(platform.TagSecureStorageFailed, "the Keychain refused to search", "platform", s.platform,
			"reason", "SecItemCopyMatching failed", "function", "SecItemCopyMatching", "status", int(status))
	}
	var out []map[string]string
	for _, it := range items {
		if it.Generic != sh.query.Generic {
			continue
		}
		if sh.exact && (it.Service != sh.query.Service || it.Account != sh.query.Account) {
			continue
		}
		if !sh.exact && sh.query.Service != "" && it.Service != sh.query.Service {
			continue
		}
		out = append(out, attributes(it))
	}
	return out, nil
}

// Get implements platform.Secrets.
func (s *Store) Get(_ context.Context, attrs map[string]string) ([]byte, bool, error) {
	sh, ok := shapeOf(attrs)
	if !ok || !sh.exact {
		return nil, false, errors.New(platform.TagSecureStorageFailed, "the Keychain keeps no items with these attributes",
			"platform", s.platform, "reason", "attributes", "attributes", len(attrs))
	}
	secret, status := s.sys.Get(sh.query)
	switch status {
	case StatusSuccess:
		return secret, true, nil
	case StatusItemNotFound:
		return nil, false, nil
	case StatusUserCanceled, StatusAuthFailed, StatusInteractionNotAllowed:
		return nil, false, errors.New(platform.TagSecureStorageLocked, "the Keychain is locked", "platform", s.platform,
			"function", "SecItemCopyMatching", "status", int(status))
	case StatusNotAvailable, StatusNoSuchKeychain, StatusMissingEntitlement:
		return nil, false, errors.New(platform.TagSecureStorageUnavailable, "the program has no keychain", "platform", s.platform,
			"function", "SecItemCopyMatching", "status", int(status))
	}
	return nil, false, errors.New(platform.TagSecureStorageFailed, "the Keychain refused to read", "platform", s.platform,
		"reason", "SecItemCopyMatching failed", "function", "SecItemCopyMatching", "status", int(status))
}

// Put implements platform.Secrets: it updates the item, or adds it when there is none.
func (s *Store) Put(_ context.Context, attrs map[string]string, label string, secret []byte) error {
	sh, ok := shapeOf(attrs)
	if !ok || !sh.exact {
		return errors.New(platform.TagSecureStorageFailed, "the Keychain keeps no items with these attributes",
			"platform", s.platform, "reason", "attributes", "attributes", len(attrs))
	}
	function := "SecItemUpdate"
	status := s.sys.Update(sh.query, label, secret)
	if status == StatusItemNotFound {
		function = "SecItemAdd"
		it := sh.query
		it.Label = label
		status = s.sys.Add(it, secret)
	}
	switch status {
	case StatusSuccess:
		return nil
	case StatusDuplicateItem:
		// The service and the account are the item's key: another program (or another app on this Mac) has an item with them.
		return errors.New(platform.TagSecureStorageFailed, "another program keeps an item with this service and account",
			"platform", s.platform, "reason", "taken", "function", function, "status", int(status))
	case StatusUserCanceled, StatusAuthFailed, StatusInteractionNotAllowed:
		return errors.New(platform.TagSecureStorageLocked, "the Keychain is locked", "platform", s.platform,
			"function", function, "status", int(status))
	case StatusNotAvailable, StatusNoSuchKeychain, StatusMissingEntitlement:
		return errors.New(platform.TagSecureStorageUnavailable, "the program has no keychain", "platform", s.platform,
			"function", function, "status", int(status))
	}
	return errors.New(platform.TagSecureStorageFailed, "the Keychain refused to write", "platform", s.platform,
		"reason", function+" failed", "function", function, "status", int(status))
}

// Delete implements platform.Secrets.
func (s *Store) Delete(ctx context.Context, attrs map[string]string) error {
	sh, ok := shapeOf(attrs)
	if !ok {
		return errors.New(platform.TagSecureStorageFailed, "the Keychain keeps no items with these attributes",
			"platform", s.platform, "reason", "attributes", "attributes", len(attrs))
	}
	queries := []Item{sh.query}
	if !sh.exact {
		// A search by the app finds its values and its credentials; the values are deleted by their key too, so that a
		// search by the app does not delete another app's item that only shares a service.
		found, err := s.Search(ctx, attrs)
		if err != nil {
			return err
		}
		queries = queries[:0]
		for _, a := range found {
			q, _ := shapeOf(a)
			queries = append(queries, q.query)
		}
	}
	for _, q := range queries {
		status := s.sys.Delete(q)
		switch status {
		case StatusSuccess, StatusItemNotFound:
		case StatusUserCanceled, StatusAuthFailed, StatusInteractionNotAllowed:
			return errors.New(platform.TagSecureStorageLocked, "the Keychain is locked", "platform", s.platform,
				"function", "SecItemDelete", "status", int(status))
		case StatusNotAvailable, StatusNoSuchKeychain, StatusMissingEntitlement:
			return errors.New(platform.TagSecureStorageUnavailable, "the program has no keychain", "platform", s.platform,
				"function", "SecItemDelete", "status", int(status))
		default:
			return errors.New(platform.TagSecureStorageFailed, "the Keychain refused to delete", "platform", s.platform,
				"reason", "SecItemDelete failed", "function", "SecItemDelete", "status", int(status))
		}
	}
	return nil
}
