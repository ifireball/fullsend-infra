package github

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"

	gh "github.com/google/go-github/v66/github"
	"golang.org/x/oauth2"
)

const PlanLabel = "plan"

// Client is a small wrapper around go-github tailored for plan-agent operations.
type Client struct {
	owner string
	repo  string

	gh *gh.Client

	authLogin string
}

// Issue is the minimal issue shape the plan agent needs.
type Issue struct {
	Number    int
	Title     string
	Body      string
	Labels    []string
	UpdatedAt time.Time
}

// IssueComment is the minimal comment shape the plan agent needs.
type IssueComment struct {
	ID          int64
	AuthorLogin string
	AuthorType  string
	UpdatedAt   time.Time
	Body        string
}

func NewClientFromEnv(ctx context.Context, owner, repo string) (*Client, error) {
	token := strings.TrimSpace(os.Getenv("GITHUB_TOKEN"))
	if token == "" {
		return nil, errors.New("GITHUB_TOKEN is required")
	}
	return NewClient(ctx, owner, repo, token)
}

func NewClient(ctx context.Context, owner, repo, token string) (*Client, error) {
	if strings.TrimSpace(owner) == "" || strings.TrimSpace(repo) == "" {
		return nil, errors.New("owner and repo are required")
	}
	if strings.TrimSpace(token) == "" {
		return nil, errors.New("token is required")
	}

	ts := oauth2.StaticTokenSource(&oauth2.Token{AccessToken: token})
	httpClient := oauth2.NewClient(ctx, ts)

	client := &Client{
		owner: owner,
		repo:  repo,
		gh:    gh.NewClient(httpClient),
	}

	u, _, err := client.gh.Users.Get(ctx, "")
	if err != nil {
		return nil, fmt.Errorf("get authenticated user: %w", err)
	}
	if u == nil {
		return nil, errors.New("get authenticated user: empty user response")
	}
	client.authLogin = u.GetLogin()

	return client, nil
}

// AuthLogin returns the login of the authenticated user (the bot account for PAT/GITHUB_TOKEN).
func (c *Client) AuthLogin() string {
	if c == nil {
		return ""
	}
	return c.authLogin
}

func (c *Client) GetIssue(ctx context.Context, number int) (Issue, error) {
	iss, _, err := c.gh.Issues.Get(ctx, c.owner, c.repo, number)
	if err != nil {
		return Issue{}, fmt.Errorf("get issue: %w", err)
	}

	labels := make([]string, 0, len(iss.Labels))
	for _, l := range iss.Labels {
		if l == nil {
			continue
		}
		labels = append(labels, l.GetName())
	}

	return Issue{
		Number:    iss.GetNumber(),
		Title:     iss.GetTitle(),
		Body:      iss.GetBody(),
		Labels:    labels,
		UpdatedAt: iss.GetUpdatedAt().Time,
	}, nil
}

func (c *Client) ListIssueComments(ctx context.Context, issueNumber int) ([]IssueComment, error) {
	var out []IssueComment

	opt := &gh.IssueListCommentsOptions{
		ListOptions: gh.ListOptions{PerPage: 100},
	}
	for {
		comments, resp, err := c.gh.Issues.ListComments(ctx, c.owner, c.repo, issueNumber, opt)
		if err != nil {
			return nil, fmt.Errorf("list issue comments: %w", err)
		}
		for _, cm := range comments {
			if cm == nil {
				continue
			}
			u := cm.GetUser()
			if u == nil {
				continue
			}
			out = append(out, IssueComment{
				ID:          cm.GetID(),
				AuthorLogin: u.GetLogin(),
				AuthorType:  u.GetType(),
				UpdatedAt:   cm.GetUpdatedAt().Time,
				Body:        cm.GetBody(),
			})
		}
		if resp == nil || resp.NextPage == 0 {
			break
		}
		opt.Page = resp.NextPage
	}

	return out, nil
}

