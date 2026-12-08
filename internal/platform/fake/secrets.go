package fake

import (
	"context"
	"maps"
	"slices"
	"sync"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/glutter/internal/platform"
)

// SecretItem is an item of the fake secret store: its attributes, its label and its secret.
//
// Flutter: no counterpart
type SecretItem struct {
	// Attributes are the item's attributes.
	Attributes map[string]string
	// Label is the item's label.
	Label string
	// Secret is the item's secret.
	Secret []byte
}

// Secrets is the secret store of the fake platform (step 81.1): items in memory, in the order they were made. A test can make it
// unavailable or locked.
//
// Flutter: no counterpart (flutter_secure_storage_platform_interface FlutterSecureStoragePlatform)
type Secrets struct {
	mu          sync.Mutex
	items       []SecretItem
	unavailable bool
	locked      bool
}

var _ platform.Secrets = (*Secrets)(nil)

// NewSecrets makes an empty store.
//
// Flutter: no counterpart
func NewSecrets() *Secrets { return &Secrets{} }

// Platform implements platform.Secrets: "test".
func (s *Secrets) Platform() string { return "test" }

// SetUnavailable makes every call fail with SecureStorageUnavailable, as a session without a Secret Service, or work again.
//
// Flutter: no counterpart
func (s *Secrets) SetUnavailable(unavailable bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.unavailable = unavailable
}

// SetLocked makes every call fail with SecureStorageLocked, as a store whose user closed the prompt that unlocks it, or work again.
//
// Flutter: no counterpart
func (s *Secrets) SetLocked(locked bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.locked = locked
}

// Items returns a copy of the items of the store.
//
// Flutter: no counterpart
func (s *Secrets) Items() []SecretItem {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]SecretItem, len(s.items))
	for i, it := range s.items {
		out[i] = SecretItem{Attributes: maps.Clone(it.Attributes), Label: it.Label, Secret: slices.Clone(it.Secret)}
	}
	return out
}

func secretsMatch(have, want map[string]string) bool {
	for k, v := range want {
		if have[k] != v {
			return false
		}
	}
	return true
}

// Search implements platform.Secrets.
func (s *Secrets) Search(_ context.Context, attrs map[string]string) ([]map[string]string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.unavailable {
		return nil, errors.New(platform.TagSecureStorageUnavailable, "the test made the store unavailable", "platform", "test")
	}
	if s.locked {
		return nil, errors.New(platform.TagSecureStorageLocked, "the test locked the store", "platform", "test")
	}
	var out []map[string]string
	for _, it := range s.items {
		if secretsMatch(it.Attributes, attrs) {
			out = append(out, maps.Clone(it.Attributes))
		}
	}
	return out, nil
}

// Get implements platform.Secrets.
func (s *Secrets) Get(_ context.Context, attrs map[string]string) ([]byte, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.unavailable {
		return nil, false, errors.New(platform.TagSecureStorageUnavailable, "the test made the store unavailable", "platform", "test")
	}
	if s.locked {
		return nil, false, errors.New(platform.TagSecureStorageLocked, "the test locked the store", "platform", "test")
	}
	for _, it := range s.items {
		if secretsMatch(it.Attributes, attrs) {
			return slices.Clone(it.Secret), true, nil
		}
	}
	return nil, false, nil
}

// Put implements platform.Secrets.
func (s *Secrets) Put(_ context.Context, attrs map[string]string, label string, secret []byte) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.unavailable {
		return errors.New(platform.TagSecureStorageUnavailable, "the test made the store unavailable", "platform", "test")
	}
	if s.locked {
		return errors.New(platform.TagSecureStorageLocked, "the test locked the store", "platform", "test")
	}
	item := SecretItem{Attributes: maps.Clone(attrs), Label: label, Secret: slices.Clone(secret)}
	for i, it := range s.items {
		if maps.Equal(it.Attributes, attrs) {
			s.items[i] = item
			return nil
		}
	}
	s.items = append(s.items, item)
	return nil
}

// Delete implements platform.Secrets.
func (s *Secrets) Delete(_ context.Context, attrs map[string]string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.unavailable {
		return errors.New(platform.TagSecureStorageUnavailable, "the test made the store unavailable", "platform", "test")
	}
	if s.locked {
		return errors.New(platform.TagSecureStorageLocked, "the test locked the store", "platform", "test")
	}
	s.items = slices.DeleteFunc(s.items, func(it SecretItem) bool { return secretsMatch(it.Attributes, attrs) })
	return nil
}
