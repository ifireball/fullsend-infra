package agent

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ifireball/fullsend-infra/internal/planagent/config"
	"github.com/ifireball/fullsend-infra/internal/planagent/github"
	"github.com/ifireball/fullsend-infra/internal/planagent/text"
)

func tRFC3339(t time.Time) string {
	return t.UTC().Format(time.RFC3339)
}

func mustJSON(t *testing.T, v any) json.RawMessage {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

type fakeRunner struct {
	out   string
	err   error
	calls int
}

func (f *fakeRunner) GeneratePlan(ctx context.Context, prompt string) (string, error) {
	f.calls++
	if f.err != nil {
		return "", f.err
	}
	return f.out, nil
}

type fakeGH struct {
	authLogin string
	issue     github.Issue
	comments  []github.IssueComment
	timeline  []json.RawMessage

	nextCommentID int64

	removePlanCalls int
	ensuredBodies   []string

	issueReactionAdds   []string
	commentReactionAdds map[int64][]string

	failAddIssueReactionOnce error
	failEnsureManagedOnce    error
}

func newFakeGH() *fakeGH {
	return &fakeGH{
		nextCommentID:       10000,
		commentReactionAdds: make(map[int64][]string),
	}
}

func (f *fakeGH) AuthLogin() string { return f.authLogin }

func (f *fakeGH) GetIssue(ctx context.Context, number int) (github.Issue, error) {
	return f.issue, nil
}

func (f *fakeGH) ListIssueComments(ctx context.Context, issueNumber int) ([]github.IssueComment, error) {
	out := make([]github.IssueComment, len(f.comments))
	copy(out, f.comments)
	return out, nil
}

func (f *fakeGH) ListIssueTimelinePage(ctx context.Context, issueNumber int, page, perPage int) ([]json.RawMessage, int, error) {
	if page != 1 {
		return nil, 0, nil
	}
	return f.timeline, 0, nil
}

func (f *fakeGH) EnsureManagedComment(ctx context.Context, issueNumber int, marker, body string) (int64, bool, error) {
	if f.failEnsureManagedOnce != nil {
		err := f.failEnsureManagedOnce
		f.failEnsureManagedOnce = nil
		return 0, false, err
	}
	f.ensuredBodies = append(f.ensuredBodies, body)
	for i := range f.comments {
		c := &f.comments[i]
		if c.AuthorLogin == f.authLogin && strings.Contains(c.Body, marker) {
			c.Body = body
			return c.ID, false, nil
		}
	}
	f.nextCommentID++
	id := f.nextCommentID
	f.comments = append(f.comments, github.IssueComment{
		ID:          id,
		AuthorLogin: f.authLogin,
		AuthorType:  "User",
		UpdatedAt:   time.Now().UTC(),
		Body:        body,
	})
	return id, true, nil
}

func (f *fakeGH) RemovePlanLabel(ctx context.Context, issueNumber int) error {
	f.removePlanCalls++
	var keep []string
	for _, l := range f.issue.Labels {
		if l != github.PlanLabel {
			keep = append(keep, l)
		}
	}
	f.issue.Labels = keep
	return nil
}

func (f *fakeGH) AddIssueReaction(ctx context.Context, issueNumber int, content string) error {
	if f.failAddIssueReactionOnce != nil {
		err := f.failAddIssueReactionOnce
		f.failAddIssueReactionOnce = nil
		return err
	}
	f.issueReactionAdds = append(f.issueReactionAdds, content)
	return nil
}

func (f *fakeGH) RemoveIssueReaction(ctx context.Context, issueNumber int, content string) error {
	return nil
}

func (f *fakeGH) AddIssueCommentReaction(ctx context.Context, commentID int64, content string) error {
	f.commentReactionAdds[commentID] = append(f.commentReactionAdds[commentID], content)
	return nil
}

func (f *fakeGH) RemoveIssueCommentReaction(ctx context.Context, commentID int64, content string) error {
	return nil
}

func maintainerCfg() config.Config {
	return config.Config{
		ManagedCommentMarker: text.ManagedCommentMarker,
		MaintainerLogins:     map[string]struct{}{"alice": {}},
	}
}

func TestRun_PlanPresent_UnauthorizedComment_RemovesLabelNoLLM(t *testing.T) {
	t.Parallel()
	tauth := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	after := tauth.Add(time.Hour)

	fh := newFakeGH()
	fh.authLogin = "plan-bot"
	fh.issue = github.Issue{
		Number: 42,
		Title:  "T",
		Body:   "body",
		Labels: []string{github.PlanLabel},
	}
	fh.timeline = []json.RawMessage{
		mustJSON(t, map[string]any{
			"event":      "labeled",
			"created_at": tRFC3339(tauth),
			"label":      map[string]any{"name": "plan"},
			"actor":      map[string]any{"login": "alice", "type": "User"},
		}),
	}
	fh.comments = []github.IssueComment{
		{
			ID:          100,
			AuthorLogin: fh.authLogin,
			AuthorType:  "User",
			UpdatedAt:   tauth,
			Body:        "intro\n\n" + text.ManagedCommentMarker + "\n",
		},
		{
			ID:          2,
			AuthorLogin: "eve",
			AuthorType:  "User",
			UpdatedAt:   after,
			Body:        "unauthorized comment",
		},
	}

	fr := &fakeRunner{out: "must not run"}
	ag := &Agent{Config: maintainerCfg(), GH: fh, LLM: fr}

	if err := ag.Run(context.Background(), 42, ModeRun); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if fr.calls != 0 {
		t.Fatalf("LLM calls = %d, want 0", fr.calls)
	}
	if fh.removePlanCalls != 1 {
		t.Fatalf("RemovePlanLabel calls = %d, want 1", fh.removePlanCalls)
	}
	last := fh.ensuredBodies[len(fh.ensuredBodies)-1]
	if !strings.Contains(last, "## Plan outdated — unauthorized content") {
		t.Fatalf("expected unauthorized banner in managed comment, got:\n%s", last)
	}
	if got := fh.commentReactionAdds[2]; len(got) == 0 || got[len(got)-1] != "confused" {
		t.Fatalf("comment 2 reactions: %+v", fh.commentReactionAdds[2])
	}
	if got := fh.issueReactionAdds; len(got) == 0 || got[len(got)-1] != "confused" {
		t.Fatalf("issue reactions: %+v", fh.issueReactionAdds)
	}
}

func TestRun_PlanPresent_Clean_CallsLLMUpdatesPlan(t *testing.T) {
	t.Parallel()
	tauth := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)

	fh := newFakeGH()
	fh.authLogin = "plan-bot"
	fh.issue = github.Issue{
		Number: 1,
		Title:  "Title",
		Body:   "Desc",
		Labels: []string{github.PlanLabel},
	}
	fh.timeline = []json.RawMessage{
		mustJSON(t, map[string]any{
			"event":      "labeled",
			"created_at": tRFC3339(tauth),
			"label":      map[string]any{"name": "plan"},
			"actor":      map[string]any{"login": "alice", "type": "User"},
		}),
	}
	fh.comments = []github.IssueComment{
		{
			ID:          200,
			AuthorLogin: fh.authLogin,
			AuthorType:  "User",
			UpdatedAt:   tauth,
			Body:        text.ManagedCommentMarker + "\n",
		},
		{
			ID:          3,
			AuthorLogin: "alice",
			AuthorType:  "User",
			UpdatedAt:   tauth.Add(time.Minute),
			Body:        "maintainer note",
		},
	}

	fr := &fakeRunner{out: "- step one\n- step two"}
	ag := &Agent{Config: maintainerCfg(), GH: fh, LLM: fr}

	if err := ag.Run(context.Background(), 1, ModeRun); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if fr.calls != 1 {
		t.Fatalf("LLM calls = %d, want 1", fr.calls)
	}
	if fh.removePlanCalls != 0 {
		t.Fatalf("RemovePlanLabel should not run, got %d calls", fh.removePlanCalls)
	}
	last := fh.ensuredBodies[len(fh.ensuredBodies)-1]
	if !strings.Contains(last, "## Plan up to date") || !strings.Contains(last, "step one") {
		t.Fatalf("expected plan banner and body, got:\n%s", last)
	}
	if got := fh.issueReactionAdds; len(got) == 0 || got[len(got)-1] != "+1" {
		t.Fatalf("issue reactions: %+v", fh.issueReactionAdds)
	}
	if got := fh.commentReactionAdds[3]; len(got) == 0 || got[len(got)-1] != "+1" {
		t.Fatalf("comment 3 reactions: %+v", got)
	}
}

