package llm

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"golang.org/x/oauth2"
)

func TestVertexRunner_GeneratePlan_RequestAndResponseParsing(t *testing.T) {
	t.Parallel()

	var gotAuth string
	var gotBody []byte
	var gotPath string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Fatalf("method = %s, want POST", r.Method)
		}
		gotPath = r.URL.Path
		gotAuth = r.Header.Get("Authorization")
		b, _ := io.ReadAll(r.Body)
		gotBody = b

		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"candidates": []any{
				map[string]any{
					"content": map[string]any{
						"parts": []any{
							map[string]any{"text": "PLAN OUTPUT"},
						},
					},
				},
			},
		})
	}))
	defer srv.Close()

	r := &VertexRunner{
		Project:  "p",
		Location: "us-central1",
		Model:    "gemini-test",
		BaseURL:  srv.URL,
		HTTP:     srv.Client(),
		TokenSource: oauth2.StaticTokenSource(&oauth2.Token{
			AccessToken: "testtoken",
			TokenType:   "Bearer",
		}),
	}

	out, err := r.GeneratePlan(context.Background(), "PROMPT TEXT")
	if err != nil {
		t.Fatalf("GeneratePlan error: %v", err)
	}
	if out != "PLAN OUTPUT" {
		t.Fatalf("output = %q, want %q", out, "PLAN OUTPUT")
	}

	if gotAuth != "Bearer testtoken" {
		t.Fatalf("Authorization = %q, want %q", gotAuth, "Bearer testtoken")
	}
	if !strings.Contains(string(gotBody), `"text":"PROMPT TEXT"`) {
		t.Fatalf("request body missing prompt text; got: %s", string(gotBody))
	}
	wantPathSuffix := "/v1/projects/p/locations/us-central1/publishers/google/models/gemini-test:generateContent"
	if gotPath != wantPathSuffix {
		t.Fatalf("URL path = %q, want %q", gotPath, wantPathSuffix)
	}
	if !strings.Contains(string(gotBody), `"contents"`) || !strings.Contains(string(gotBody), `"user"`) {
		t.Fatalf("request body missing contents/user; got: %s", string(gotBody))
	}
}

func TestVertexRunner_GeneratePlan_HandlesEmptyCandidates(t *testing.T) {
	t.Parallel()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"candidates":[]}`))
	}))
	defer srv.Close()

	r := &VertexRunner{
		Project:     "p",
		Location:    "us-central1",
		Model:       "gemini-test",
		BaseURL:     srv.URL,
		HTTP:        srv.Client(),
		TokenSource: oauth2.StaticTokenSource(&oauth2.Token{AccessToken: "t", TokenType: "Bearer"}),
	}

	_, err := r.GeneratePlan(context.Background(), "PROMPT")
	if err == nil {
		t.Fatalf("expected error for empty candidates, got nil")
	}
}

func TestVertexRunner_GeneratePlan_DefaultBearerWhenTokenTypeEmpty(t *testing.T) {
	t.Parallel()

	var gotAuth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"candidates": []any{
				map[string]any{
					"content": map[string]any{
						"parts": []any{
							map[string]any{"text": "ok"},
						},
					},
				},
			},
		})
	}))
	defer srv.Close()

	r := &VertexRunner{
		Project:     "p",
		Location:    "us-central1",
		Model:       "m",
		BaseURL:     srv.URL,
		HTTP:        srv.Client(),
		TokenSource: oauth2.StaticTokenSource(&oauth2.Token{AccessToken: "only-access"}),
	}

	_, err := r.GeneratePlan(context.Background(), "x")
	if err != nil {
		t.Fatalf("GeneratePlan: %v", err)
	}
	if gotAuth != "Bearer only-access" {
		t.Fatalf("Authorization = %q, want %q", gotAuth, "Bearer only-access")
	}
}
