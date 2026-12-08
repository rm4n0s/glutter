package docs_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/rm4n0s/glutter/internal/consumertest"
)

// TestGoBlocksCompile type-checks every Go block of the README and of the guide: a block that
// starts with "package" is a program of its own, any other is wrapped by consumertest.Header.
func TestGoBlocksCompile(t *testing.T) {
	if testing.Short() {
		t.Skip("runs go vet on the examples of the documentation")
	}
	root, err := filepath.Abs("..")
	if err != nil {
		t.Fatal(err)
	}
	tmp := filepath.Join(root, "docs", "_guidecheck")
	if err := os.RemoveAll(tmp); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.RemoveAll(tmp); err != nil {
			t.Error(err)
		}
	})
	var dirs []string
	for name, src := range consumertest.Programs(t, root) {
		dir := filepath.Join(tmp, name)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		dirs = append(dirs, "./docs/_guidecheck/"+name)
	}
	if len(dirs) < 10 {
		t.Fatalf("found %d Go blocks, want the 10 of the guide and the quick start", len(dirs))
	}
	cmd := exec.Command("go", append([]string{"vet"}, dirs...)...)
	cmd.Dir = root
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Errorf("go vet on the documentation's Go blocks failed: %v\n%s", err, out)
	}
}