func TestRun_Classify_AuthorizedPlan_WritesLlmAllowedTrue(t *testing.T) {
	tauth := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)

	outPath := filepath.Join(t.TempDir(), "gh_out")
	if err := os.WriteFile(outPath, nil, 0644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GITHUB_OUTPUT", outPath)

	fh := newFakeGH()
	fh.authLogin = "plan-bot"
	fh.issue = github.Issue{
		Number: 1,
		Title:  "Title",
		Body:   "Desc",
		Labels: []string{github.PlanLabel},
	}
	fh.timeline = []json.RawMessage{
		mustJSON(t, map[string]any{
			"event":      "labeled",
			"created_at": tRFC3339(tauth),
			"label":      map[string]any{"name": "plan"},
			"actor":      map[string]any{"login": "alice", "type": "User"},
		}),
	}
	fh.comments = []github.IssueComment{
		{
			ID:          200,
			AuthorLogin: fh.authLogin,
			AuthorType:  "User",
			UpdatedAt:   tauth,
			Body:        text.ManagedCommentMarker + "\n",
		},
		{
			ID:          3,
			AuthorLogin: "alice",
			AuthorType:  "User",
			UpdatedAt:   tauth.Add(time.Minute),
			Body:        "maintainer note",
		},
	}

	fr := &fakeRunner{out: "must not run"}
	ag := &Agent{Config: maintainerCfg(), GH: fh, LLM: fr}

	if err := ag.Run(context.Background(), 1, ModeClassify); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if fr.calls != 0 {
		t.Fatalf("LLM calls = %d, want 0", fr.calls)
	}
	b, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(string(b)) != "llm_allowed=true" {
		t.Fatalf("GITHUB_OUTPUT: %q", string(b))
	}
}

