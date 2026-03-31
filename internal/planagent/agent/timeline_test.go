package agent

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/ifireball/fullsend-infra/internal/planagent/github"
)

type pagedTimeline struct {
	pages map[int][]json.RawMessage
}

func (p *pagedTimeline) ListIssueTimelinePage(ctx context.Context, issueNumber int, page, perPage int) ([]json.RawMessage, int, error) {
	items := p.pages[page]
	if page == 1 {
		return items, 2, nil
	}
	return items, 0, nil
}

type pagedGH struct {
	*pagedTimeline
}

func (p *pagedGH) AuthLogin() string { return "plan-bot" }
func (p *pagedGH) GetIssue(ctx context.Context, number int) (github.Issue, error) {
	return github.Issue{}, nil
}
func (p *pagedGH) ListIssueComments(ctx context.Context, issueNumber int) ([]github.IssueComment, error) {
	return nil, nil
}
func (p *pagedGH) EnsureManagedComment(ctx context.Context, issueNumber int, marker, body string) (int64, bool, error) {
	return 0, false, nil
}
func (p *pagedGH) RemovePlanLabel(ctx context.Context, issueNumber int) error { return nil }
func (p *pagedGH) AddIssueReaction(ctx context.Context, issueNumber int, content string) error {
	return nil
}
func (p *pagedGH) RemoveIssueReaction(ctx context.Context, issueNumber int, content string) error {
	return nil
}
func (p *pagedGH) AddIssueCommentReaction(ctx context.Context, commentID int64, content string) error {
	return nil
}
func (p *pagedGH) RemoveIssueCommentReaction(ctx context.Context, commentID int64, content string) error {
	return nil
}

func TestLastPlanLabelAddIllegal_UserNonMaintainer(t *testing.T) {
	t.Parallel()
	maintainers := map[string]struct{}{"alice": {}}
	isAuthorized := func(login, typ string) bool {
		if typ != "User" {
			return false
		}
		_, ok := maintainers[login]
		return ok
	}
	ev := []json.RawMessage{
		mustJSON(t, map[string]any{
			"event":      "labeled",
			"created_at": "2026-03-01T00:00:00Z",
			"label":      map[string]any{"name": "plan"},
			"actor":      map[string]any{"login": "bob", "type": "User"},
		}),
	}
	if !lastPlanLabelAddIllegal(ev, true, isAuthorized) {
		t.Fatalf("expected illegal plan label add by non-maintainer user")
	}
}

func TestLastPlanLabelAddIllegal_UserMaintainer(t *testing.T) {
	t.Parallel()
	maintainers := map[string]struct{}{"alice": {}}
	isAuthorized := func(login, typ string) bool {
		if typ != "User" {
			return false
		}
		_, ok := maintainers[login]
		return ok
	}
	ev := []json.RawMessage{
		mustJSON(t, map[string]any{
			"event":      "labeled",
			"created_at": "2026-03-01T00:00:00Z",
			"label":      map[string]any{"name": "plan"},
			"actor":      map[string]any{"login": "alice", "type": "User"},
		}),
	}
	if lastPlanLabelAddIllegal(ev, true, isAuthorized) {
		t.Fatalf("expected plan label add by maintainer to be legal")
	}
}

func TestIssueEditedUnauthorizedAfterTAuth(t *testing.T) {
	t.Parallel()
	maintainers := map[string]struct{}{"alice": {}}
	isUnauthorized := func(login, typ string) bool {
		if typ == "Bot" {
			return true
		}
		if typ != "User" {
			return true
		}
		_, ok := maintainers[login]
		return !ok
	}
	tauth := mustTime(t, "2026-03-01T00:00:00Z")
	ev := []json.RawMessage{
		mustJSON(t, map[string]any{
			"event":      "labeled",
			"created_at": tRFC3339(tauth),
			"label":      map[string]any{"name": "plan"},
			"actor":      map[string]any{"login": "alice", "type": "User"},
		}),
		mustJSON(t, map[string]any{
			"event":      "renamed",
			"created_at": "2026-03-02T00:00:00Z",
			"actor":      map[string]any{"login": "bob", "type": "User"},
		}),
	}
	if !issueEditedUnauthorizedAfterTAuth(ev, tauth, true, isUnauthorized) {
		t.Fatalf("expected non-maintainer edit after T_auth to be unauthorized")
	}
}

func TestFetchFullTimelinePagination(t *testing.T) {
	t.Parallel()

	p := &pagedTimeline{
		pages: map[int][]json.RawMessage{
			1: {mustJSON(t, map[string]any{
				"event":      "labeled",
				"created_at": "2026-03-01T00:00:00Z",
				"label":      map[string]any{"name": "plan"},
				"actor":      map[string]any{"login": "alice", "type": "User"},
			})},
			2: {mustJSON(t, map[string]any{
				"event":      "unlabeled",
				"created_at": "2026-03-02T00:00:00Z",
				"label":      map[string]any{"name": "plan"},
				"actor":      map[string]any{"login": "alice", "type": "User"},
			})},
		},
	}

	ag := &Agent{GH: &pagedGH{pagedTimeline: p}}
	got, err := ag.fetchFullTimeline(context.Background(), 123)
	if err != nil {
		t.Fatalf("fetchFullTimeline err: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("expected 2 timeline entries, got %d", len(got))
	}
}

func mustTime(t *testing.T, s string) time.Time {
	t.Helper()
	ts, err := time.Parse(time.RFC3339, s)
	if err != nil {
		t.Fatalf("parse time: %v", err)
	}
	return ts
}
