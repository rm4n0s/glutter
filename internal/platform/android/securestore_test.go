package android

import (
	"context"
	"encoding/base64"
	"maps"
	"reflect"
	"testing"
	"time"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/glutter/internal/platform"
)

// answerEach plays the main thread for a call that sends several commands: it answers the n-th command with answers[n].
func answerEach(t *testing.T, b *bridge, h *fakeHost, answers []struct {
	code int
	text string
}) []command {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for done := 0; done < len(answers); {
		cmds := h.sentCommands()
		if len(cmds) > done {
			b.desktopResult(int(cmds[done].A), answers[done].code, answers[done].text)
			done++
			continue
		}
		if time.Now().After(deadline) {
			t.Fatalf("%d commands were sent, want %d", len(cmds), len(answers))
		}
		time.Sleep(time.Millisecond)
	}
	return h.sentCommands()
}

type answer = struct {
	code int
	text string
}

// secretsCall runs fn while the test answers its commands in turn.
func secretsCall(t *testing.T, answers []answer, fn func(s *Secrets) error) ([]command, error) {
	t.Helper()
	b, h := newBridge(), newFakeHost()
	got := make(chan error, 1)
	go func() { got <- fn(&Secrets{b: b, h: h}) }()
	cmds := answerEach(t, b, h, answers)
	return cmds, <-got
}

func TestSecureStorageEntryNames(t *testing.T) {
	for _, attrs := range []map[string]string{
		{"application": "app", "key": "token"},
		{"username": "ada", "application": "app", "service": "mail \"x\"/é"},
	} {
		name := entryName(attrs)
		back, ok := entryAttrs(name)
		if !ok || !maps.Equal(back, attrs) {
			t.Errorf("entryAttrs(%q) = %v, %v", name, back, ok)
		}
	}
	if got := entryName(map[string]string{"key": "k", "application": "a"}); got != `{"application":"a","key":"k"}` {
		t.Errorf("the name is %s, want the attributes in order", got)
	}
	for _, bad := range []string{"", "x", "[1]", "null", `{"a":1}`} {
		if _, ok := entryAttrs(bad); ok {
			t.Errorf("entryAttrs(%q) was taken", bad)
		}
	}
}

// TestSecureStorageOperations checks the commands of each call and how the answers are read.
func TestSecureStorageOperations(t *testing.T) {
	ctx := context.Background()
	token := entryName(map[string]string{"application": "app", "key": "token"})
	ada := entryName(map[string]string{"application": "app", "service": "mail", "username": "ada"})
	other := entryName(map[string]string{"application": "other", "key": "token"})
	names := answer{answerOK, string(appendFields(nil, ada, other, token, "not json"))}
	b64 := base64.StdEncoding.EncodeToString

	var found []map[string]string
	cmds, err := secretsCall(t, []answer{names}, func(s *Secrets) error {
		var err error
		found, err = s.Search(ctx, map[string]string{"application": "app"})
		return err
	})
	if err != nil || cmds[0].Op != opSecretNames || len(found) != 2 || found[0]["key"] != "token" || found[1]["username"] != "ada" {
		t.Errorf("Search: %v %v %v", cmds, found, err)
	}

	var value []byte
	var ok bool
	cmds, err = secretsCall(t, []answer{names, {answerOK, string(appendFields(nil, "1", b64([]byte("κωδικός"))))}},
		func(s *Secrets) error {
			var err error
			value, ok, err = s.Get(ctx, map[string]string{"application": "app", "key": "token"})
			return err
		})
	if f, _ := splitFields(cmds[1].S); err != nil || !ok || string(value) != "κωδικός" || cmds[1].Op != opSecretGet ||
		!reflect.DeepEqual(f, []string{token}) {
		t.Errorf("Get: %v %q %v %v", cmds, value, ok, err)
	}

	cmds, err = secretsCall(t, []answer{names, {answerOK, string(appendFields(nil, "0"))}}, func(s *Secrets) error {
		var err error
		value, ok, err = s.Get(ctx, map[string]string{"application": "app", "key": "token"})
		return err
	})
	if err != nil || ok || len(cmds) != 2 {
		t.Errorf("Get of an entry that could not be decrypted: %v %v %v", cmds, ok, err)
	}

	_, err = secretsCall(t, []answer{names}, func(s *Secrets) error {
		var err error
		value, ok, err = s.Get(ctx, map[string]string{"application": "app", "key": "none"})
		return err
	})
	if err != nil || ok {
		t.Errorf("Get of none: %v %v", ok, err)
	}

	cmds, err = secretsCall(t, []answer{{answerOK, ""}}, func(s *Secrets) error {
		return s.Put(ctx, map[string]string{"application": "app", "key": "token"}, "label", []byte{0, 1, 255})
	})
	if f, _ := splitFields(cmds[0].S); err != nil || cmds[0].Op != opSecretPut || !reflect.DeepEqual(f, []string{token, "AAH/"}) {
		t.Errorf("Put: %v %v", cmds, err)
	}

	cmds, err = secretsCall(t, []answer{names, {answerOK, ""}}, func(s *Secrets) error {
		return s.Delete(ctx, map[string]string{"application": "app"})
	})
	if f, _ := splitFields(cmds[1].S); err != nil || cmds[1].Op != opSecretDelete || !reflect.DeepEqual(f, []string{token, ada}) {
		t.Errorf("Delete: %v %v", cmds, err)
	}
	cmds, err = secretsCall(t, []answer{names}, func(s *Secrets) error {
		return s.Delete(ctx, map[string]string{"application": "nobody"})
	})
	if err != nil || len(cmds) != 1 {
		t.Errorf("Delete of none sends a delete: %v %v", cmds, err)
	}
}