func TestRun_Classify_Unauthorized_WritesLlmAllowedFalse(t *testing.T) {
	tauth := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	after := tauth.Add(time.Hour)

	outPath := filepath.Join(t.TempDir(), "gh_out")
	if err := os.WriteFile(outPath, nil, 0644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GITHUB_OUTPUT", outPath)

	fh := newFakeGH()
	fh.authLogin = "plan-bot"
	fh.issue = github.Issue{
		Number: 42,
		Title:  "T",
		Body:   "body",
		Labels: []string{github.PlanLabel},
	}
	fh.timeline = []json.RawMessage{
		mustJSON(t, map[string]any{
			"event":      "labeled",
			"created_at": tRFC3339(tauth),
			"label":      map[string]any{"name": "plan"},
			"actor":      map[string]any{"login": "alice", "type": "User"},
		}),
	}
	fh.comments = []github.IssueComment{
		{
			ID:          100,
			AuthorLogin: fh.authLogin,
			AuthorType:  "User",
			UpdatedAt:   tauth,
			Body:        "intro\n\n" + text.ManagedCommentMarker + "\n",
		},
		{
			ID:          2,
			AuthorLogin: "eve",
			AuthorType:  "User",
			UpdatedAt:   after,
			Body:        "unauthorized comment",
		},
	}

	fr := &fakeRunner{out: "must not run"}
	ag := &Agent{Config: maintainerCfg(), GH: fh, LLM: fr}

	if err := ag.Run(context.Background(), 42, ModeClassify); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if fr.calls != 0 {
		t.Fatalf("LLM calls = %d, want 0", fr.calls)
	}
	b, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(string(b)) != "llm_allowed=false" {
		t.Fatalf("GITHUB_OUTPUT: %q", string(b))
	}
}

func TestRun_PlanAddedByBot_RemovesLabel(t *testing.T) {
	t.Parallel()
	ts := time.Date(2026, 3, 5, 0, 0, 0, 0, time.UTC)

	fh := newFakeGH()
	fh.authLogin = "plan-bot"
	fh.issue = github.Issue{
		Number: 7,
		Title:  "x",
		Body:   "y",
		Labels: []string{github.PlanLabel},
	}
	fh.timeline = []json.RawMessage{
		mustJSON(t, map[string]any{
			"event":      "labeled",
			"created_at": tRFC3339(ts),
			"label":      map[string]any{"name": "plan"},
			"actor":      map[string]any{"login": "github-actions[bot]", "type": "Bot"},
		}),
	}
	fh.comments = []github.IssueComment{
		{
			ID:          300,
			AuthorLogin: fh.authLogin,
			AuthorType:  "User",
			UpdatedAt:   ts,
			Body:        text.ManagedCommentMarker + "\n",
		},
	}

	fr := &fakeRunner{out: "ok plan"}
	ag := &Agent{Config: maintainerCfg(), GH: fh, LLM: fr}

	if err := ag.Run(context.Background(), 7, ModeRun); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if fr.calls != 0 {
		t.Fatalf("LLM should not run, calls=%d", fr.calls)
	}
	if fh.removePlanCalls != 1 {
		t.Fatalf("RemovePlanLabel = %d, want 1", fh.removePlanCalls)
	}
	last := fh.ensuredBodies[len(fh.ensuredBodies)-1]
	if !strings.Contains(last, "unauthorized") {
		t.Fatalf("expected unauthorized banner: %s", last)
	}
}

func TestRun_PlanAddedByNonMaintainerUser_RemovesLabel(t *testing.T) {
	t.Parallel()
	ts := time.Date(2026, 3, 5, 0, 0, 0, 0, time.UTC)

	fh := newFakeGH()
	fh.authLogin = "plan-bot"
	fh.issue = github.Issue{
		Number: 8,
		Title:  "x",
		Body:   "y",
		Labels: []string{github.PlanLabel},
	}
	fh.timeline = []json.RawMessage{
		mustJSON(t, map[string]any{
			"event":      "labeled",
			"created_at": tRFC3339(ts),
			"label":      map[string]any{"name": "plan"},
			"actor":      map[string]any{"login": "eve", "type": "User"},
		}),
	}
	fh.comments = []github.IssueComment{
		{
			ID:          310,
			AuthorLogin: fh.authLogin,
			AuthorType:  "User",
			UpdatedAt:   ts,
			Body:        text.ManagedCommentMarker + "\n",
		},
	}

	fr := &fakeRunner{out: "ok plan"}
	ag := &Agent{Config: maintainerCfg(), GH: fh, LLM: fr}

	if err := ag.Run(context.Background(), 8, ModeRun); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if fr.calls != 0 {
		t.Fatalf("LLM should not run, calls=%d", fr.calls)
	}
	if fh.removePlanCalls != 1 {
		t.Fatalf("RemovePlanLabel = %d, want 1", fh.removePlanCalls)
	}
	last := fh.ensuredBodies[len(fh.ensuredBodies)-1]
	if !strings.Contains(last, "unauthorized") {
		t.Fatalf("expected unauthorized banner: %s", last)
	}
}

func TestRun_IssueEditedAfterTAuthByNonMaintainer_RemovesLabelNoLLM(t *testing.T) {
	t.Parallel()
	tauth := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)

	fh := newFakeGH()
	fh.authLogin = "plan-bot"
	fh.issue = github.Issue{
		Number: 10,
		Title:  "ok",
		Body:   "ok",
		Labels: []string{github.PlanLabel},
	}
	fh.timeline = []json.RawMessage{
		mustJSON(t, map[string]any{
			"event":      "labeled",
			"created_at": tRFC3339(tauth),
			"label":      map[string]any{"name": "plan"},
			"actor":      map[string]any{"login": "alice", "type": "User"},
		}),
		mustJSON(t, map[string]any{
			"event":      "edited",
			"created_at": tRFC3339(tauth.Add(time.Hour)),
			"actor":      map[string]any{"login": "eve", "type": "User"},
		}),
	}
	fh.comments = []github.IssueComment{
		{
			ID:          320,
			AuthorLogin: fh.authLogin,
			AuthorType:  "User",
			UpdatedAt:   tauth,
			Body:        text.ManagedCommentMarker + "\n",
		},
	}

	fr := &fakeRunner{out: "ok plan"}
	ag := &Agent{Config: maintainerCfg(), GH: fh, LLM: fr}

	if err := ag.Run(context.Background(), 10, ModeRun); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if fr.calls != 0 {
		t.Fatalf("LLM should not run, calls=%d", fr.calls)
	}
	if fh.removePlanCalls != 1 {
		t.Fatalf("RemovePlanLabel = %d, want 1", fh.removePlanCalls)
	}
	if got := fh.issueReactionAdds; len(got) == 0 || got[len(got)-1] != "confused" {
		t.Fatalf("issue reactions: %+v", fh.issueReactionAdds)
	}
}

