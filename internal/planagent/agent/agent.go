package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/ifireball/fullsend-infra/internal/planagent/config"
	"github.com/ifireball/fullsend-infra/internal/planagent/github"
	"github.com/ifireball/fullsend-infra/internal/planagent/llm"
	"github.com/ifireball/fullsend-infra/internal/planagent/policy"
	"github.com/ifireball/fullsend-infra/internal/planagent/text"
)

// farFutureTAuth is used when no plan label / no T_auth boundary exists yet so existing comments are not
// spuriously treated as "after" authorization.
var farFutureTAuth = time.Date(9999, 12, 31, 23, 59, 59, 0, time.UTC)

// GitHubClient is the subset of GitHub operations the orchestrator needs (implemented by *github.Client).
type GitHubClient interface {
	AuthLogin() string
	GetIssue(ctx context.Context, number int) (github.Issue, error)
	ListIssueComments(ctx context.Context, issueNumber int) ([]github.IssueComment, error)
	ListIssueTimelinePage(ctx context.Context, issueNumber int, page, perPage int) ([]json.RawMessage, int, error)
	EnsureManagedComment(ctx context.Context, issueNumber int, marker, body string) (commentID int64, created bool, err error)
	RemovePlanLabel(ctx context.Context, issueNumber int) error
	AddIssueReaction(ctx context.Context, issueNumber int, content string) error
	RemoveIssueReaction(ctx context.Context, issueNumber int, content string) error
	AddIssueCommentReaction(ctx context.Context, commentID int64, content string) error
	RemoveIssueCommentReaction(ctx context.Context, commentID int64, content string) error
}

// Runner is the LLM backend (typically llm.Runner).
type Runner interface {
	GeneratePlan(ctx context.Context, prompt string) (string, error)
}

// RunMode selects classify-only (no LLM) vs full run for GitHub Actions secret gating.
type RunMode uint8

const (
	// ModeRun is the default: perform LLM when policy allows.
	ModeRun RunMode = iota
	// ModeClassify performs policy/GitHub updates but stops before the LLM call when it would run;
	// it writes step output llm_allowed (via GITHUB_OUTPUT) for workflow conditionals.
	ModeClassify
)

// Agent wires policy, GitHub, and the LLM runner.
type Agent struct {
	Config config.Config
	GH     GitHubClient
	LLM    Runner
}

func (a *Agent) isMaintainerUser(login string) bool {
	_, ok := a.Config.MaintainerLogins[strings.TrimSpace(login)]
	return ok
}

func (a *Agent) isAuthorizedPlanLabeler(login, typ string) bool {
	switch typ {
	case "User":
		return a.isMaintainerUser(login)
	default:
		return false
	}
}

func (a *Agent) isUnauthorizedEditor(login, typ string) bool {
	switch typ {
	case "Bot":
		return true
	case "User":
		return !a.isMaintainerUser(login)
	default:
		return true
	}
}

func (a *Agent) fetchFullTimeline(ctx context.Context, issueNumber int) ([]json.RawMessage, error) {
	var all []json.RawMessage
	page := 1
	for {
		items, next, err := a.GH.ListIssueTimelinePage(ctx, issueNumber, page, 100)
		if err != nil {
			return nil, err
		}
		all = append(all, items...)
		if next == 0 || len(items) == 0 {
			break
		}
		page = next
	}
	return all, nil
}

func findManagedComment(comments []github.IssueComment, marker, authLogin string) (id int64, body string, ok bool) {
	marker = strings.TrimSpace(marker)
	var best int64
	for _, c := range comments {
		if !strings.Contains(c.Body, marker) || c.AuthorLogin != authLogin {
			continue
		}
		if !ok || c.ID < best {
			best = c.ID
			body = c.Body
			ok = true
		}
	}
	return best, body, ok
}

func isPlanPhaseManagedBody(body string) bool {
	return strings.Contains(body, "## Plan up to date")
}

func extractPlanBodyForErrorBanner(managedBody string) string {
	const needle = "## Plan up to date"
	i := strings.Index(managedBody, needle)
	if i < 0 {
		return ""
	}
	rest := strings.TrimSpace(managedBody[i+len(needle):])
	return strings.TrimSpace(rest)
}

