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

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Fatalf("method = %s, want POST", r.Method)
		}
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
	if !strings.Contains(string(gotBody), `"model"`) {
		// Vertex endpoint path encodes model; body should not leak secrets but should include generation config keys if we add them later.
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
