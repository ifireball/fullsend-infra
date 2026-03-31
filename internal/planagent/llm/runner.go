package llm

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/ifireball/fullsend-infra/internal/planagent/policy"
)

const maxPromptMetadataRunes = 256

// Runner turns a prompt into an implementation plan.
type Runner interface {
	GeneratePlan(ctx context.Context, prompt string) (string, error)
}

// BuildPromptInput is the minimal input for plan-prompt rendering.
type BuildPromptInput struct {
	IssueTitle string
	IssueBody  string

	TAuth            time.Time
	ManagedCommentID int64
	Comments         []policy.Comment
}

// BuildPlanPrompt builds a simple markdown prompt containing issue context plus
// authorized (per policy) issue comments, and a hard instruction to output only
// the plan.
func BuildPlanPrompt(in BuildPromptInput) (string, error) {
	if strings.TrimSpace(in.IssueTitle) == "" {
		return "", errors.New("IssueTitle is required")
	}

	title, _ := policy.SanitizeText(in.IssueTitle, policy.SanitizeOptions{MaxRunes: policy.DefaultMaxRunesForUntrustedInput})
	body, _ := policy.SanitizeText(in.IssueBody, policy.SanitizeOptions{MaxRunes: policy.DefaultMaxRunesForUntrustedInput})

	var buf bytes.Buffer
	buf.WriteString("## Task\n")
	buf.WriteString("You are an implementation planning assistant.\n")
	buf.WriteString("Output only the plan. Do not include any other text.\n\n")

	buf.WriteString("## Issue\n")
	buf.WriteString("### Title\n")
	buf.WriteString(title)
	buf.WriteString("\n\n")
	buf.WriteString("### Body\n")
	if strings.TrimSpace(body) == "" {
		buf.WriteString("(empty)\n\n")
	} else {
		buf.WriteString(body)
		buf.WriteString("\n\n")
	}

	buf.WriteString("## Comments (authorized only)\n")
	added := 0
	for _, c := range in.Comments {
		cc := policy.ClassifyComment(in.TAuth, in.ManagedCommentID, c)
		if cc.Excluded || !cc.Authorized {
			continue
		}
		added++
		buf.WriteString(fmt.Sprintf("### Comment %d\n", c.ID))
		buf.WriteString(fmt.Sprintf("- author_type: %s\n", sanitizePromptMetadata(c.AuthorType)))
		buf.WriteString(fmt.Sprintf("- author_login: %s\n", sanitizePromptMetadata(c.AuthorLogin)))
		buf.WriteString(fmt.Sprintf("- updated_at: %s\n\n", c.UpdatedAt.UTC().Format(time.RFC3339)))
		txt, _ := policy.SanitizeText(c.Body, policy.SanitizeOptions{MaxRunes: policy.DefaultMaxRunesForUntrustedInput})
		if strings.TrimSpace(txt) == "" {
			buf.WriteString("(empty)\n\n")
		} else {
			buf.WriteString(txt)
			buf.WriteString("\n\n")
		}
	}
	if added == 0 {
		buf.WriteString("(none)\n\n")
	}

	buf.WriteString("## Output format\n")
	buf.WriteString("Return only a concrete step-by-step implementation plan suitable for a PR.\n")

	return buf.String(), nil
}

// sanitizePromptMetadata normalizes untrusted single-line metadata for markdown prompts:
// collapses whitespace (including newlines), trims, strips format controls, and caps length.
func sanitizePromptMetadata(s string) string {
	s = strings.TrimSpace(s)
	s = strings.ReplaceAll(s, "\r\n", " ")
	s = strings.ReplaceAll(s, "\n", " ")
	s = strings.ReplaceAll(s, "\r", " ")
	s = strings.Join(strings.Fields(s), " ")
	out, _ := policy.SanitizeText(s, policy.SanitizeOptions{MaxRunes: maxPromptMetadataRunes})
	return strings.TrimSpace(out)
}