func issueHasPlanLabel(issue github.Issue) bool {
	for _, l := range issue.Labels {
		if l == github.PlanLabel {
			return true
		}
	}
	return false
}

func (a *Agent) syncReactions(ctx context.Context, issueNumber int, managedID int64, tauth time.Time, comments []github.IssueComment, issueConfused bool) error {
	if err := a.removeBotIssueReactions(ctx, issueNumber); err != nil {
		return err
	}
	issueRx := "+1"
	if issueConfused {
		issueRx = "confused"
	}
	if err := a.GH.AddIssueReaction(ctx, issueNumber, issueRx); err != nil {
		return err
	}

	for _, c := range comments {
		if c.ID == managedID {
			continue
		}
		pc := policy.Comment{
			ID:           c.ID,
			AuthorType:   c.AuthorType,
			AuthorLogin:  c.AuthorLogin,
			IsMaintainer: a.isMaintainerUser(c.AuthorLogin) && c.AuthorType == "User",
			UpdatedAt:    c.UpdatedAt,
			Body:         c.Body,
		}
		cc := policy.ClassifyComment(tauth, managedID, pc)
		rx := "+1"
		if !cc.Excluded && !cc.Authorized {
			rx = "confused"
		}
		if err := a.removeBotCommentReactions(ctx, c.ID); err != nil {
			return err
		}
		if err := a.GH.AddIssueCommentReaction(ctx, c.ID, rx); err != nil {
			return err
		}
	}
	return nil
}

func (a *Agent) removeBotIssueReactions(ctx context.Context, issueNumber int) error {
	for _, content := range []string{"+1", "confused"} {
		if err := a.GH.RemoveIssueReaction(ctx, issueNumber, content); err != nil {
			return err
		}
	}
	return nil
}

func (a *Agent) removeBotCommentReactions(ctx context.Context, commentID int64) error {
	for _, content := range []string{"+1", "confused"} {
		if err := a.GH.RemoveIssueCommentReaction(ctx, commentID, content); err != nil {
			return err
		}
	}
	return nil
}

