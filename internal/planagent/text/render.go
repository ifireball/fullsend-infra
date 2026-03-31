package text

import (
	"bytes"
	"embed"
	"fmt"
	"html"
	"strings"
	"text/template"
)

// ManagedCommentMarker is embedded in every managed comment for idempotent discovery.
const ManagedCommentMarker = "<!-- fullsend-plan-agent -->"

// Banner values match the design spec banner states.
const (
	BannerNoPlanYet       = "no_plan_yet"
	BannerPlanUpToDate    = "plan_up_to_date"
	BannerUnauthorized    = "unauthorized"
	BannerTrustedNoLabel  = "trusted_no_label"
	BannerOperationalOnly = "operational_only"
)

// RenderContext drives intro/plan managed-comment templates.
type RenderContext struct {
	// Banner identifies which banner content to render.
	// Valid values depend on the renderer (intro vs plan), but always include BannerOperationalOnly.
	Banner string
	// PlanBody is the markdown plan body (BannerPlanUpToDate on plan template only).
	PlanBody string
	// OperationalError, if non-empty, renders the operational-error section (distinct from BannerUnauthorized).
	OperationalError string
	// OperationalErrorEscaped is the HTML-escaped OperationalError for safe embedding.
	OperationalErrorEscaped string
}

//go:embed *.tmpl
var tmplFS embed.FS

var introTmpl = template.Must(template.ParseFS(tmplFS, "intro_comment.md.tmpl"))
var planTmpl = template.Must(template.ParseFS(tmplFS, "plan_comment.md.tmpl"))

// RenderIntro renders the managed comment while the thread is still in the intro phase
// (no successful plan run yet). Valid banners: BannerNoPlanYet, BannerUnauthorized, BannerOperationalOnly.
func RenderIntro(ctx RenderContext) (string, error) {
	if err := validateIntroBanner(ctx.Banner); err != nil {
		return "", err
	}
	if ctx.Banner == BannerOperationalOnly && strings.TrimSpace(ctx.OperationalError) == "" {
		return "", fmt.Errorf("operational_only banner requires OperationalError")
	}
	ctx.OperationalErrorEscaped = html.EscapeString(ctx.OperationalError)
	return render(introTmpl, ctx)
}

// RenderPlan renders the managed comment after at least one successful plan run.
// Valid banners: BannerPlanUpToDate, BannerUnauthorized, BannerTrustedNoLabel, BannerOperationalOnly.
func RenderPlan(ctx RenderContext) (string, error) {
	if err := validatePlanBanner(ctx.Banner); err != nil {
		return "", err
	}
	if ctx.Banner == BannerOperationalOnly && strings.TrimSpace(ctx.OperationalError) == "" {
		return "", fmt.Errorf("operational_only banner requires OperationalError")
	}
	ctx.OperationalErrorEscaped = html.EscapeString(ctx.OperationalError)
	return render(planTmpl, ctx)
}

func render(t *template.Template, ctx RenderContext) (string, error) {
	var buf bytes.Buffer
	if err := t.Execute(&buf, ctx); err != nil {
		return "", fmt.Errorf("execute template: %w", err)
	}
	out := buf.String()
	if !strings.HasSuffix(out, "\n") {
		out += "\n"
	}
	return out, nil
}

func validateIntroBanner(b string) error {
	switch b {
	case BannerNoPlanYet, BannerUnauthorized, BannerOperationalOnly:
		return nil
	default:
		return fmt.Errorf("invalid intro banner: %q", b)
	}
}

func validatePlanBanner(b string) error {
	switch b {
	case BannerPlanUpToDate, BannerUnauthorized, BannerTrustedNoLabel, BannerOperationalOnly:
		return nil
	default:
		return fmt.Errorf("invalid plan banner: %q", b)
	}
}