func (c *Client) AddPlanLabel(ctx context.Context, issueNumber int) error {
	_, _, err := c.gh.Issues.AddLabelsToIssue(ctx, c.owner, c.repo, issueNumber, []string{PlanLabel})
	if err != nil {
		return fmt.Errorf("add plan label: %w", err)
	}
	return nil
}

func (c *Client) RemovePlanLabel(ctx context.Context, issueNumber int) error {
	_, err := c.gh.Issues.RemoveLabelForIssue(ctx, c.owner, c.repo, issueNumber, PlanLabel)
	if err != nil {
		return fmt.Errorf("remove plan label: %w", err)
	}
	return nil
}

// FindManagedCommentByMarker finds the first issue comment containing marker that
// was authored by the authenticated user.
func (c *Client) FindManagedCommentByMarker(ctx context.Context, issueNumber int, marker string) (*IssueComment, error) {
	marker = strings.TrimSpace(marker)
	if marker == "" {
		return nil, errors.New("marker is required")
	}

	opt := &gh.IssueListCommentsOptions{
		ListOptions: gh.ListOptions{PerPage: 100},
	}
	for {
		comments, resp, err := c.gh.Issues.ListComments(ctx, c.owner, c.repo, issueNumber, opt)
		if err != nil {
			return nil, fmt.Errorf("find managed comment: list issue comments: %w", err)
		}
		for _, cm := range comments {
			if cm == nil {
				continue
			}
			u := cm.GetUser()
			if u == nil {
				continue
			}
			if u.GetLogin() != c.authLogin {
				continue
			}
			body := cm.GetBody()
			if !strings.Contains(body, marker) {
				continue
			}
			found := &IssueComment{
				ID:          cm.GetID(),
				AuthorLogin: u.GetLogin(),
				AuthorType:  u.GetType(),
				UpdatedAt:   cm.GetUpdatedAt().Time,
				Body:        body,
			}
			return found, nil
		}
		if resp == nil || resp.NextPage == 0 {
			return nil, nil
		}
		opt.Page = resp.NextPage
	}
}

func (c *Client) CreateIssueComment(ctx context.Context, issueNumber int, body string) (int64, error) {
	ic := &gh.IssueComment{Body: gh.String(body)}
	created, _, err := c.gh.Issues.CreateComment(ctx, c.owner, c.repo, issueNumber, ic)
	if err != nil {
		return 0, fmt.Errorf("create issue comment: %w", err)
	}
	return created.GetID(), nil
}

func (c *Client) PatchIssueComment(ctx context.Context, commentID int64, body string) error {
	ic := &gh.IssueComment{Body: gh.String(body)}
	_, _, err := c.gh.Issues.EditComment(ctx, c.owner, c.repo, commentID, ic)
	if err != nil {
		return fmt.Errorf("patch issue comment: %w", err)
	}
	return nil
}

// EnsureManagedComment finds a comment containing marker and patches it; if none exists, it creates one.
// If the provided body does not contain marker, marker is appended to the end.
func (c *Client) EnsureManagedComment(ctx context.Context, issueNumber int, marker, body string) (commentID int64, created bool, err error) {
	marker = strings.TrimSpace(marker)
	if marker == "" {
		return 0, false, errors.New("marker is required")
	}
	if !strings.Contains(body, marker) {
		body = strings.TrimRight(body, "\n") + "\n\n" + marker + "\n"
	}
	existing, err := c.FindManagedCommentByMarker(ctx, issueNumber, marker)
	if err != nil {
		return 0, false, err
	}
	if existing == nil {
		id, err := c.CreateIssueComment(ctx, issueNumber, body)
		return id, true, err
	}
	if err := c.PatchIssueComment(ctx, existing.ID, body); err != nil {
		return 0, false, err
	}
	return existing.ID, false, nil
}

func (c *Client) AddIssueReaction(ctx context.Context, issueNumber int, content string) error {
	_, _, err := c.gh.Reactions.CreateIssueReaction(ctx, c.owner, c.repo, issueNumber, content)
	if err != nil {
		return fmt.Errorf("add issue reaction: %w", err)
	}
	return nil
}

