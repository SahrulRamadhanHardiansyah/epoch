// Package binarylocator discovers database client binaries (mysqldump, psql, …)
// on PATH and in the locations installers commonly use on Windows, Linux and
// macOS (XAMPP/Laragon/Scoop on Windows; /usr/bin, /usr/sbin, Snap and Homebrew
// elsewhere).
package binarylocator

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
)

// Candidate is a discovered binary.
type Candidate struct {
	Name   string
	Path   string
	Source string
}

// Names we care about, in priority order.
var toolNames = []string{
	"mysqldump", "mariadb-dump", "mysql", "mariadb",
	"pg_dump", "psql",
	"sqlite3",
	"docker",
}

var (
	cacheOnce sync.Once
	cache     []Candidate
)

// Invalidate clears the discovery cache (after the user installs a tool).
func Invalidate() { cacheOnce = sync.Once{}; cache = nil }

// All returns every discovered tool path, deduplicated by name+path.
func All() []Candidate {
	cacheOnce.Do(func() {
		cache = discover()
	})
	out := make([]Candidate, len(cache))
	copy(out, cache)
	return out
}

// Find returns the first working path for a tool name.
func Find(name string) (string, bool) {
	name = strings.ToLower(name)
	for _, c := range All() {
		if strings.EqualFold(c.Name, name) {
			return c.Path, true
		}
	}
	return "", false
}

// FindAny returns the first available candidate among names.
func FindAny(names ...string) (Candidate, bool) {
	for _, n := range names {
		for _, c := range All() {
			if strings.EqualFold(c.Name, n) {
				return c, true
			}
		}
	}
	return Candidate{}, false
}

func discover() []Candidate {
	seen := make(map[string]bool)
	var out []Candidate
	add := func(name, path, source string) {
		if path == "" {
			return
		}
		abs, err := filepath.Abs(path)
		if err == nil {
			path = abs
		}
		key := strings.ToLower(name + "|" + path)
		if seen[key] {
			return
		}
		info, err := os.Stat(path)
		if err != nil || info.IsDir() {
			return
		}
		seen[key] = true
		out = append(out, Candidate{Name: name, Path: path, Source: source})
	}

	// 1. PATH
	for _, name := range toolNames {
		exe := name + exeSuffix()
		if p, err := lookPath(exe); err == nil {
			add(name, p, "path")
		}
	}

	// 2. Common install roots.
	for _, dir := range searchDirs() {
		for _, name := range toolNames {
			candidate := filepath.Join(dir, name+exeSuffix())
			add(name, candidate, dirSource(dir))
		}
	}

	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Name == out[j].Name {
			return out[i].Source < out[j].Source
		}
		return out[i].Name < out[j].Name
	})
	return out
}

func exeSuffix() string {
	if runtime.GOOS == "windows" {
		return ".exe"
	}
	return ""
}

// lookPath mirrors exec.LookPath so tests can exercise discovery determinism.
func lookPath(exe string) (string, error) {
	return exec.LookPath(exe)
}

// dirSource guesses where a directory came from, for the UI label.
func dirSource(dir string) string {
	lower := strings.ToLower(filepath.ToSlash(dir))
	switch {
	case strings.Contains(lower, "xampp"):
		return "xampp"
	case strings.Contains(lower, "laragon"):
		return "laragon"
	case strings.Contains(lower, "scoop"):
		return "scoop"
	case strings.Contains(lower, "chocolatey"):
		return "choco"
	case strings.Contains(lower, "program files"):
		return "programfiles"
	// Vendor-specific roots win over the generic /usr prefix.
	case strings.Contains(lower, "/mariadb/") || strings.Contains(lower, "/mysql/"):
		return "mysql"
	case strings.Contains(lower, "/postgres") || strings.Contains(lower, "/pgsql"):
		return "postgres"
	case strings.Contains(lower, "/snap/"):
		return "snap"
	case strings.HasPrefix(lower, "/usr/") || lower == "/usr":
		return "system"
	case strings.Contains(lower, "/opt/"):
		return "opt"
	}
	return "filesystem"
}

// searchDirs lists directories that commonly hold these binaries.
func searchDirs() []string {
	home, _ := os.UserHomeDir()
	dirs := []string{}
	if runtime.GOOS != "windows" {
		// Distro packages put the client tools in several places: Portland/sysadmin
		// binaries land in /usr/sbin on Debian, Snap and Homebrew elsewhere.
		out := []string{
			"/usr/local/bin",
			"/usr/bin",
			"/usr/sbin",
			"/usr/local/mysql/bin",
			"/usr/local/pgsql/bin",
			"/snap/bin",
			"/opt/homebrew/bin",
			"/opt/homebrew/opt/mysql-client/bin",
		}
		// Versioned and side-by-side installs, e.g. /usr/lib/postgresql/16/bin.
		globs := []string{
			"/usr/lib/postgresql/*/bin",
			"/opt/*/bin",
			"/opt/*/*/bin",
		}
		if home != "" {
			globs = append(globs,
				filepath.Join(home, ".linuxbrew/bin"),
				filepath.Join(home, ".local/bin"),
			)
		}
		for _, pattern := range globs {
			if matches, err := filepath.Glob(pattern); err == nil {
				out = append(out, matches...)
			}
		}
		return out
	}
	roots := []string{
		`C:\xampp\mysql\bin`,
		`C:\xampp\mariadb\bin`,
		`C:\laragon\bin\mysql`,
		`C:\laragon\bin\mariadb`,
		`C:\laragon\bin\postgresql`,
		`C:\tools\mysql\current\bin`,
		`C:\tools\postgresql\current\bin`,
		`C:\Program Files\PostgreSQL`,
		`C:\Program Files\MySQL`,
		`C:\Program Files\MariaDB 11.4\bin`,
		`C:\Program Files\MariaDB 10.11\bin`,
		`C:\ProgramData\chocolatey\bin`,
	}
	if home != "" {
		roots = append(roots,
			filepath.Join(home, `scoop\apps\mysql\current\bin`),
			filepath.Join(home, `scoop\apps\mariadb\current\bin`),
			filepath.Join(home, `scoop\apps\postgresql\current\bin`),
			filepath.Join(home, `scoop\shims`),
		)
	}
	for _, root := range roots {
		for _, dir := range expandVersioned(root) {
			dirs = append(dirs, dir)
		}
	}
	return dirs
}

// expandVersioned turns roots that contain version folders into their bin dirs,
// e.g. C:\Program Files\PostgreSQL\16\bin.
func expandVersioned(root string) []string {
	var out []string
	if info, err := os.Stat(root); err == nil && info.IsDir() {
		// If the dir itself holds bin, use it.
		if hasBin(root) {
			out = append(out, filepath.Join(root, "bin"))
		}
		entries, err := os.ReadDir(root)
		if err == nil {
			for _, e := range entries {
				if !e.IsDir() {
					continue
				}
				sub := filepath.Join(root, e.Name())
				if hasBin(sub) {
					out = append(out, filepath.Join(sub, "bin"))
				}
			}
		}
	}
	return out
}

func hasBin(dir string) bool {
	info, err := os.Stat(filepath.Join(dir, "bin"))
	return err == nil && info.IsDir()
}
