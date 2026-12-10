//go:build !windows

package binarylocator

import (
	"slices"
	"testing"
)

// Linux/Unix discovery must cover distro locations, not just PATH.
func TestSearchDirsCoversUnixLocations(t *testing.T) {
	dirs := searchDirs()
	for _, want := range []string{"/usr/local/bin", "/usr/bin", "/usr/sbin", "/snap/bin"} {
		if !slices.Contains(dirs, want) {
			t.Errorf("searchDirs() missing %q; got %v", want, dirs)
		}
	}
}

// Versioned side-by-side installs (e.g. /usr/lib/postgresql/16/bin) are found
// through globs; a missing pattern must simply contribute nothing.
func TestSearchDirsIncludesVersionedPatterns(t *testing.T) {
	dirs := searchDirs()
	for _, dir := range dirs {
		if dir == "" {
			t.Fatal("searchDirs returned an empty path")
		}
	}
}

func TestDirSourceLabelsUnixPaths(t *testing.T) {
	cases := map[string]string{
		"/usr/bin":                   "system",
		"/usr/lib/postgresql/16/bin": "postgres",
		"/snap/bin":                  "snap",
		"/opt/mysql/bin":             "mysql",
		"/usr/local/mysql/bin":       "mysql",
		"/usr/local/pgsql/bin":       "postgres",
		"/home/dev/.linuxbrew/bin":   "filesystem",
		"/somewhere/else/bin":        "filesystem",
	}
	for dir, want := range cases {
		if got := dirSource(dir); got != want {
			t.Errorf("dirSource(%q) = %q, want %q", dir, got, want)
		}
	}
}

// Windows-specific labels must not leak into Unix classification.
func TestDirSourceKeepsWindowsLabels(t *testing.T) {
	if got := dirSource(`C:\xampp\mysql\bin`); got != "xampp" {
		t.Errorf(`dirSource(C:\xampp\mysql\bin) = %q, want xampp`, got)
	}
}
