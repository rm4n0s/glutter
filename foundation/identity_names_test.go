package foundation

import (
	"regexp"
	"testing"
)

// TestRuntimeTypeNameScannersMatchTheRegularExpressions checks the scanners of RuntimeTypeName against the regular
// expressions that they replaced (step 83.2).
func TestRuntimeTypeNameScannersMatchTheRegularExpressions(t *testing.T) {
	pathPrefix := regexp.MustCompile(`[\w.\-]+/`)
	pkgQualifier := regexp.MustCompile(`\b[a-z_][a-z0-9_]*\.([A-Z])`)
	names := []string{
		"", "T", "widgets.Text", "github.com/rm4n0s/glutter/widgets.Text",
		"ValueNotifier[int]", "foundation.ValueNotifier[github.com/rm4n0s/glutter/ui.Color]",
		"map[string]*github.com/a-b/c.d/e.F", "func(github.com/x/y.Z) error", "a/b/c", "/x/y.Z", "x//y.Z",
		"fooBar.X", "_p.Q", "p2.Q", "2p.Q", "p.q", "p.", ".Q", "a.b.C", "struct { A pkg.T; b int }",
		"chan<- github.com/rm4n0s/glutter/rendering.RenderBox", "[]*widgets.State[widgets.counterState]",
		"ä/p.Q", "p.Ä", "x.Y.Z", "Outer[pkg.Inner[other.T]]",
	}
	for _, name := range names {
		wantPaths := pathPrefix.ReplaceAllString(name, "")
		if got := dropPackagePaths(name); got != wantPaths {
			t.Errorf("dropPackagePaths(%q) = %q, want %q", name, got, wantPaths)
		}
		wantQualifiers := pkgQualifier.ReplaceAllString(wantPaths, "$1")
		if got := dropPackageQualifiers(wantPaths); got != wantQualifiers {
			t.Errorf("dropPackageQualifiers(%q) = %q, want %q", wantPaths, got, wantQualifiers)
		}
		if got := dropPackageQualifiers(name); got != pkgQualifier.ReplaceAllString(name, "$1") {
			t.Errorf("dropPackageQualifiers(%q) = %q, want %q", name, got, pkgQualifier.ReplaceAllString(name, "$1"))
		}
	}
}

// FuzzRuntimeTypeNameScanners compares the scanners with the regular expressions on any text.
func FuzzRuntimeTypeNameScanners(f *testing.F) {
	pathPrefix := regexp.MustCompile(`[\w.\-]+/`)
	pkgQualifier := regexp.MustCompile(`\b[a-z_][a-z0-9_]*\.([A-Z])`)
	for _, seed := range []string{"github.com/a/b.T", "p.Q[x/y.Z]", "fooBar.X", "a-b.c/d.E"} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, name string) {
		if got, want := dropPackagePaths(name), pathPrefix.ReplaceAllString(name, ""); got != want {
			t.Errorf("dropPackagePaths(%q) = %q, want %q", name, got, want)
		}
		if got, want := dropPackageQualifiers(name), pkgQualifier.ReplaceAllString(name, "$1"); got != want {
			t.Errorf("dropPackageQualifiers(%q) = %q, want %q", name, got, want)
		}
	})
}
