package fakebus

import (
	"testing"

	godbus "github.com/godbus/dbus/v5"
	"github.com/rm4n0s/errors"
)

// pinger is an object whose table the tests change.
type pinger struct{ table func(p pinger) map[string]any }

func (pinger) Ping(s string) (string, *godbus.Error) { return s, nil }
func (pinger) Stop() *godbus.Error                   { return nil }

// Helper is not served: its last result is not a *godbus.Error.
func (pinger) Helper() int { return 1 }

func (p pinger) DBusMethods() map[string]any { return p.table(p) }

// TestExportChecksTheMethodTable: an object's table must have every method that godbus would serve of
// the object itself, and only functions; Invoke calls what the table names.
func TestExportChecksTheMethodTable(t *testing.T) {
	tests := []struct {
		name    string
		table   func(p pinger) map[string]any
		missing string // the metadata of the failure; empty when Export succeeds
	}{
		{"every method", func(p pinger) map[string]any { return map[string]any{"Ping": p.Ping, "Stop": p.Stop} }, ""},
		{"a method left out", func(p pinger) map[string]any { return map[string]any{"Ping": p.Ping} }, "Stop"},
		{"an entry that is no function", func(p pinger) map[string]any {
			return map[string]any{"Ping": p.Ping, "Stop": p.Stop, "Name": "x"}
		}, "Name (not a function)"},
		{"no table", func(pinger) map[string]any { return nil }, "Ping Stop"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := New(":1.1")
			err := b.Export(pinger{tt.table}, "/p", "dev.glutter.Ping")
			if tt.missing == "" {
				if err != nil {
					t.Fatal(err)
				}
				reply, err := b.Invoke("/p", "dev.glutter.Ping", "Ping", "hi")
				if err != nil || len(reply) != 1 || reply[0] != "hi" {
					t.Errorf("Invoke of Ping: %v, %v", reply, err)
				}
				if _, err := b.Invoke("/p", "dev.glutter.Ping", "Helper"); err == nil {
					t.Error("Invoke of a method that is not in the table succeeded")
				}
				return
			}
			appErr, ok := errors.FromError(err)
			if !ok {
				t.Fatalf("expected *errors.Error, got %T (%v)", err, err)
			}
			if !appErr.HasRoute("Bus.Export.FakeBusMethodsMissing") {
				t.Errorf("unexpected failure path: %s", appErr.Route())
			}
			if got := appErr.Metadata["methods"]; got != tt.missing {
				t.Errorf("methods %q, want %q", got, tt.missing)
			}
			if b.Exported("/p", "dev.glutter.Ping") {
				t.Error("an object with a wrong table was exported")
			}
		})
	}
}
