package llm

import (
	"strings"
	"testing"
	"time"

	"github.com/ifireball/fullsend-infra/internal/planagent/policy"
)

func TestBuildPlanPrompt_IncludesIssueAndAuthorizedCommentsOnly(t *testing.T) {
	tauth := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	managedID := int64(999)

	comments := []policy.Comment{
		{
			ID:           managedID,
			AuthorType:   "Bot",
			IsMaintainer: false,
			UpdatedAt:    tauth.Add(-1 * time.Hour),
			Body:         "managed comment should be excluded",
		},
		{
			ID:           1,
			AuthorType:   "User",
			IsMaintainer: false,
			UpdatedAt:    tauth.Add(-1 * time.Minute),
			Body:         "authorized before tauth",
		},
		{
			ID:           2,
			AuthorType:   "User",
			IsMaintainer: false,
			UpdatedAt:    tauth.Add(1 * time.Minute),
			Body:         "unauthorized after tauth",
		},
		{
			ID:           3,
			AuthorType:   "User",
			IsMaintainer: true,
			UpdatedAt:    tauth.Add(24 * time.Hour),
			Body:         "maintainer is authorized even after tauth",
		},
		{
			ID:           4,
			AuthorType:   "User",
			IsMaintainer: true,
			UpdatedAt:    tauth.Add(-24 * time.Hour),
			Body:         "flagged \u202e bidi control should be excluded",
		},
	}

	prompt, err := BuildPlanPrompt(BuildPromptInput{
		IssueTitle:       "Example issue",
		IssueBody:        "The body text.",
		TAuth:            tauth,
		ManagedCommentID: managedID,
		Comments:         comments,
	})
	if err != nil {
		t.Fatalf("BuildPlanPrompt error: %v", err)
	}

	if !strings.Contains(prompt, "Example issue") {
		t.Fatalf("prompt missing issue title; got:\n%s", prompt)
	}
	if !strings.Contains(prompt, "The body text.") {
		t.Fatalf("prompt missing issue body; got:\n%s", prompt)
	}

	if !strings.Contains(prompt, "authorized before tauth") {
		t.Fatalf("prompt missing authorized non-maintainer comment; got:\n%s", prompt)
	}
	if !strings.Contains(prompt, "maintainer is authorized even after tauth") {
		t.Fatalf("prompt missing authorized maintainer comment; got:\n%s", prompt)
	}

	if strings.Contains(prompt, "managed comment should be excluded") {
		t.Fatalf("prompt included excluded managed comment; got:\n%s", prompt)
	}
	if strings.Contains(prompt, "unauthorized after tauth") {
		t.Fatalf("prompt included unauthorized comment; got:\n%s", prompt)
	}
	if strings.Contains(prompt, "bidi control should be excluded") {
		t.Fatalf("prompt included flagged comment; got:\n%s", prompt)
	}

	if !strings.Contains(prompt, "Output only the plan") {
		t.Fatalf("prompt missing explicit output-only instruction; got:\n%s", prompt)
	}
}