func TestSecureStorageErrors(t *testing.T) {
	ctx := context.Background()
	token := entryName(map[string]string{"application": "app", "key": "token"})
	names := answer{answerOK, string(appendFields(nil, token))}
	get := func(s *Secrets) error {
		_, _, err := s.Get(ctx, map[string]string{"application": "app", "key": "token"})
		return err
	}
	tests := []struct {
		name    string
		answers []answer
		fn      func(s *Secrets) error
		route   string
	}{
		{"the names cannot be listed", []answer{{answerFailed, "java.lang.IllegalStateException"}}, get,
			"Secrets.Get->Secrets.matching.SecureStorageFailed"},
		{"a list cut short", []answer{{answerOK, "\x00\x00"}}, get, "Secrets.Get->Secrets.matching.SecureStorageFailed"},
		{"the Keystore fails", []answer{names, {answerFailed, "java.security.KeyStoreException"}}, get,
			"Secrets.Get->Secrets.get.SecureStorageFailed"},
		{"an answer that is not a secret", []answer{names, {answerOK, string(appendFields(nil, "2"))}}, get,
			"Secrets.Get->Secrets.get.SecureStorageFailed"},
		{"a value that is not Base64", []answer{names, {answerOK, string(appendFields(nil, "1", "!!"))}}, get,
			"Secrets.Get->Secrets.get.SecureStorageFailed"},
		{"a value that cannot be kept", []answer{{answerFailed, "SharedPreferences could not write its file"}}, func(s *Secrets) error {
			return s.Put(ctx, map[string]string{"application": "app", "key": "k"}, "l", []byte("hunter2"))
		}, "Secrets.Put.SecureStorageFailed"},
		{"a delete that fails", []answer{names, {answerFailed, "disk full"}}, func(s *Secrets) error {
			return s.Delete(ctx, map[string]string{"application": "app"})
		}, "Secrets.Delete.SecureStorageFailed"},
		{"a search that fails", []answer{{answerFailed, "x"}}, func(s *Secrets) error {
			_, err := s.Search(ctx, map[string]string{"application": "app"})
			return err
		}, "Secrets.Search->Secrets.matching.SecureStorageFailed"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := secretsCall(t, tt.answers, tt.fn)
			appErr, ok := errors.FromError(err)
			if !ok {
				t.Fatalf("expected *errors.Error, got %T: %v", err, err)
			}
			if !appErr.HasRoute(tt.route) {
				t.Errorf("unexpected failure path: %s", appErr.Route())
			}
			if appErr.Metadata["platform"] != "android" {
				t.Errorf("metadata %v", appErr.Metadata)
			}
		})
	}
	t.Run("the context ends", func(t *testing.T) {
		cctx, cancel := context.WithCancel(ctx)
		cancel()
		err := (&Secrets{b: newBridge(), h: newFakeHost()}).Put(cctx, map[string]string{"application": "a", "key": "k"}, "", nil)
		if appErr, ok := errors.FromError(err); !ok || appErr.Tag != platform.TagSecureStorageUnavailable || !errors.Is(err, context.Canceled) {
			t.Errorf("unexpected failure: %v", err)
		}
	})
}
