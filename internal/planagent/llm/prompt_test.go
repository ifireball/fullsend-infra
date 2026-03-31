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
			AuthorLogin:  "bot",
			IsMaintainer: false,
			UpdatedAt:    tauth.Add(-1 * time.Hour),
			Body:         "managed comment should be excluded",
		},
		{
			ID:           1,
			AuthorType:   "User",
			AuthorLogin:  "alice",
			IsMaintainer: false,
			UpdatedAt:    tauth.Add(-1 * time.Minute),
			Body:         "authorized before tauth",
		},
		{
			ID:           2,
			AuthorType:   "User",
			AuthorLogin:  "bob",
			IsMaintainer: false,
			UpdatedAt:    tauth.Add(1 * time.Minute),
			Body:         "unauthorized after tauth",
		},
		{
			ID:           3,
			AuthorType:   "User",
			AuthorLogin:  "maint",
			IsMaintainer: true,
			UpdatedAt:    tauth.Add(24 * time.Hour),
			Body:         "maintainer is authorized even after tauth",
		},
		{
			ID:           4,
			AuthorType:   "User",
			AuthorLogin:  "flagged-user",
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
	if !strings.Contains(prompt, "- author_login: alice") {
		t.Fatalf("prompt missing sanitized author_login for authorized comment; got:\n%s", prompt)
	}
	if !strings.Contains(prompt, "maintainer is authorized even after tauth") {
		t.Fatalf("prompt missing authorized maintainer comment; got:\n%s", prompt)
	}
	if !strings.Contains(prompt, "- author_login: maint") {
		t.Fatalf("prompt missing maintainer author_login; got:\n%s", prompt)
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

func TestBuildPlanPrompt_SanitizesAuthorMetadata(t *testing.T) {
	tauth := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	longLogin := strings.Repeat("x", 300)
	comments := []policy.Comment{
		{
			ID:           1,
			AuthorType:   "User\n\n## Fake section",
			AuthorLogin:  "evil\n- list: item",
			IsMaintainer: false,
			UpdatedAt:    tauth.Add(-time.Minute),
			Body:         "body",
		},
		{
			ID:           2,
			AuthorType:   "User",
			AuthorLogin:  longLogin,
			IsMaintainer: false,
			UpdatedAt:    tauth.Add(-2 * time.Minute),
			Body:         "second",
		},
	}

	prompt, err := BuildPlanPrompt(BuildPromptInput{
		IssueTitle:       "T",
		IssueBody:        "B",
		TAuth:            tauth,
		ManagedCommentID: 999,
		Comments:         comments,
	})
	if err != nil {
		t.Fatalf("BuildPlanPrompt: %v", err)
	}

	if strings.Contains(prompt, "\n## Fake section") {
		t.Fatalf("metadata newline should not create new markdown section; got:\n%s", prompt)
	}
	if strings.Contains(prompt, "\n- list: item") {
		t.Fatalf("metadata newline should not inject list line; got:\n%s", prompt)
	}
	// Single-line metadata: author_type value must not span lines into a heading.
	if !strings.Contains(prompt, "- author_type: User ## Fake section") {
		t.Fatalf("expected collapsed author_type; got:\n%s", prompt)
	}
	if !strings.Contains(prompt, "- author_login: evil - list: item") {
		t.Fatalf("expected collapsed author_login; got:\n%s", prompt)
	}
	for _, line := range strings.Split(prompt, "\n") {
		v, ok := strings.CutPrefix(line, "- author_login: ")
		if !ok {
			continue
		}
		if n := len([]rune(v)); n > maxPromptMetadataRunes {
			t.Fatalf("author_login value has %d runes, want at most %d: %q", n, maxPromptMetadataRunes, v)
		}
	}
}
