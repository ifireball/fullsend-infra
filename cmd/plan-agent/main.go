package main

import (
	"context"
	"errors"
	"log"
	"os"
	"strings"

	"github.com/ifireball/fullsend-infra/internal/planagent/agent"
	"github.com/ifireball/fullsend-infra/internal/planagent/config"
	"github.com/ifireball/fullsend-infra/internal/planagent/github"
	"github.com/ifireball/fullsend-infra/internal/planagent/llm"
)

func main() {
	log.SetFlags(0)
	if err := run(); err != nil {
		log.Println(err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}

	ctx := context.Background()
	ghClient, err := github.NewClientFromEnv(ctx, cfg.Owner, cfg.Repo)
	if err != nil {
		return err
	}

	runner, err := newRunner(ctx)
	if err != nil {
		return err
	}

	ag := &agent.Agent{
		Config: cfg,
		GH:     ghClient,
		LLM:    runner,
	}
	err = ag.Run(ctx, cfg.IssueNumber)
	if err == nil {
		return nil
	}
	if agent.IsOperationalError(err) {
		return err
	}
	return err
}

func newRunner(ctx context.Context) (llm.Runner, error) {
	switch strings.ToLower(strings.TrimSpace(os.Getenv("PLAN_AGENT_LLM_BACKEND"))) {
	case "", "anthropic", "claude":
		ws := strings.TrimSpace(os.Getenv("PLAN_AGENT_WORKSPACE"))
		if ws == "" {
			ws = "."
		}
		return llm.NewAnthropicRunnerFromEnv(ws), nil
	case "vertex", "gemini":
		return llm.NewVertexRunnerFromEnv(ctx)
	default:
		return nil, errors.New("PLAN_AGENT_LLM_BACKEND must be anthropic or vertex")
	}
}
