package main

import (
	"context"
	"errors"
	"flag"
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
	modeFlag := flag.String("mode", "run", `execution mode: "run" (default, may call LLM) or "classify" (no LLM; writes llm_allowed to GITHUB_OUTPUT)`)
	flag.Parse()

	cfg, err := config.Load()
	if err != nil {
		return err
	}

	mode, err := parseRunMode(*modeFlag)
	if err != nil {
		return err
	}

	ctx := context.Background()
	ghClient, err := github.NewClientFromEnv(ctx, cfg.Owner, cfg.Repo)
	if err != nil {
		return err
	}

	var runner llm.Runner
	if mode == agent.ModeRun {
		runner, err = newRunner(ctx)
		if err != nil {
			return err
		}
	}

	ag := &agent.Agent{
		Config: cfg,
		GH:     ghClient,
		LLM:    runner,
	}
	return ag.Run(ctx, cfg.IssueNumber, mode)
}

func parseRunMode(s string) (agent.RunMode, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "run", "":
		return agent.ModeRun, nil
	case "classify":
		return agent.ModeClassify, nil
	default:
		return 0, errors.New(`--mode must be "run" or "classify"`)
	}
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