func TestRun_GitHubOpsError_KeepsLabelAndRendersOperational(t *testing.T) {
	t.Parallel()
	tauth := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)

	fh := newFakeGH()
	fh.authLogin = "plan-bot"
	fh.failAddIssueReactionOnce = errors.New("rate limited")
	fh.issue = github.Issue{
		Number: 11,
		Title:  "ok",
		Body:   "ok",
		Labels: []string{github.PlanLabel},
	}
	fh.timeline = []json.RawMessage{
		mustJSON(t, map[string]any{
			"event":      "labeled",
			"created_at": tRFC3339(tauth),
			"label":      map[string]any{"name": "plan"},
			"actor":      map[string]any{"login": "alice", "type": "User"},
		}),
	}
	fh.comments = []github.IssueComment{
		{
			ID:          330,
			AuthorLogin: fh.authLogin,
			AuthorType:  "User",
			UpdatedAt:   tauth,
			Body:        text.ManagedCommentMarker + "\n",
		},
	}

	fr := &fakeRunner{out: "ok plan"}
	ag := &Agent{Config: maintainerCfg(), GH: fh, LLM: fr}

	err := ag.Run(context.Background(), 11, ModeRun)
	if err == nil || !IsOperationalError(err) {
		t.Fatalf("expected OperationalError, got %v", err)
	}
	if fh.removePlanCalls != 0 {
		t.Fatalf("plan label must remain: RemovePlanLabel calls = %d", fh.removePlanCalls)
	}
	last := fh.ensuredBodies[len(fh.ensuredBodies)-1]
	if !strings.Contains(last, "## Operational error") || !strings.Contains(last, "rate limited") {
		t.Fatalf("expected operational section in comment:\n%s", last)
	}
}

