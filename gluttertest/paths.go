package gluttertest

import "github.com/rm4n0s/glutter/internal/platform/fake"

// TestPaths is the folders service of the test platform (step 80.1): every folder of package pathprovider is a folder of its own
// name (such as "applicationSupport") under a temporary folder of the test, made when the app first asks for it and removed when
// the test ends.
//
// Flutter: no counterpart
type TestPaths struct {
	p *fake.Paths
}

// Paths returns the folders service of the tester.
//
// Flutter: no counterpart
func (t *Tester) Paths() *TestPaths { return &TestPaths{p: t.pathsvc} }

// Root returns the temporary folder that holds the app's folders, made on the first call. It fails with PathCreateFailed when the
// temporary folder cannot be made.
//
// Flutter: no counterpart
func (p *TestPaths) Root() (string, error) { return p.p.Root() }
