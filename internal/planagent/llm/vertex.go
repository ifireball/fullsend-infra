package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"golang.org/x/oauth2"
	"golang.org/x/oauth2/google"
)

const (
	envVertexProject  = "PLAN_AGENT_VERTEX_PROJECT"
	envVertexLocation = "PLAN_AGENT_VERTEX_LOCATION"
	envVertexModel    = "PLAN_AGENT_VERTEX_MODEL"

	defaultVertexHTTPTimeout = 60 * time.Second
)

// VertexRunner calls the Vertex AI generateContent REST API.
//
// Fields are exported to make httptest-based unit tests straightforward.
type VertexRunner struct {
	Project  string
	Location string
	Model    string

	// BaseURL overrides the API host for tests. Example: "http://127.0.0.1:1234".
	// If empty, the default Google endpoint is used.
	BaseURL string

	HTTP        *http.Client
	TokenSource oauth2.TokenSource
}

func NewVertexRunnerFromEnv(ctx context.Context) (*VertexRunner, error) {
	project := strings.TrimSpace(os.Getenv(envVertexProject))
	location := strings.TrimSpace(os.Getenv(envVertexLocation))
	model := strings.TrimSpace(os.Getenv(envVertexModel))
	if model == "" {
		model = "gemini-2.0-flash"
	}
	if project == "" {
		return nil, fmt.Errorf("%s is required", envVertexProject)
	}
	if location == "" {
		return nil, fmt.Errorf("%s is required", envVertexLocation)
	}

	credsPath := strings.TrimSpace(os.Getenv("GOOGLE_APPLICATION_CREDENTIALS"))
	if credsPath == "" {
		return nil, errors.New("GOOGLE_APPLICATION_CREDENTIALS is required")
	}
	b, err := os.ReadFile(credsPath)
	if err != nil {
		return nil, fmt.Errorf("read GOOGLE_APPLICATION_CREDENTIALS: %w", err)
	}

	creds, err := google.CredentialsFromJSON(ctx, b, "https://www.googleapis.com/auth/cloud-platform")
	if err != nil {
		return nil, fmt.Errorf("parse google credentials: %w", err)
	}
	if creds.TokenSource == nil {
		return nil, errors.New("google credentials missing token source")
	}

	return &VertexRunner{
		Project:     project,
		Location:    location,
		Model:       model,
		HTTP:        newVertexHTTPClient(),
		TokenSource: creds.TokenSource,
	}, nil
}

func (r *VertexRunner) GeneratePlan(ctx context.Context, prompt string) (string, error) {
	if r == nil {
		return "", errors.New("nil VertexRunner")
	}
	if strings.TrimSpace(r.Project) == "" || strings.TrimSpace(r.Location) == "" || strings.TrimSpace(r.Model) == "" {
		return "", errors.New("VertexRunner requires Project, Location, and Model")
	}
	if r.HTTP == nil {
		r.HTTP = newVertexHTTPClient()
	}
	if r.TokenSource == nil {
		return "", errors.New("VertexRunner requires TokenSource")
	}

	prompt = strings.TrimSpace(prompt)
	if prompt == "" {
		return "", errors.New("prompt is required")
	}

	tok, err := r.TokenSource.Token()
	if err != nil {
		return "", fmt.Errorf("get oauth token: %w", err)
	}

	u := r.endpointURL()
	reqBody, err := json.Marshal(vertexGenerateContentRequest{
		Contents: []vertexContent{
			{
				Role: "user",
				Parts: []vertexPart{
					{Text: prompt},
				},
			},
		},
	})
	if err != nil {
		return "", fmt.Errorf("marshal request: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u, bytes.NewReader(reqBody))
	if err != nil {
		return "", fmt.Errorf("new request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	tokenType := strings.TrimSpace(tok.TokenType)
	if tokenType == "" {
		tokenType = "Bearer"
	}
	req.Header.Set("Authorization", tokenType+" "+tok.AccessToken)

	resp, err := r.HTTP.Do(req)
	if err != nil {
		return "", fmt.Errorf("vertex generateContent: %w", err)
	}
	defer resp.Body.Close()

	b, err := io.ReadAll(io.LimitReader(resp.Body, 10<<20))
	if err != nil {
		return "", fmt.Errorf("read vertex response: %w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		// Do not include request body or token details.
		return "", fmt.Errorf("vertex generateContent http %d", resp.StatusCode)
	}

	var out vertexGenerateContentResponse
	if err := json.Unmarshal(b, &out); err != nil {
		return "", fmt.Errorf("parse vertex response: %w", err)
	}
	text, ok := out.FirstText()
	if !ok {
		return "", errors.New("vertex response missing candidates text")
	}
	return text, nil
}

func (r *VertexRunner) endpointURL() string {
	base := strings.TrimRight(strings.TrimSpace(r.BaseURL), "/")
	if base == "" {
		base = fmt.Sprintf("https://%s-aiplatform.googleapis.com", r.Location)
	}
	return fmt.Sprintf("%s/v1/projects/%s/locations/%s/publishers/google/models/%s:generateContent",
		base,
		r.Project,
		r.Location,
		r.Model,
	)
}

// --- wire structs (minimal) ---

type vertexGenerateContentRequest struct {
	Contents []vertexContent `json:"contents"`
	// GenerationConfig could be added later; keep minimal for now.
}

type vertexContent struct {
	Role  string       `json:"role,omitempty"`
	Parts []vertexPart `json:"parts"`
}

type vertexPart struct {
	Text string `json:"text,omitempty"`
}

type vertexGenerateContentResponse struct {
	Candidates []struct {
		Content struct {
			Parts []struct {
				Text string `json:"text,omitempty"`
			} `json:"parts"`
		} `json:"content"`
	} `json:"candidates"`
}

func (r vertexGenerateContentResponse) FirstText() (string, bool) {
	for _, c := range r.Candidates {
		for _, p := range c.Content.Parts {
			txt := strings.TrimSpace(p.Text)
			if txt != "" {
				return txt, true
			}
		}
	}
	return "", false
}

func newVertexHTTPClient() *http.Client {
	return &http.Client{Timeout: defaultVertexHTTPTimeout}
}
