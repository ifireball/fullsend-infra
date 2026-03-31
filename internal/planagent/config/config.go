package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
)

// DefaultManagedCommentMarker matches templates under internal/planagent/text.
const DefaultManagedCommentMarker = "<!-- fullsend-plan-agent -->"

// Config is built from the GitHub Actions environment and optional overrides.
type Config struct {
	Owner       string
	Repo        string
	IssueNumber int

	ManagedCommentMarker string
	MaintainerLogins     map[string]struct{}
}

// Load reads GITHUB_REPOSITORY, GITHUB_EVENT_PATH, and PLAN_AGENT_MAINTAINERS.
func Load() (Config, error) {
	repoFull := strings.TrimSpace(os.Getenv("GITHUB_REPOSITORY"))
	if repoFull == "" {
		return Config{}, errors.New("GITHUB_REPOSITORY is required (owner/repo)")
	}
	owner, name, ok := strings.Cut(repoFull, "/")
	if !ok || owner == "" || name == "" {
		return Config{}, fmt.Errorf("invalid GITHUB_REPOSITORY %q (want owner/repo)", repoFull)
	}

	eventPath := strings.TrimSpace(os.Getenv("GITHUB_EVENT_PATH"))
	if eventPath == "" {
		return Config{}, errors.New("GITHUB_EVENT_PATH is required")
	}
	raw, err := os.ReadFile(eventPath)
	if err != nil {
		return Config{}, fmt.Errorf("read event payload: %w", err)
	}
	num, err := parseIssueNumber(raw)
	if err != nil {
		return Config{}, err
	}

	marker := strings.TrimSpace(os.Getenv("PLAN_AGENT_MANAGED_MARKER"))
	if marker == "" {
		marker = DefaultManagedCommentMarker
	}

	cfg := Config{
		Owner:                owner,
		Repo:                 name,
		IssueNumber:          num,
		ManagedCommentMarker: marker,
		MaintainerLogins:     parseMaintainers(os.Getenv("PLAN_AGENT_MAINTAINERS")),
	}
	if len(cfg.MaintainerLogins) == 0 {
		return Config{}, errors.New("PLAN_AGENT_MAINTAINERS must be set (comma-separated GitHub logins)")
	}
	return cfg, nil
}

func parseMaintainers(s string) map[string]struct{} {
	out := make(map[string]struct{})
	for _, p := range strings.Split(s, ",") {
		p = strings.TrimSpace(p)
		if p != "" {
			out[p] = struct{}{}
		}
	}
	return out
}

func parseIssueNumber(raw []byte) (int, error) {
	var root struct {
		Issue *struct {
			Number int `json:"number"`
		} `json:"issue"`
	}
	if err := json.Unmarshal(raw, &root); err != nil {
		return 0, fmt.Errorf("parse event JSON: %w", err)
	}
	if root.Issue == nil || root.Issue.Number <= 0 {
		return 0, errors.New("event payload: missing issue.number")
	}
	return root.Issue.Number, nil
}
