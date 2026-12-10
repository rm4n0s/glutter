package main

import (
	"context"
	"testing"
	"time"

	"github.com/rm4n0s/glutter/foundation"
	"github.com/rm4n0s/glutter/gluttertest"
	m "github.com/rm4n0s/glutter/material"
	"github.com/rm4n0s/glutter/securestorage"
)

// useLinux makes the framework behave as on the Linux desktop, which the example is for: the tests default to Android.
func useLinux(t *testing.T) {
	t.Helper()
	if !foundation.DebugMode {
		t.Skip("the platform override is a debug-only feature")
	}
	foundation.SetDebugDefaultTargetPlatformOverride(foundation.Some(foundation.TargetPlatformLinux))
	t.Cleanup(func() { foundation.SetDebugDefaultTargetPlatformOverride(foundation.None[foundation.TargetPlatform]()) })
}

func pageState(ts *gluttertest.Tester) *passwordsState {
	return gluttertest.StateOf[*passwordsState](ts, gluttertest.ByType[*PasswordsPage]())
}

// settle pumps frames until done says that the work the page handed to a goroutine is back on the UI thread.
func settle(t *testing.T, ts *gluttertest.Tester, what string, done func() bool) {
	t.Helper()
	for range 300 {
		ts.Pump(10 * time.Millisecond)
		if done() {
			// The work came back during this frame and set the state: one more frame builds what it changed.
			ts.Pump()
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatalf("%s did not happen", what)
}

// newTester pumps the app over the tester's secret store, with these accounts saved before the page reads them.
func newTester(t *testing.T, accounts ...securestorage.Credential) *gluttertest.Tester {
	t.Helper()
	useLinux(t)
	ts := gluttertest.New(t, gluttertest.Opts{Size: m.Size{Width: 480, Height: 560}})
	ts.PumpWidget(NewPasswordsApp())
	s := pageState(ts)
	settle(t, ts, "the first load", func() bool { return s.status != statusLoading })
	store := securestorage.Of(s.Context())
	for _, c := range accounts {
		if err := store.SaveCredential(context.Background(), c); err != nil {
			t.Fatal(err)
		}
	}
	if len(accounts) > 0 {
		s.load()
		settle(t, ts, "the load of the accounts", func() bool { return len(s.accounts) == len(accounts) })
	}
	return ts
}

// stored is the tester's store as "service/username=password" items.
func stored(ts *gluttertest.Tester) map[string]string {
	out := map[string]string{}
	for _, it := range ts.SecureStorage().Items() {
		out[it.Attributes["service"]+"/"+it.Attributes["username"]] = it.Secret
	}
	return out
}

var (
	mail = securestorage.Credential{Service: "mail", Username: "ada", Password: "pa55 word"}
	git  = securestorage.Credential{Service: "git", Username: "ada", Password: "t0k3n"}
)

func TestShowsTheAccountsWithTheirPasswordsHidden(t *testing.T) {
	ts := newTester(t, mail, git)
	for _, tt := range []struct {
		what string
		f    gluttertest.Finder
		want int
	}{
		{"the services", gluttertest.ByText("mail"), 1},
		{"the other service", gluttertest.ByText("git"), 1},
		{"the hidden passwords", gluttertest.ByText("ada\n••••••••"), 2},
		{"a password in the clear", gluttertest.ByTextContaining("pa55"), 0},
		{"the show buttons", gluttertest.ByTooltip("Show the password"), 2},
		{"the edit buttons", gluttertest.ByTooltip("Edit"), 2},
		{"the delete buttons", gluttertest.ByTooltip("Delete"), 2},
		{"the add button", gluttertest.ByTooltip("Add an account"), 1},
	} {
		if n := ts.Count(tt.f); n != tt.want {
			t.Errorf("%s: %d, want %d", tt.what, n, tt.want)
		}
	}
	// The accounts are in the order of their services.
	if s := pageState(ts); s.accounts[0].Service != "git" || s.accounts[0].Password != "" {
		t.Errorf("the first account is %+v, want git without its password", s.accounts[0])
	}
}

func TestShowsAndHidesAPassword(t *testing.T) {
	ts := newTester(t, mail)
	ts.Tap(gluttertest.ByTooltip("Show the password"))
	settle(t, ts, "the password shown", func() bool { return ts.Count(gluttertest.ByText("ada\npa55 word")) == 1 })
	ts.Tap(gluttertest.ByTooltip("Hide the password"))
	ts.Pump()
	if n := ts.Count(gluttertest.ByText("ada\n••••••••")); n != 1 {
		t.Errorf("the password is not hidden again (%d)", n)
	}
}

// fillDialog types into the three fields of the dialog and saves it.
func fillDialog(t *testing.T, ts *gluttertest.Tester, service, username, password string) {
	t.Helper()
	ts.PumpAndSettle()
	fields := gluttertest.ByType[*m.TextField]()
	if n := ts.Count(fields); n != 3 {
		t.Fatalf("the dialog has %d fields, want 3", n)
	}
	ts.EnterText(gluttertest.At(fields, 0), service)
	ts.EnterText(gluttertest.At(fields, 1), username)
	ts.EnterText(gluttertest.At(fields, 2), password)
	ts.Tap(gluttertest.ByText("Save"))
}

func TestAddsEditsAndDeletesAnAccount(t *testing.T) {
	ts := newTester(t)
	if n := ts.Count(gluttertest.ByTextContaining("No accounts yet")); n != 1 {
		t.Errorf("the empty list has no hint (%d)", n)
	}
	ts.Tap(gluttertest.ByTooltip("Add an account"))
	fillDialog(t, ts, "mail", "ada", "first")
	settle(t, ts, "the account added", func() bool { return ts.Count(gluttertest.ByText("mail")) == 1 })
	if got := stored(ts); len(got) != 1 || got["mail/ada"] != "first" {
		t.Errorf("the store has %v", got)
	}

	// An edit that changes the username saves the new account and deletes the old one.
	ts.Tap(gluttertest.ByTooltip("Edit"))
	settle(t, ts, "the edit dialog", func() bool { return ts.Count(gluttertest.ByText("Edit the account")) == 1 })
	fillDialog(t, ts, "mail", "ada.l", "second")
	settle(t, ts, "the account edited", func() bool { return ts.Count(gluttertest.ByText("ada.l\n••••••••")) == 1 })
	if got := stored(ts); len(got) != 1 || got["mail/ada.l"] != "second" {
		t.Errorf("after the edit the store has %v", got)
	}

	ts.Tap(gluttertest.ByTooltip("Delete"))
	settle(t, ts, "the account deleted", func() bool { return ts.Count(gluttertest.ByTextContaining("No accounts yet")) == 1 })
	if got := stored(ts); len(got) != 0 {
		t.Errorf("after the delete the store has %v", got)
	}
}

func TestACancelledDialogSavesNothing(t *testing.T) {
	ts := newTester(t)
	ts.Tap(gluttertest.ByTooltip("Add an account"))
	ts.PumpAndSettle()
	ts.Tap(gluttertest.ByText("Cancel"))
	ts.PumpAndSettle()
	if got := stored(ts); len(got) != 0 {
		t.Errorf("the store has %v", got)
	}
}

func TestSaysWhenThereIsNoStore(t *testing.T) {
	tests := []struct {
		name      string
		set       func(s *gluttertest.TestSecureStorage)
		title     string
		tryAgain  int
		wantState status
	}{
		{"unavailable", func(s *gluttertest.TestSecureStorage) { s.SetUnavailable(true) }, "No secret store", 0, statusUnavailable},
		{"locked", func(s *gluttertest.TestSecureStorage) { s.SetLocked(true) }, "Locked", 1, statusLocked},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			useLinux(t)
			ts := gluttertest.New(t, gluttertest.Opts{Size: m.Size{Width: 480, Height: 560}})
			tt.set(ts.SecureStorage())
			ts.PumpWidget(NewPasswordsApp())
			s := pageState(ts)
			settle(t, ts, "the first load", func() bool { return s.status != statusLoading })
			ts.Pump()
			if s.status != tt.wantState {
				t.Errorf("status %d, want %d", s.status, tt.wantState)
			}
			for what, want := range map[string]int{tt.title: 1, "Try again": tt.tryAgain} {
				if n := ts.Count(gluttertest.ByText(what)); n != want {
					t.Errorf("%q: %d, want %d", what, n, want)
				}
			}
			if n := ts.Count(gluttertest.ByTooltip("Add an account")); n != 0 {
				t.Error("the add button is shown without a store")
			}
			if tt.tryAgain == 0 {
				return
			}
			// The user unlocks the store and tries again.
			ts.SecureStorage().SetLocked(false)
			ts.Tap(gluttertest.ByText("Try again"))
			settle(t, ts, "the list", func() bool { return s.status == statusReady })
		})
	}
}