// Run executes one orchestration pass for the issue.
//
// Returns OperationalError on GitHub/LLM failures that must leave an existing plan label in place.
// Returns nil when the run completed its policy actions (including removing plan for unauthorized content).
func (a *Agent) Run(ctx context.Context, issueNumber int, mode RunMode) (err error) {
	var llmAllowedOut bool
	if mode == ModeClassify {
		defer func() {
			v := "false"
			if llmAllowedOut {
				v = "true"
			}
			if werr := appendGitHubOutput("llm_allowed", v); werr != nil && err == nil {
				err = OperationalError{Err: fmt.Errorf("GITHUB_OUTPUT: %w", werr)}
			}
		}()
	}
	if a == nil || a.GH == nil {
		return OperationalError{Err: errors.New("nil agent or GitHub client")}
	}
	marker := strings.TrimSpace(a.Config.ManagedCommentMarker)
	if marker == "" {
		return OperationalError{Err: errors.New("marker is required")}
	}

	issue, err := a.GH.GetIssue(ctx, issueNumber)
	if err != nil {
		return OperationalError{Err: fmt.Errorf("get issue: %w", err)}
	}

	timeline, err := a.fetchFullTimeline(ctx, issueNumber)
	if err != nil {
		return OperationalError{Err: fmt.Errorf("timeline: %w", err)}
	}

	labeled := labeledEventsForTAuth(timeline, a.isMaintainerUser)
	tauth, tauthOk := policy.ComputeTAuth(labeled)

	planOn := issueHasPlanLabel(issue)
	illegalPlan := lastPlanLabelAddIllegal(timeline, planOn, a.isAuthorizedPlanLabeler)

	var tauthEff time.Time
	switch {
	case tauthOk:
		tauthEff = tauth
	case planOn:
		tauthEff = time.Time{}
	default:
		tauthEff = farFutureTAuth
	}

	issueBodyBad := issueEditedUnauthorizedAfterTAuth(timeline, tauth, tauthOk, a.isUnauthorizedEditor)

	comments, err := a.GH.ListIssueComments(ctx, issueNumber)
	if err != nil {
		return OperationalError{Err: fmt.Errorf("list comments: %w", err)}
	}

	authLogin := a.GH.AuthLogin()
	managedID, managedBody, hadManaged := findManagedComment(comments, marker, authLogin)

	commentThreadBad := false
	for _, c := range comments {
		if hadManaged && c.ID == managedID {
			continue
		}
		pc := policy.Comment{
			ID:           c.ID,
			AuthorType:   c.AuthorType,
			AuthorLogin:  c.AuthorLogin,
			IsMaintainer: a.isMaintainerUser(c.AuthorLogin) && c.AuthorType == "User",
			UpdatedAt:    c.UpdatedAt,
			Body:         c.Body,
		}
		cc := policy.ClassifyComment(tauthEff, managedID, pc)
		if !cc.Excluded && !cc.Authorized {
			commentThreadBad = true
		}
	}

	contentUnauthorized := illegalPlan || issueBodyBad || commentThreadBad
	issueConfused := issueBodyBad || commentThreadBad

	renderUnauthorized := func() (string, error) {
		if isPlanPhaseManagedBody(managedBody) {
			return text.RenderPlan(text.RenderContext{Banner: text.BannerUnauthorized})
		}
		return text.RenderIntro(text.RenderContext{Banner: text.BannerUnauthorized})
	}

	renderNoPlan := func() (string, error) {
		if isPlanPhaseManagedBody(managedBody) {
			return text.RenderPlan(text.RenderContext{Banner: text.BannerTrustedNoLabel})
		}
		return text.RenderIntro(text.RenderContext{Banner: text.BannerNoPlanYet})
	}

	finalize := func(body string, extraConfused bool) error {
		mid, _, err := a.GH.EnsureManagedComment(ctx, issueNumber, marker, body)
		if err != nil {
			return OperationalError{Err: fmt.Errorf("managed comment: %w", err)}
		}
		fresh, err := a.GH.ListIssueComments(ctx, issueNumber)
		if err != nil {
			return OperationalError{Err: fmt.Errorf("list comments after managed comment: %w", err)}
		}
		ic := issueConfused || extraConfused
		if err := a.syncReactions(ctx, issueNumber, mid, tauthEff, fresh, ic); err != nil {
			return OperationalError{Err: fmt.Errorf("reactions: %w", err)}
		}
		return nil
	}

	ensureOperational := func(planPhase bool, banner string, planBody string, opErr error) error {
		if opErr == nil {
			return OperationalError{Err: errors.New("operational error: nil")}
		}
		var (
			body string
			rerr error
		)
		if planPhase {
			body, rerr = text.RenderPlan(text.RenderContext{
				Banner:           banner,
				PlanBody:         planBody,
				OperationalError: opErr.Error(),
			})
		} else {
			body, rerr = text.RenderIntro(text.RenderContext{
				Banner:           banner,
				OperationalError: opErr.Error(),
			})
		}
		if rerr != nil {
			return OperationalError{Err: rerr}
		}
		_, _, _ = a.GH.EnsureManagedComment(ctx, issueNumber, marker, body) // best-effort
		return OperationalError{Err: opErr}
	}

	// --- Plan label present: unauthorized content => strip label, no LLM
	if planOn && contentUnauthorized {
		body, rerr := renderUnauthorized()
		if rerr != nil {
			return OperationalError{Err: rerr}
		}
		planPhase := isPlanPhaseManagedBody(managedBody)
		if err := finalize(body, illegalPlan); err != nil {
			// Operational failure: do not remove plan label; show operational error while keeping unauthorized banner semantics.
			return ensureOperational(planPhase, text.BannerUnauthorized, "", err)
		}
		if err := a.GH.RemovePlanLabel(ctx, issueNumber); err != nil {
			// Label removal failed; surface as operational and keep label as-is.
			return ensureOperational(planPhase, text.BannerUnauthorized, "", fmt.Errorf("remove plan label: %w", err))
		}
		return nil
	}

	// --- Plan present and fully authorized => LLM
	if planOn && !contentUnauthorized {
		if mode == ModeClassify {
			llmAllowedOut = true
			return nil
		}
		if a.LLM == nil {
			return OperationalError{Err: errors.New("LLM runner is nil")}
		}
		policyComments := make([]policy.Comment, 0, len(comments))
		for _, c := range comments {
			policyComments = append(policyComments, policy.Comment{
				ID:           c.ID,
				AuthorType:   c.AuthorType,
				AuthorLogin:  c.AuthorLogin,
				IsMaintainer: a.isMaintainerUser(c.AuthorLogin) && c.AuthorType == "User",
				UpdatedAt:    c.UpdatedAt,
				Body:         c.Body,
			})
		}
		prompt, err := llm.BuildPlanPrompt(llm.BuildPromptInput{
			IssueTitle:       issue.Title,
			IssueBody:        issue.Body,
			TAuth:            tauthEff,
			ManagedCommentID: managedID,
			Comments:         policyComments,
		})
		if err != nil {
			return OperationalError{Err: fmt.Errorf("build prompt: %w", err)}
		}
		planOut, err := a.LLM.GeneratePlan(ctx, prompt)
		if err != nil {
			prevPlan := extractPlanBodyForErrorBanner(managedBody)
			var body string
			var rerr error
			if isPlanPhaseManagedBody(managedBody) {
				body, rerr = text.RenderPlan(text.RenderContext{
					Banner:           text.BannerPlanUpToDate,
					PlanBody:         prevPlan,
					OperationalError: err.Error(),
				})
			} else {
				body, rerr = text.RenderIntro(text.RenderContext{
					Banner:           text.BannerNoPlanYet,
					OperationalError: err.Error(),
				})
			}
			if rerr != nil {
				return OperationalError{Err: rerr}
			}
			if ferr := finalize(body, false); ferr != nil {
				// Prefer the original LLM error as the operational message; do not overwrite it with the finalize error.
				// Preserve the prior plan body if we were already in plan phase.
				return ensureOperational(isPlanPhaseManagedBody(managedBody), text.BannerOperationalOnly, prevPlan, err)
			}
			return OperationalError{Err: err}
		}
		if strings.TrimSpace(planOut) == "" {
			emptyErr := errors.New("LLM returned empty output")
			prevPlan := extractPlanBodyForErrorBanner(managedBody)
			var body string
			var rerr error
			if isPlanPhaseManagedBody(managedBody) {
				body, rerr = text.RenderPlan(text.RenderContext{
					Banner:           text.BannerPlanUpToDate,
					PlanBody:         prevPlan,
					OperationalError: emptyErr.Error(),
				})
			} else {
				body, rerr = text.RenderIntro(text.RenderContext{
					Banner:           text.BannerNoPlanYet,
					OperationalError: emptyErr.Error(),
				})
			}
			if rerr != nil {
				return OperationalError{Err: rerr}
			}
			if ferr := finalize(body, false); ferr != nil {
				return ensureOperational(isPlanPhaseManagedBody(managedBody), text.BannerOperationalOnly, prevPlan, ferr)
			}
			return OperationalError{Err: emptyErr}
		}
		body, rerr := text.RenderPlan(text.RenderContext{
			Banner:   text.BannerPlanUpToDate,
			PlanBody: planOut,
		})
		if rerr != nil {
			return OperationalError{Err: rerr}
		}
		if err := finalize(body, false); err != nil {
			return ensureOperational(true, text.BannerPlanUpToDate, planOut, err)
		}
		return nil
	}

	// --- No plan label on issue
	body, err := renderNoPlan()
	if err != nil {
		return OperationalError{Err: err}
	}
	if err := finalize(body, false); err != nil {
		return ensureOperational(isPlanPhaseManagedBody(managedBody), text.BannerOperationalOnly, extractPlanBodyForErrorBanner(managedBody), err)
	}
	return nil
}
