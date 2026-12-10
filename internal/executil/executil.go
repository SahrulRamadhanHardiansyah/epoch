// Package executil runs external database tooling without flashing console
// windows on Windows, with consistent env handling and timeouts.
package executil

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"time"
)

// Result is a finished command's output.
type Result struct {
	Stdout   string
	Stderr   string
	ExitCode int
	Duration time.Duration
}

// Run executes name with args and captures stdout/stderr.
func Run(ctx context.Context, name string, args []string, env map[string]string, stdin io.Reader) (Result, error) {
	start := time.Now()
	cmd := New(ctx, name, args)
	if len(env) > 0 {
		cmd.Env = mergedEnv(env)
	}
	if stdin != nil {
		cmd.Stdin = stdin
	}
	var out, errBuf bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errBuf
	err := cmd.Run()
	res := Result{
		Stdout:   out.String(),
		Stderr:   errBuf.String(),
		Duration: time.Since(start),
	}
	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			res.ExitCode = exitErr.ExitCode()
		} else {
			res.ExitCode = -1
		}
		return res, err
	}
	return res, nil
}

// Stream runs a command feeding stdin and streaming stdout into w. stderr is
// captured (bounded) so the caller can surface a real error message.
func Stream(ctx context.Context, name string, args []string, env map[string]string, stdin io.Reader, stdout io.Writer) (Result, error) {
	start := time.Now()
	cmd := New(ctx, name, args)
	if len(env) > 0 {
		cmd.Env = mergedEnv(env)
	}
	cmd.Stdin = stdin
	cmd.Stdout = stdout
	var errBuf limitedBuffer
	errBuf.limit = 64 * 1024
	cmd.Stderr = &errBuf
	err := cmd.Run()
	res := Result{Stderr: errBuf.String(), Duration: time.Since(start)}
	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			res.ExitCode = exitErr.ExitCode()
		} else {
			res.ExitCode = -1
		}
		return res, err
	}
	return res, nil
}

func mergedEnv(extra map[string]string) []string {
	base := os.Environ()
	for k, v := range extra {
		replaced := false
		for i, kv := range base {
			if strings.HasPrefix(kv, k+"=") {
				base[i] = k + "=" + v
				replaced = true
				break
			}
		}
		if !replaced {
			base = append(base, k+"="+v)
		}
	}
	return base
}

// ErrorText turns a failed Result into something a user can act on.
func ErrorText(res Result, err error) string {
	msg := strings.TrimSpace(res.Stderr)
	if msg == "" {
		msg = strings.TrimSpace(res.Stdout)
	}
	// Keep the tail: database clients put the actual diagnosis last.
	if len(msg) > 800 {
		msg = "…" + msg[len(msg)-800:]
	}
	if msg == "" && err != nil {
		msg = err.Error()
	}
	if res.ExitCode >= 0 && msg != "" {
		return fmt.Sprintf("%s (exit %d)", msg, res.ExitCode)
	}
	return msg
}

type limitedBuffer struct {
	buf   bytes.Buffer
	limit int
}

func (b *limitedBuffer) Write(p []byte) (int, error) {
	if b.buf.Len() >= b.limit {
		return len(p), nil
	}
	remaining := b.limit - b.buf.Len()
	if len(p) > remaining {
		b.buf.Write(p[:remaining])
		return len(p), nil
	}
	return b.buf.Write(p)
}

func (b *limitedBuffer) String() string { return b.buf.String() }