func TestRun_GitHubOpsError_OnEnsureManagedComment_KeepsLabel(t *testing.T) {
	t.Parallel()
	tauth := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)

	fh := newFakeGH()
	fh.authLogin = "plan-bot"
	fh.failEnsureManagedOnce = errors.New("write failed")
	fh.issue = github.Issue{
		Number: 15,
		Title:  "ok",
		Body:   "ok",
		Labels: []string{github.PlanLabel},
	}
	fh.timeline = []json.RawMessage{
		mustJSON(t, map[string]any{
			"event":      "labeled",
			"created_at": tRFC3339(tauth),
			"label":      map[string]any{"name": "plan"},
			"actor":      map[string]any{"login": "alice", "type": "User"},
		}),
	}
	fh.comments = []github.IssueComment{
		{
			ID:          700,
			AuthorLogin: fh.authLogin,
			AuthorType:  "User",
			UpdatedAt:   tauth,
			Body:        text.ManagedCommentMarker + "\n",
		},
	}

	fr := &fakeRunner{out: "ok plan"}
	ag := &Agent{Config: maintainerCfg(), GH: fh, LLM: fr}

	err := ag.Run(context.Background(), 15, ModeRun)
	if err == nil || !IsOperationalError(err) {
		t.Fatalf("expected OperationalError, got %v", err)
	}
	if fh.removePlanCalls != 0 {
		t.Fatalf("plan label must remain: RemovePlanLabel calls = %d", fh.removePlanCalls)
	}
	// The best-effort operational update may also fail (same injected error), but it must not strip the label.
}

func TestRun_LLMOpsError_KeepsLabelAndRendersOperational(t *testing.T) {
	t.Parallel()
	tauth := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)

	fh := newFakeGH()
	fh.authLogin = "plan-bot"
	fh.issue = github.Issue{
		Number: 9,
		Title:  "ok",
		Body:   "ok",
		Labels: []string{github.PlanLabel},
	}
	fh.timeline = []json.RawMessage{
		mustJSON(t, map[string]any{
			"event":      "labeled",
			"created_at": tRFC3339(tauth),
			"label":      map[string]any{"name": "plan"},
			"actor":      map[string]any{"login": "alice", "type": "User"},
		}),
	}
	prevPlan := "## Plan up to date\n\nold plan body\n\n" + text.ManagedCommentMarker
	fh.comments = []github.IssueComment{
		{
			ID:          400,
			AuthorLogin: fh.authLogin,
			AuthorType:  "User",
			UpdatedAt:   tauth,
			Body:        prevPlan,
		},
	}

	llmErr := errors.New("vertex rate limited")
	fr := &fakeRunner{err: llmErr}
	ag := &Agent{Config: maintainerCfg(), GH: fh, LLM: fr}

	err := ag.Run(context.Background(), 9, ModeRun)
	if err == nil || !IsOperationalError(err) {
		t.Fatalf("expected OperationalError, got %v", err)
	}
	if !strings.Contains(err.Error(), "rate limited") {
		t.Fatalf("expected wrapped LLM error: %v", err)
	}
	if fh.removePlanCalls != 0 {
		t.Fatalf("plan label must remain: RemovePlanLabel calls = %d", fh.removePlanCalls)
	}
	last := fh.ensuredBodies[len(fh.ensuredBodies)-1]
	if !strings.Contains(last, "## Operational error") || !strings.Contains(last, "rate limited") {
		t.Fatalf("expected operational section in comment:\n%s", last)
	}
	if !strings.Contains(last, "old plan body") {
		t.Fatalf("expected prior plan preserved: %s", last)
	}
	if !issueHasPlanLabel(fh.issue) {
		t.Fatal("plan label should remain after LLM operational failure")
	}
}

