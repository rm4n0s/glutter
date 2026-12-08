package fake

import (
	"context"
	"os"
	"path/filepath"
	"sync"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/glutter/internal/platform"
)

// Paths is the folders service of the fake platform (step 80.1): every folder is a folder of its own name under a temporary
// folder, made when it is first asked for, so that a test that writes files writes them where it cleans them up.
//
// Flutter: no counterpart
type Paths struct {
	mu      sync.Mutex
	root    string
	cleanup func(func())
}

var _ platform.Paths = (*Paths)(nil)

// NewPaths makes the service. Its temporary folder is made when a folder is first asked for, and cleanup is given the function
// that removes it (testing.TB.Cleanup).
//
// Flutter: no counterpart
func NewPaths(cleanup func(func())) *Paths {
	return &Paths{cleanup: cleanup}
}

// Platform implements platform.Paths: "test".
func (p *Paths) Platform() string { return "test" }

// Root returns the temporary folder that holds the folders, made on the first call.
//
// Flutter: no counterpart
func (p *Paths) Root() (string, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.rootLocked()
}

func (p *Paths) rootLocked() (string, error) {
	if p.root != "" {
		return p.root, nil
	}
	root, err := os.MkdirTemp("", "gluttertest-paths-")
	if err != nil {
		return "", errors.NewErr(platform.TagPathCreateFailed, err).SetMetadata("path", os.TempDir())
	}
	p.root = root
	if p.cleanup != nil {
		p.cleanup(func() { _ = os.RemoveAll(root) }) // best effort: a temporary folder
	}
	return root, nil
}

// Folder implements platform.Paths: <root>/<folder>, made when it is asked for.
func (p *Paths) Folder(_ context.Context, f platform.Folder) ([]string, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if f.String() == "unknown" {
		return nil, errors.New(platform.TagPathUnavailable, "there is no such folder", "folder", f.String(), "platform", "test")
	}
	root, err := p.rootLocked()
	if err != nil {
		return nil, err
	}
	dir := filepath.Join(root, f.String())
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, errors.NewErr(platform.TagPathCreateFailed, err).SetMetadata("folder", f.String(), "path", dir)
	}
	return []string{dir}, nil
}
