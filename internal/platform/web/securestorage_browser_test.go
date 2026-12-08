//go:build glutter_browser

package web_test

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/glutter/internal/platform"
	"github.com/rm4n0s/glutter/internal/webtest"
	"github.com/rm4n0s/glutter/internal/webtool"
)

// The secrets test builds internal/platform/web/secrettest, which calls every method of package securestorage in the page (step
// 81.3): a page keeps no secret.

var (
	secretsOnce sync.Once
	secretsDir  string
	secretsErr  error
)

func secretsSite(t *testing.T) string {
	t.Helper()
	secretsOnce.Do(func() {
		if secretsDir, secretsErr = os.MkdirTemp("", "glutter-web-secrettest-"); secretsErr != nil {
			return
		}
		_, secretsErr = webtool.Build(context.Background(), webtool.BuildOptions{
			Debug:   true,
			Package: "./internal/platform/web/secrettest", Dir: webtest.ModuleRoot(t), OutDir: secretsDir,
		})
	})
	if secretsErr != nil {
		t.Fatalf("building the secrets test app for the web: %v", secretsErr)
	}
	return secretsDir
}

func cleanupSecretsSite() {
	if secretsDir != "" {
		_ = os.RemoveAll(secretsDir) // a temporary directory: a leftover is harmless
	}
}

// TestBrowserSecureStorage: every call of securestorage in a page fails with SecureStorageUnavailable, and nothing is written to
// the page's storage instead.
func TestBrowserSecureStorage(t *testing.T) {
	webtest.EachBrowser(t, func(t *testing.T, b webtest.Browser) {
		ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
		defer cancel()
		res, err := webtest.Await(ctx, webtest.ShotOptions{Dir: secretsSite(t), Browser: b, Width: 320, Height: 240}, "secrets")
		if err != nil {
			if appErr, ok := errors.FromError(err); ok {
				t.Fatalf("Await in %s: %v\nmetadata: %v", b, err, appErr.Metadata)
			}
			t.Fatalf("Await in %s: %v", b, err)
		}
		var o struct {
			Errors map[string][2]string `json:"errors"`
			Before [2]int               `json:"before"`
			After  [2]int               `json:"after"`
			Fail   string               `json:"fail"`
		}
		if err := json.Unmarshal(res.Data, &o); err != nil {
			t.Fatalf("the result is not the observations: %v\n%s", err, res.Data)
		}
		if o.Fail != "" {
			t.Fatalf("the app failed: %s", o.Fail)
		}
		calls := map[string]string{
			"Write": "SecureStorage.Write->UnavailableSecrets.Put", "Read": "SecureStorage.Read->UnavailableSecrets.Get",
			"ContainsKey": "SecureStorage.ContainsKey->UnavailableSecrets.Search", "Delete": "SecureStorage.Delete->UnavailableSecrets.Delete",
			"ReadAll":          "SecureStorage.ReadAll->SecureStorage.keys->UnavailableSecrets.Search",
			"DeleteAll":        "SecureStorage.DeleteAll->SecureStorage.keys->UnavailableSecrets.Search",
			"SaveCredential":   "SecureStorage.SaveCredential->UnavailableSecrets.Put",
			"ReadCredential":   "SecureStorage.ReadCredential->UnavailableSecrets.Get",
			"Credentials":      "SecureStorage.Credentials->UnavailableSecrets.Search",
			"DeleteCredential": "SecureStorage.DeleteCredential->UnavailableSecrets.Delete",
		}
		for call, route := range calls {
			got := o.Errors[call]
			if got[0] != platform.TagSecureStorageUnavailable || !strings.Contains(got[1], route+"."+platform.TagSecureStorageUnavailable) {
				t.Errorf("%s: tag %q route %q, want %s", call, got[0], got[1], route)
			}
		}
		if o.After != o.Before {
			t.Errorf("the page's storage went from %v to %v items", o.Before, o.After)
		}
	})
}
