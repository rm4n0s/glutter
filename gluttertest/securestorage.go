package gluttertest

import "github.com/rm4n0s/glutter/internal/platform/fake"

// TestSecureStorage is the secret store of the test platform (step 81.1): package securestorage keeps its items in memory, and a test
// reads what the app kept, or makes the store unavailable or locked.
//
// Flutter: no counterpart
type TestSecureStorage struct {
	s *fake.Secrets
}

// SecretItem is an item of the test platform's secret store: the attributes that package securestorage gave it (application, and
// key, or service and username), its label and its secret.
//
// Flutter: no counterpart
type SecretItem struct {
	// Attributes are the item's attributes.
	Attributes map[string]string
	// Label is the item's label, as the system's tool would show it.
	Label string
	// Secret is the item's secret.
	Secret string
}

// SecureStorage returns the secret store of the tester.
//
// Flutter: no counterpart
func (t *Tester) SecureStorage() *TestSecureStorage { return &TestSecureStorage{s: t.secretsvc} }

// Items returns the items of the store, in the order they were made.
//
// Flutter: no counterpart
func (s *TestSecureStorage) Items() []SecretItem {
	items := s.s.Items()
	out := make([]SecretItem, len(items))
	for i, it := range items {
		out[i] = SecretItem{Attributes: it.Attributes, Label: it.Label, Secret: string(it.Secret)}
	}
	return out
}

// SetUnavailable makes every call of the app fail with SecureStorageUnavailable, as on the web or a Linux session without a Secret
// Service, or work again.
//
// Flutter: no counterpart
func (s *TestSecureStorage) SetUnavailable(unavailable bool) { s.s.SetUnavailable(unavailable) }

// SetLocked makes every call of the app fail with SecureStorageLocked, as a store whose user closed the prompt that unlocks it, or
// work again.
//
// Flutter: no counterpart
func (s *TestSecureStorage) SetLocked(locked bool) { s.s.SetLocked(locked) }
