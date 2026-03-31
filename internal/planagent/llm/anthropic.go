package llm

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/ifireball/fullsend-infra/internal/planagent/docker"
)

const envClaudeArgs = "PLAN_AGENT_CLAUDE_ARGS"
const envAnthropicAPIKey = "ANTHROPIC_API_KEY"

// maxAnthropicDockerStderrRunesInError caps stderr runes included in errors (prompt is never included).
const maxAnthropicDockerStderrRunesInError = 4096

// AnthropicRunner invokes Claude through a local Docker image (ubi-claude-dev).
//
// The exact CLI/entrypoint flags are intentionally configurable via PLAN_AGENT_CLAUDE_ARGS.
// The prompt is passed on stdin; stdout is returned as the model output.
type AnthropicRunner struct {
	Workspace string
	Image     string
}

func NewAnthropicRunnerFromEnv(workspace string) *AnthropicRunner {
	return &AnthropicRunner{
		Workspace: workspace,
		Image:     "ubi-claude-dev",
	}
}

func (r *AnthropicRunner) GeneratePlan(ctx context.Context, prompt string) (string, error) {
	if r == nil {
		return "", errors.New("nil AnthropicRunner")
	}
	ws := strings.TrimSpace(r.Workspace)
	if ws == "" {
		return "", errors.New("AnthropicRunner requires Workspace")
	}
	img := strings.TrimSpace(r.Image)
	if img == "" {
		img = "ubi-claude-dev"
	}

	args, err := splitArgsEnv(os.Getenv(envClaudeArgs))
	if err != nil {
		return "", fmt.Errorf("%s parse: %w", envClaudeArgs, err)
	}

	res, err := docker.Run(ctx, docker.RunOptions{
		Workspace:   ws,
		Image:       img,
		Args:        args,
		Stdin:       []byte(prompt),
		PassEnvKeys: passEnvKeysForAnthropic(),
	})
	if err != nil {
		return "", anthropicDockerRunError(err, res.Stderr)
	}
	return strings.TrimSpace(res.Stdout), nil
}

// splitArgsEnv parses a command-line string into args with simple shell-like quoting.
// Supported: spaces, single quotes, double quotes, and backslash escapes inside double quotes.
func splitArgsEnv(s string) ([]string, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		// Default is intentionally empty to avoid guessing CLI flags.
		return nil, nil
	}

	var out []string
	var cur strings.Builder
	inSingle := false
	inDouble := false
	escaped := false

	flush := func() {
		if cur.Len() > 0 {
			out = append(out, cur.String())
			cur.Reset()
		}
	}

	for _, r := range s {
		switch {
		case escaped:
			// Only meaningful for backslash escapes in double quotes (or unquoted).
			cur.WriteRune(r)
			escaped = false
		case r == '\\' && !inSingle:
			escaped = true
		case r == '\'' && !inDouble:
			inSingle = !inSingle
		case r == '"' && !inSingle:
			inDouble = !inDouble
		case (r == ' ' || r == '\t' || r == '\n') && !inSingle && !inDouble:
			flush()
		default:
			cur.WriteRune(r)
		}
	}

	if escaped {
		return nil, errors.New("dangling escape")
	}
	if inSingle || inDouble {
		return nil, errors.New("unterminated quote")
	}
	flush()
	return out, nil
}

func anthropicDockerRunError(err error, stderr string) error {
	stderr = strings.TrimSpace(strings.ReplaceAll(stderr, "\r\n", "\n"))
	runes := []rune(stderr)
	if len(runes) > maxAnthropicDockerStderrRunesInError {
		stderr = string(runes[:maxAnthropicDockerStderrRunesInError]) + "...(truncated)"
	} else {
		stderr = string(runes)
	}
	if stderr == "" {
		return err
	}
	return fmt.Errorf("%w: stderr: %s", err, stderr)
}

func passEnvKeysForAnthropic() []string {
	// Only pass through keys that are present to avoid surprising empty env.
	if strings.TrimSpace(os.Getenv(envAnthropicAPIKey)) == "" {
		return nil
	}
	return []string{envAnthropicAPIKey}
}