func TestRun_LLMEmptyOutput_TreatedAsOperational(t *testing.T) {
	t.Parallel()
	tauth := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)

	fh := newFakeGH()
	fh.authLogin = "plan-bot"
	fh.issue = github.Issue{
		Number: 13,
		Title:  "ok",
		Body:   "ok",
		Labels: []string{github.PlanLabel},
	}
	fh.timeline = []json.RawMessage{
		mustJSON(t, map[string]any{
			"event":      "labeled",
			"created_at": tRFC3339(tauth),
			"label":      map[string]any{"name": "plan"},
			"actor":      map[string]any{"login": "alice", "type": "User"},
		}),
	}
	// Managed comment is still intro-shaped (no '## Plan up to date' marker).
	fh.comments = []github.IssueComment{
		{
			ID:          500,
			AuthorLogin: fh.authLogin,
			AuthorType:  "User",
			UpdatedAt:   tauth,
			Body:        "intro\n\n" + text.ManagedCommentMarker + "\n",
		},
	}

	fr := &fakeRunner{out: ""}
	ag := &Agent{Config: maintainerCfg(), GH: fh, LLM: fr}

	err := ag.Run(context.Background(), 13, ModeRun)
	if err == nil || !IsOperationalError(err) {
		t.Fatalf("expected OperationalError, got %v", err)
	}
	if fh.removePlanCalls != 0 {
		t.Fatalf("plan label must remain: RemovePlanLabel calls = %d", fh.removePlanCalls)
	}
	last := fh.ensuredBodies[len(fh.ensuredBodies)-1]
	if !strings.Contains(last, "## Operational error") || !strings.Contains(last, "empty output") {
		t.Fatalf("expected operational section in comment:\n%s", last)
	}
	if !strings.Contains(last, "## No plan yet") {
		t.Fatalf("expected intro template to remain, got:\n%s", last)
	}
}

func TestRun_LLMEmptyOutput_PlanPhase_PreservesPriorPlan(t *testing.T) {
	t.Parallel()
	tauth := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)

	fh := newFakeGH()
	fh.authLogin = "plan-bot"
	fh.issue = github.Issue{
		Number: 14,
		Title:  "ok",
		Body:   "ok",
		Labels: []string{github.PlanLabel},
	}
	fh.timeline = []json.RawMessage{
		mustJSON(t, map[string]any{
			"event":      "labeled",
			"created_at": tRFC3339(tauth),
			"label":      map[string]any{"name": "plan"},
			"actor":      map[string]any{"login": "alice", "type": "User"},
		}),
	}
	prevPlan := "## Plan up to date\n\nold plan body\n\n" + text.ManagedCommentMarker
	fh.comments = []github.IssueComment{
		{
			ID:          600,
			AuthorLogin: fh.authLogin,
			AuthorType:  "User",
			UpdatedAt:   tauth,
			Body:        prevPlan,
		},
	}

	fr := &fakeRunner{out: ""}
	ag := &Agent{Config: maintainerCfg(), GH: fh, LLM: fr}

	err := ag.Run(context.Background(), 14, ModeRun)
	if err == nil || !IsOperationalError(err) {
		t.Fatalf("expected OperationalError, got %v", err)
	}
	if fh.removePlanCalls != 0 {
		t.Fatalf("plan label must remain: RemovePlanLabel calls = %d", fh.removePlanCalls)
	}
	last := fh.ensuredBodies[len(fh.ensuredBodies)-1]
	if !strings.Contains(last, "## Operational error") || !strings.Contains(last, "empty output") {
		t.Fatalf("expected operational section in comment:\n%s", last)
	}
	if !strings.Contains(last, "old plan body") {
		t.Fatalf("expected prior plan preserved, got:\n%s", last)
	}
}