func (c *Client) RemoveIssueReaction(ctx context.Context, issueNumber int, content string) error {
	return c.removeReaction(
		ctx,
		func(ctx context.Context, opt *gh.ListOptions) ([]*gh.Reaction, *gh.Response, error) {
			return c.gh.Reactions.ListIssueReactions(ctx, c.owner, c.repo, issueNumber, opt)
		},
		func(ctx context.Context, reactionID int64) error {
			_, err := c.gh.Reactions.DeleteIssueReaction(ctx, c.owner, c.repo, issueNumber, reactionID)
			return err
		},
		content,
	)
}

func (c *Client) AddIssueCommentReaction(ctx context.Context, commentID int64, content string) error {
	_, _, err := c.gh.Reactions.CreateIssueCommentReaction(ctx, c.owner, c.repo, commentID, content)
	if err != nil {
		return fmt.Errorf("add issue comment reaction: %w", err)
	}
	return nil
}

func (c *Client) RemoveIssueCommentReaction(ctx context.Context, commentID int64, content string) error {
	return c.removeReaction(
		ctx,
		func(ctx context.Context, opt *gh.ListOptions) ([]*gh.Reaction, *gh.Response, error) {
			return c.gh.Reactions.ListIssueCommentReactions(ctx, c.owner, c.repo, commentID, opt)
		},
		func(ctx context.Context, reactionID int64) error {
			_, err := c.gh.Reactions.DeleteIssueCommentReaction(ctx, c.owner, c.repo, commentID, reactionID)
			return err
		},
		content,
	)
}

func (c *Client) removeReaction(
	ctx context.Context,
	list func(context.Context, *gh.ListOptions) ([]*gh.Reaction, *gh.Response, error),
	del func(context.Context, int64) error,
	content string,
) error {
	content = strings.TrimSpace(content)
	if content == "" {
		return errors.New("reaction content is required")
	}

	opt := &gh.ListOptions{PerPage: 100}
	for {
		reactions, resp, err := list(ctx, opt)
		if err != nil {
			return fmt.Errorf("list reactions: %w", err)
		}
		for _, r := range reactions {
			if r == nil {
				continue
			}
			if r.GetContent() != content {
				continue
			}
			u := r.GetUser()
			if u == nil {
				continue
			}
			if u.GetLogin() != c.authLogin {
				continue
			}
			if err := del(ctx, r.GetID()); err != nil {
				return fmt.Errorf("delete reaction: %w", err)
			}
		}
		if resp == nil || resp.NextPage == 0 {
			return nil
		}
		opt.Page = resp.NextPage
	}
}

// ListIssueTimelinePage returns raw timeline entries for the issue timeline endpoint.
//
// This endpoint is used later for:
//   - label timeline (to compute T_auth)
//   - issue edited events / cross-checks against T_auth
//
// Pagination scaffolding is implemented now; parsing into typed policy events is left to the orchestrator layer.
//
// Note: historically the timeline API required preview headers; if the API returns 415/406,
// set Accept to the current GitHub media type expected for timelines.
func (c *Client) ListIssueTimelinePage(ctx context.Context, issueNumber int, page, perPage int) (items []json.RawMessage, nextPage int, err error) {
	if perPage <= 0 {
		perPage = 100
	}
	u := fmt.Sprintf("repos/%s/%s/issues/%d/timeline?page=%d&per_page=%d", c.owner, c.repo, issueNumber, page, perPage)

	req, err := c.gh.NewRequest("GET", u, nil)
	if err != nil {
		return nil, 0, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")

	var raw []json.RawMessage
	resp, err := c.do(ctx, req, &raw)
	if err != nil {
		return nil, 0, err
	}
	if resp != nil {
		nextPage = resp.NextPage
	}
	return raw, nextPage, nil
}

func (c *Client) do(ctx context.Context, req *http.Request, v any) (*gh.Response, error) {
	resp, err := c.gh.Do(ctx, req, v)
	if err != nil {
		return nil, err
	}
	return resp, nil
}
