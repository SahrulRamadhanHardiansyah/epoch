package detector

import (
	"context"
	"errors"
	"strings"
	"time"

	"epoch/internal/binarylocator"
	"epoch/internal/executil"
	"epoch/internal/models"
)

// runTool executes a discovered binary and returns stdout.
func runTool(ctx context.Context, name string, args ...string) (string, error) {
	path, ok := binarylocator.Find(name)
	if !ok {
		return "", errors.New(name + " not found")
	}
	res, err := executil.Run(ctx, path, args, nil, nil)
	if err != nil {
		return res.Stdout, err
	}
	return res.Stdout, nil
}

// ToolInventory reports every client binary Epoch can use, with a version when
// the binary answers quickly.
func ToolInventory(ctx context.Context) []models.ToolInfo {
	candidates := binarylocator.All()
	seenName := map[string]bool{}
	out := make([]models.ToolInfo, 0, len(candidates))
	// Prefer the first occurrence of each tool name (discovery order is
	// PATH-first, which matches what the user's shell would use).
	for _, c := range candidates {
		key := strings.ToLower(c.Name)
		if seenName[key] {
			continue
		}
		version := toolVersion(ctx, c.Name)
		out = append(out, models.ToolInfo{
			Name:    c.Name,
			Path:    c.Path,
			Source:  c.Source,
			Version: version,
		})
		seenName[key] = true
	}
	return out
}

func toolVersion(ctx context.Context, name string) string {
	var args []string
	switch strings.ToLower(name) {
	case "docker":
		args = []string{"--version"}
	case "sqlite3":
		args = []string{"--version"}
	default:
		args = []string{"--version"}
	}
	cctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	raw, err := runTool(cctx, name, args...)
	if err != nil && strings.TrimSpace(raw) == "" {
		return ""
	}
	line := strings.Split(strings.TrimSpace(raw), "\n")[0]
	return compactVersion(line)
}
