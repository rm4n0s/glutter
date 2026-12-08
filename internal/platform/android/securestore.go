package android

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"slices"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/glutter/internal/platform"
)

// The operations of the activity's command call for the secret store (step 81.2), done by SecureStore.java on a thread of its own;
// the answers come back in Native.desktopResult (prefs.go has 32 to 34). A is the number of the request; the text is fields, as
// prefs.go encodes them. The answer's code is answerOK, or answerFailed with the reason (the name of a Java exception, never a value)
// as its text.
const (
	// opSecretNames has no fields; the answer's fields are the names of the entries.
	opSecretNames = 35
	// opSecretGet has the name; the answer's fields are "1" and the value in Base64, or "0" when there is none (an entry that
	// cannot be decrypted, because the Keystore's key was lost or the entry came from another phone, is removed and is none).
	opSecretGet = 36
	// opSecretPut has the name and the value in Base64.
	opSecretPut = 37
	// opSecretDelete has the names.
	opSecretDelete = 38
)

// Secrets is the secret store of an Android app: entries of the SharedPreferences glutter_secure_storage, each encrypted by the Java
// side with an AES-256-GCM key of the Android Keystore. An entry's name is its attributes as JSON, with the names in order (what
// encoding/json makes of a map), and the Go side finds the entries whose attributes include those asked for. The label is not kept:
// Android has no tool that shows the items.
//
// Flutter: no counterpart (flutter_secure_storage_android FlutterSecureStoragePlugin)
type Secrets struct {
	b *bridge
	h host
}

var _ platform.Secrets = (*Secrets)(nil)

// Platform implements platform.Secrets.
func (s *Secrets) Platform() string { return "android" }

// entryName is the name of the entry with exactly these attributes.
func entryName(attrs map[string]string) string {
	raw, _ := json.Marshal(attrs) // a map of strings always encodes
	return string(raw)
}

// entryAttrs reads an entry's name back into its attributes; ok is false for a name that this store did not make.
func entryAttrs(name string) (map[string]string, bool) {
	var attrs map[string]string
	if err := json.Unmarshal([]byte(name), &attrs); err != nil || attrs == nil {
		return nil, false
	}
	return attrs, true
}

func attrsInclude(have, want map[string]string) bool {
	for k, v := range want {
		if got, ok := have[k]; !ok || got != v {
			return false
		}
	}
	return true
}

// matching returns the names of the entries whose attributes include attrs, in order, with their attributes.
func (s *Secrets) matching(ctx context.Context, attrs map[string]string) ([]string, []map[string]string, error) {
	ans, err := s.b.linkOf(s.h).call(ctx, command{Op: opSecretNames})
	if err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			// The wait ended with ctx: the cancellation stays the cause of the error.
			return nil, nil, errors.NewErr(platform.TagSecureStorageUnavailable, ctxErr).
				SetMetadata("platform", "android", "reason", err.Error())
		}
		// The link's error is the activity's refusal, a plain reason: it is kept as the metadata "reason".
		return nil, nil, errors.New(platform.TagSecureStorageUnavailable, "the activity did not list the secrets",
			"platform", "android", "reason", err.Error())
	}
	if ans.code != answerOK {
		return nil, nil, errors.New(platform.TagSecureStorageFailed, "the secrets could not be listed", "platform", "android",
			"reason", ans.text)
	}
	names, ok := splitFields(ans.text)
	if !ok {
		return nil, nil, errors.New(platform.TagSecureStorageFailed, "the answer of the activity is cut short", "platform", "android",
			"reason", "answer", "length", len(ans.text))
	}
	slices.Sort(names)
	var out []string
	var found []map[string]string
	for _, name := range names {
		if a, ok := entryAttrs(name); ok && attrsInclude(a, attrs) {
			out = append(out, name)
			found = append(found, a)
		}
	}
	return out, found, nil
}

// Search implements platform.Secrets.
func (s *Secrets) Search(ctx context.Context, attrs map[string]string) ([]map[string]string, error) {
	_, found, err := s.matching(ctx, attrs)
	return found, err
}

// Get implements platform.Secrets.
func (s *Secrets) Get(ctx context.Context, attrs map[string]string) ([]byte, bool, error) {
	names, _, err := s.matching(ctx, attrs)
	if err != nil || len(names) == 0 {
		return nil, false, err
	}
	return s.get(ctx, names[0])
}

// get reads the value of one entry.
func (s *Secrets) get(ctx context.Context, name string) ([]byte, bool, error) {
	ans, err := s.b.linkOf(s.h).call(ctx, command{Op: opSecretGet, S: string(appendFields(nil, name))})
	if err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return nil, false, errors.NewErr(platform.TagSecureStorageUnavailable, ctxErr).
				SetMetadata("platform", "android", "reason", err.Error())
		}
		return nil, false, errors.New(platform.TagSecureStorageUnavailable, "the activity did not read the secret",
			"platform", "android", "reason", err.Error())
	}
	if ans.code != answerOK {
		return nil, false, errors.New(platform.TagSecureStorageFailed, "the secret could not be read", "platform", "android",
			"reason", ans.text)
	}
	f, ok := splitFields(ans.text)
	switch {
	case ok && len(f) == 1 && f[0] == "0":
		return nil, false, nil
	case ok && len(f) == 2 && f[0] == "1":
		value, err := base64.StdEncoding.DecodeString(f[1])
		if err != nil {
			// The error of the decoder names a position, not a byte of the value.
			return nil, false, errors.NewErr(platform.TagSecureStorageFailed, err).
				SetMetadata("platform", "android", "reason", "answer")
		}
		return value, true, nil
	}
	return nil, false, errors.New(platform.TagSecureStorageFailed, "the answer of the activity is not a secret", "platform", "android",
		"reason", "answer", "length", len(ans.text))
}

// Put implements platform.Secrets.
func (s *Secrets) Put(ctx context.Context, attrs map[string]string, _ string, secret []byte) error {
	text := string(appendFields(nil, entryName(attrs), base64.StdEncoding.EncodeToString(secret)))
	ans, err := s.b.linkOf(s.h).call(ctx, command{Op: opSecretPut, S: text})
	if err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return errors.NewErr(platform.TagSecureStorageUnavailable, ctxErr).SetMetadata("platform", "android", "reason", err.Error())
		}
		return errors.New(platform.TagSecureStorageUnavailable, "the activity did not keep the secret", "platform", "android",
			"reason", err.Error())
	}
	if ans.code != answerOK {
		return errors.New(platform.TagSecureStorageFailed, "the secret could not be kept", "platform", "android", "reason", ans.text)
	}
	return nil
}

// Delete implements platform.Secrets.
func (s *Secrets) Delete(ctx context.Context, attrs map[string]string) error {
	names, _, err := s.matching(ctx, attrs)
	if err != nil || len(names) == 0 {
		return err
	}
	ans, err := s.b.linkOf(s.h).call(ctx, command{Op: opSecretDelete, S: string(appendFields(nil, names...))})
	if err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return errors.NewErr(platform.TagSecureStorageUnavailable, ctxErr).SetMetadata("platform", "android", "reason", err.Error())
		}
		return errors.New(platform.TagSecureStorageUnavailable, "the activity did not delete the secrets", "platform", "android",
			"reason", err.Error())
	}
	if ans.code != answerOK {
		return errors.New(platform.TagSecureStorageFailed, "the secrets could not be deleted", "platform", "android",
			"reason", ans.text)
	}
	return nil
}
