package android

import (
	"context"
	"encoding/binary"
	"slices"
	"testing"
	"time"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/glutter/internal/platform"
)

// encodeFolders is the answer of AppFolders.java for the fields.
func encodeFolders(fields ...string) string {
	var out []byte
	for _, f := range fields {
		out = binary.BigEndian.AppendUint32(out, uint32(len(f)))
		out = append(out, f...)
	}
	return string(out)
}

// answerFirst waits for the first command of the host and answers it through the bridge, as Native.desktopResult does.
func answerFirst(t *testing.T, b *bridge, h *fakeHost, code int, text string) command {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		if cmds := h.sentCommands(); len(cmds) > 0 {
			b.desktopResult(int(cmds[0].A), code, text)
			return cmds[0]
		}
		if time.Now().After(deadline) {
			t.Fatal("no command was sent")
		}
		time.Sleep(time.Millisecond)
	}
}

func TestPathsFolder(t *testing.T) {
	const pkg = "/data/user/0/io.example.app"
	const ext = "/storage/emulated/0/Android/data/io.example.app"
	full := encodeFolders(pkg+"/files", pkg+"/cache", pkg+"/app_flutter", ext+"/files", ext+"/files/Download", ext+"/cache",
		"/storage/1A2B-3C4D/Android/data/io.example.app/cache")
	unmounted := encodeFolders(pkg+"/files", pkg+"/cache", pkg+"/app_flutter", "", "")
	tests := []struct {
		name   string
		answer string
		folder platform.Folder
		want   []string
	}{
		{"temporary is the cache", full, platform.FolderTemporary, []string{pkg + "/cache"}},
		{"application support is the files folder", full, platform.FolderApplicationSupport, []string{pkg + "/files"}},
		{"documents is app_flutter", full, platform.FolderApplicationDocuments, []string{pkg + "/app_flutter"}},
		{"cache", full, platform.FolderApplicationCache, []string{pkg + "/cache"}},
		{"external storage", full, platform.FolderExternalStorage, []string{ext + "/files"}},
		{"downloads", full, platform.FolderDownloads, []string{ext + "/files/Download"}},
		{"external caches, one a volume", full, platform.FolderExternalCache,
			[]string{ext + "/cache", "/storage/1A2B-3C4D/Android/data/io.example.app/cache"}},
		{"no external cache without shared storage", unmounted, platform.FolderExternalCache, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b, h := newBridge(), newFakeHost()
			type result struct {
				dirs []string
				err  error
			}
			got := make(chan result, 1)
			go func() {
				dirs, err := (&Paths{b: b, h: h}).Folder(context.Background(), tt.folder)
				got <- result{dirs, err}
			}()
			if c := answerFirst(t, b, h, answerOK, tt.answer); c.Op != opFolders || c.A == 0 {
				t.Errorf("the command is %+v", c)
			}
			r := <-got
			if r.err != nil {
				t.Fatalf("Folder: %v", r.err)
			}
			if !slices.Equal(r.dirs, tt.want) {
				t.Errorf("Folder = %q, want %q", r.dirs, tt.want)
			}
		})
	}
}

func TestPathsFolderErrors(t *testing.T) {
	unmounted := encodeFolders("/f", "/c", "/d", "", "")
	tests := []struct {
		name   string
		code   int
		answer string
		folder platform.Folder
		// noCommand says that the call fails before it asks the main thread.
		noCommand bool
		meta      map[string]any
	}{
		{name: "Android has no library folder", folder: platform.FolderLibrary, noCommand: true,
			meta: map[string]any{"folder": "library", "platform": "android"}},
		{name: "the activity failed", code: answerFailed, answer: "no context", folder: platform.FolderApplicationSupport,
			meta: map[string]any{"folder": "applicationSupport", "reason": "no context"}},
		{name: "an answer cut short", code: answerOK, answer: encodeFolders("/f", "/c")[:9], folder: platform.FolderApplicationCache,
			meta: map[string]any{"folder": "applicationCache", "length": 9}},
		{name: "too few folders", code: answerOK, answer: encodeFolders("/f", "/c"), folder: platform.FolderApplicationCache,
			meta: map[string]any{"folder": "applicationCache"}},
		{name: "external storage is not mounted", code: answerOK, answer: unmounted, folder: platform.FolderExternalStorage,
			meta: map[string]any{"folder": "externalStorage"}},
		{name: "downloads is not mounted", code: answerOK, answer: unmounted, folder: platform.FolderDownloads,
			meta: map[string]any{"folder": "downloads"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b, h := newBridge(), newFakeHost()
			got := make(chan error, 1)
			go func() {
				_, err := (&Paths{b: b, h: h}).Folder(context.Background(), tt.folder)
				got <- err
			}()
			if !tt.noCommand {
				answerFirst(t, b, h, tt.code, tt.answer)
			}
			err := <-got
			appErr, ok := errors.FromError(err)
			if !ok {
				t.Fatalf("expected *errors.Error, got %T: %v", err, err)
			}
			if !appErr.HasRoute("Paths.Folder.PathUnavailable") {
				t.Errorf("unexpected failure path: %s", appErr.Route())
			}
			for k, v := range tt.meta {
				if appErr.Metadata[k] != v {
					t.Errorf("metadata %s = %v, want %v", k, appErr.Metadata[k], v)
				}
			}
		})
	}
}

// A call whose context ends while it waits for the main thread keeps the cancellation as the cause.
func TestPathsFolderContextEnds(t *testing.T) {
	b, h := newBridge(), newFakeHost()
	ctx, cancel := context.WithCancel(context.Background())
	got := make(chan error, 1)
	go func() {
		_, err := (&Paths{b: b, h: h}).Folder(ctx, platform.FolderApplicationSupport)
		got <- err
	}()
	deadline := time.Now().Add(5 * time.Second)
	for len(h.sentCommands()) == 0 {
		if time.Now().After(deadline) {
			t.Fatal("no command was sent")
		}
		time.Sleep(time.Millisecond)
	}
	cancel()
	err := <-got
	appErr, ok := errors.FromError(err)
	if !ok {
		t.Fatalf("expected *errors.Error, got %T: %v", err, err)
	}
	if !appErr.HasRoute("Paths.Folder.PathUnavailable") {
		t.Errorf("unexpected failure path: %s", appErr.Route())
	}
	if !errors.Is(err, context.Canceled) {
		t.Errorf("the cause is %v, want context.Canceled", appErr.OriginalErr)
	}
}
