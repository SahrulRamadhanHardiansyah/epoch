//go:build !windows

package executil

import (
	"context"
	"os/exec"
)

// New builds a command using the platform defaults.
func New(ctx context.Context, name string, args []string) *exec.Cmd {
	return exec.CommandContext(ctx, name, args...)
}
