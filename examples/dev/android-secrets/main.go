// Command android-secrets is a development example (step 81.2): it keeps a value and two credentials with package securestorage and
// logs what it finds, so that the emulator test (TestAndroidSecureStorageKeepsAcrossARestart), and from step 86.1 the macOS and
// Simulator tests (TestMacOSSecureStorageKeepsAcrossARestart, TestIOSSecureStorageKeepsAcrossARestart), can check that they are kept across a
// restart, updated and deleted, and that an entry that cannot be decrypted is dropped. It uses the public API only and runs on every
// platform. Its values are test values: an app never logs a secret.
//
// GLUTTER_SECRETS_PHASE says what it does:
//
//	write   writes the value "token" and the credentials of ada and bob at "mail", and logs "secrets written"
//	update  logs what it finds, then saves a new password for ada, deletes bob and "token", and logs "secrets updated"
//	read    logs what it finds and "secrets done"
//	clear   deletes every value and credential of the app and logs "secrets cleared" (the Keychain of a Mac outlives the app)
//
// The log lines (the default logger's, so "INFO " comes first):
//
//	secrets value key=<key> value=<value>
//	secrets credential service=<service> username=<username> password=<password>
//	secrets written|updated|cleared|done err=<tag or none>
//
// Run it on a device or the emulator with:
//
//	go run ./cmd/glutter-android run ./examples/dev/android-secrets
package main

import (
	"context"
	"log"
	"log/slog"
	"os"
	"slices"

	"github.com/rm4n0s/errors"
	m "github.com/rm4n0s/glutter/material"
	"github.com/rm4n0s/glutter/securestorage"
)

func main() {
	err := m.RunApp(m.NewMaterialApp(m.MaterialAppOpts{
		DebugShowCheckedModeBanner: m.Some(false),
		Home:                       &page{StatefulWidget: m.NewStatefulWidgetBase()},
	}), m.RunAppOpts{AppID: "dev.glutter.androidsecrets", Window: m.WindowConfig{Title: "Android secrets", Size: m.Size{Width: 480, Height: 640}}})
	if err != nil {
		log.Fatal(err)
	}
}

type page struct{ m.StatefulWidget }

func (p *page) CreateState() m.State { return &pageState{} }

type pageState struct {
	m.StateOf[*page]
	lines []string
}

// logAll logs every value and credential of the app, and returns them as lines for the page.
func logAll(ctx context.Context, s *securestorage.SecureStorage) ([]string, error) {
	var lines []string
	values, err := s.ReadAll(ctx)
	if err != nil {
		return nil, err
	}
	keys := make([]string, 0, len(values))
	for k := range values {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	for _, k := range keys {
		slog.Info("secrets value", "key", k, "value", values[k])
		lines = append(lines, k+" = "+values[k])
	}
	creds, err := s.Credentials(ctx, "")
	if err != nil {
		return nil, err
	}
	for _, c := range creds {
		full, ok, err := s.ReadCredential(ctx, c.Service, c.Username)
		if err != nil {
			return nil, err
		}
		if ok {
			slog.Info("secrets credential", "service", full.Service, "username", full.Username, "password", full.Password)
			lines = append(lines, full.Service+" "+full.Username)
		}
	}
	return lines, nil
}

func (s *pageState) InitState() {
	store := securestorage.Of(s.Context())
	phase := os.Getenv("GLUTTER_SECRETS_PHASE")
	var lines []string
	s.GoErr(func(ctx context.Context) error {
		switch phase {
		case "write":
			for _, err := range []error{
				store.Write(ctx, "token", "t0k3n κ"),
				store.SaveCredential(ctx, securestorage.Credential{Service: "mail", Username: "ada", Password: "pa55 word"}),
				store.SaveCredential(ctx, securestorage.Credential{Service: "mail", Username: "bob", Password: "b0b"}),
			} {
				if err != nil {
					return err
				}
			}
			return nil
		case "update":
			var err error
			if lines, err = logAll(ctx, store); err != nil {
				return err
			}
			for _, err := range []error{
				store.SaveCredential(ctx, securestorage.Credential{Service: "mail", Username: "ada", Password: "new pass"}),
				store.DeleteCredential(ctx, "mail", "bob"),
				store.Delete(ctx, "token"),
			} {
				if err != nil {
					return err
				}
			}
			return nil
		case "clear":
			if err := store.DeleteAll(ctx); err != nil {
				return err
			}
			creds, err := store.Credentials(ctx, "")
			if err != nil {
				return err
			}
			for _, c := range creds {
				if err := store.DeleteCredential(ctx, c.Service, c.Username); err != nil {
					return err
				}
			}
			return nil
		}
		var err error
		lines, err = logAll(ctx, store)
		return err
	}, func(err error) {
		msg := map[string]string{"write": "secrets written", "update": "secrets updated", "clear": "secrets cleared"}[phase]
		if msg == "" {
			msg = "secrets done"
		}
		slog.Info(msg, "err", tagOf(err))
		s.SetState(func() { s.lines = lines })
	})
}

// tagOf is the tag of the error, "none" for no error.
func tagOf(err error) string {
	if err == nil {
		return "none"
	}
	if e, ok := errors.FromError(err); ok {
		return e.Tag
	}
	return "untagged"
}

func (s *pageState) Build(bc m.BuildContext) m.Widget {
	children := make([]m.Widget, 0, len(s.lines))
	for _, l := range s.lines {
		children = append(children, m.NewText(l))
	}
	return m.NewScaffold(m.ScaffoldOpts{
		AppBar: m.NewAppBar(m.AppBarOpts{Title: m.NewText("Secrets")}),
		Body:   m.NewPadding(m.NewEdgeInsetsAll(16), m.NewColumn(children)),
	})
}
