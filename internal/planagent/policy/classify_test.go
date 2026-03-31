package policy

import (
	"testing"
	"time"
)

func TestClassifyComment_NonMaintainerAfterTAuth_IsUnauthorized(t *testing.T) {
	tauth := time.Date(2026, 3, 2, 0, 0, 0, 0, time.UTC)
	c := Comment{
		ID:           1,
		AuthorType:   "User",
		IsMaintainer: false,
		UpdatedAt:    time.Date(2026, 3, 3, 0, 0, 0, 0, time.UTC),
		Body:         "hello",
	}
	res := ClassifyComment(tauth, 999, c) // 999 = managed comment id; c.ID is not managed
	if res.Authorized {
		t.Fatalf("expected unauthorized")
	}
	if res.Excluded {
		t.Fatalf("expected not excluded")
	}
	if res.Flagged {
		t.Fatalf("expected not flagged for clean body")
	}
}

func TestClassifyComment_ManagedComment_IsExcluded(t *testing.T) {
	tauth := time.Date(2026, 3, 2, 0, 0, 0, 0, time.UTC)
	c := Comment{ID: 999, AuthorType: "Bot", UpdatedAt: time.Now(), Body: "managed"}
	res := ClassifyComment(tauth, 999, c)
	if !res.Excluded {
		t.Fatalf("expected excluded")
	}
	if res.Authorized {
		t.Fatalf("excluded comment should not be authorized")
	}
	if res.Flagged {
		t.Fatalf("excluded managed comment should not be flagged")
	}
}

func TestClassifyComment_Maintainer_IsAuthorized(t *testing.T) {
	tauth := time.Date(2026, 3, 2, 0, 0, 0, 0, time.UTC)
	c := Comment{
		ID:           42,
		AuthorType:   "User",
		IsMaintainer: true,
		UpdatedAt:    time.Date(2026, 3, 10, 0, 0, 0, 0, time.UTC),
		Body:         "maintainer note after tauth",
	}
	res := ClassifyComment(tauth, 999, c)
	if !res.Authorized {
		t.Fatalf("expected maintainer authorized despite UpdatedAt after tauth")
	}
	if res.Excluded || res.Flagged {
		t.Fatalf("unexpected excluded=%v flagged=%v", res.Excluded, res.Flagged)
	}
}

func TestClassifyComment_BotAfterTAuth_IsUnauthorized(t *testing.T) {
	tauth := time.Date(2026, 3, 2, 0, 0, 0, 0, time.UTC)
	c := Comment{
		ID:         7,
		AuthorType: "Bot",
		UpdatedAt:  time.Date(2026, 3, 5, 0, 0, 0, 0, time.UTC),
		Body:       "third-party bot",
	}
	res := ClassifyComment(tauth, 999, c)
	if res.Authorized {
		t.Fatalf("expected third-party bot after tauth unauthorized")
	}
}

func TestClassifyComment_SanitizerFlags_BlocksAuthorization(t *testing.T) {
	tauth := time.Date(2026, 3, 2, 0, 0, 0, 0, time.UTC)
	c := Comment{
		ID:           3,
		AuthorType:   "User",
		IsMaintainer: true,
		UpdatedAt:    time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC),
		Body:         "x\u200by",
	}
	res := ClassifyComment(tauth, 999, c)
	if res.Authorized {
		t.Fatalf("expected sanitizer flags to block authorization")
	}
	if !res.Flagged {
		t.Fatalf("expected Flagged when sanitizer reports flags")
	}
}

func TestClassifyComment_NonMaintainerBeforeTAuth_SanitizerFlags_FlaggedUnauthorized(t *testing.T) {
	tauth := time.Date(2026, 3, 2, 0, 0, 0, 0, time.UTC)
	c := Comment{
		ID:           4,
		AuthorType:   "User",
		IsMaintainer: false,
		UpdatedAt:    time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC),
		Body:         "x\u200by",
	}
	res := ClassifyComment(tauth, 999, c)
	if res.Authorized {
		t.Fatalf("expected unauthorized when sanitizer reports flags even before tauth")
	}
	if !res.Flagged {
		t.Fatalf("expected Flagged when sanitizer reports flags")
	}
	if res.Excluded {
		t.Fatalf("expected not excluded")
	}
}

func TestClassifyComment_NonMaintainerBeforeTAuth_IsAuthorizedWhenClean(t *testing.T) {
	tauth := time.Date(2026, 3, 2, 0, 0, 0, 0, time.UTC)
	c := Comment{
		ID:           2,
		AuthorType:   "User",
		IsMaintainer: false,
		UpdatedAt:    time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC),
		Body:         "ok",
	}
	res := ClassifyComment(tauth, 999, c)
	if !res.Authorized {
		t.Fatalf("expected authorized when UpdatedAt not after tauth and body clean")
	}
}
