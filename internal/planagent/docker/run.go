package docker

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
)

// RunOptions controls docker invocation.
type RunOptions struct {
	// Workspace is mounted read-write at /workspace.
	Workspace string

	// Image is the container image to run (e.g. "ubi-claude-dev").
	Image string

	// Args are passed as the container command/args (after the image).
	Args []string

	// Stdin is streamed to the container stdin.
	Stdin []byte

	// PassEnvKeys are passed into the container via `docker run -e KEY`.
	// Values come from the current process environment. This avoids embedding
	// secret values in the command line.
	PassEnvKeys []string

	// Env provides additional environment variables for the docker client process.
	// Do not put secrets here if you might log the command elsewhere.
	Env []string
}

type Result struct {
	Stdout string
	Stderr string
}

// Run executes `docker run` with the workspace mounted at /workspace.
//
// It does not log the command, args, or environment (to avoid secret leakage).
func Run(ctx context.Context, opt RunOptions) (Result, error) {
	ws := strings.TrimSpace(opt.Workspace)
	if ws == "" {
		return Result{}, errors.New("Workspace is required")
	}
	img := strings.TrimSpace(opt.Image)
	if img == "" {
		return Result{}, errors.New("Image is required")
	}

	ws, err := filepath.Abs(ws)
	if err != nil {
		return Result{}, fmt.Errorf("abs workspace: %w", err)
	}

	passEnv := make([]string, 0, len(opt.PassEnvKeys))
	for _, k := range opt.PassEnvKeys {
		k = strings.TrimSpace(k)
		if k == "" {
			continue
		}
		passEnv = append(passEnv, k)
	}
	sort.Strings(passEnv)

	args := []string{
		"run",
		"--rm",
		"-i",
		"-v", ws + ":/workspace",
		"-w", "/workspace",
	}
	for _, k := range passEnv {
		args = append(args, "-e", k)
	}
	args = append(args, img)
	args = append(args, opt.Args...)

	cmd := exec.CommandContext(ctx, "docker", args...)
	if len(opt.Env) > 0 {
		cmd.Env = append(cmd.Environ(), opt.Env...)
	}
	cmd.Stdin = bytes.NewReader(opt.Stdin)

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		return Result{Stdout: stdout.String(), Stderr: stderr.String()}, fmt.Errorf("docker run: %w", err)
	}
	return Result{Stdout: stdout.String(), Stderr: stderr.String()}, nil
}
