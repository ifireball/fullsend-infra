package agent

import (
	"fmt"
	"os"
	"strings"
)

// appendGitHubOutput appends "key=value\n" to GITHUB_OUTPUT (GitHub Actions step outputs).
func appendGitHubOutput(key, value string) error {
	p := strings.TrimSpace(os.Getenv("GITHUB_OUTPUT"))
	if p == "" {
		return fmt.Errorf("GITHUB_OUTPUT is not set")
	}
	f, err := os.OpenFile(p, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
	if err != nil {
		return fmt.Errorf("open GITHUB_OUTPUT: %w", err)
	}
	defer f.Close()
	if _, err := fmt.Fprintf(f, "%s=%s\n", key, value); err != nil {
		return err
	}
	return nil
}
