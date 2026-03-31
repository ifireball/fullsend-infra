package text

import (
	"bytes"
	"embed"
	"strings"
	"text/template"
)

// Banner values match the design spec banner states.
const (
	BannerNoPlanYet = iota + 1
	BannerPlanUpToDate
	BannerUnauthorized
	BannerTrustedNoLabel
)

// RenderContext drives intro/plan managed-comment templates.
type RenderContext struct {
	// Banner is one of BannerNoPlanYet, BannerPlanUpToDate, BannerUnauthorized, BannerTrustedNoLabel.
	Banner int
	// PlanBody is the markdown plan body (BannerPlanUpToDate on plan template only).
	PlanBody string
	// OperationalError, if non-empty, renders the operational-error section (distinct from BannerUnauthorized).
	OperationalError string
}

//go:embed *.tmpl
var tmplFS embed.FS

var introTmpl = template.Must(template.ParseFS(tmplFS, "intro_comment.md.tmpl"))
var planTmpl = template.Must(template.ParseFS(tmplFS, "plan_comment.md.tmpl"))

// RenderIntro renders the managed comment while the thread is still in the intro phase
// (no successful plan run yet). Valid banners: BannerNoPlanYet, BannerUnauthorized.
func RenderIntro(ctx RenderContext) string {
	return render(introTmpl, ctx)
}

// RenderPlan renders the managed comment after at least one successful plan run.
// Valid banners: BannerPlanUpToDate, BannerUnauthorized, BannerTrustedNoLabel.
func RenderPlan(ctx RenderContext) string {
	return render(planTmpl, ctx)
}

func render(t *template.Template, ctx RenderContext) string {
	var buf bytes.Buffer
	if err := t.Execute(&buf, ctx); err != nil {
		panic(err)
	}
	out := buf.String()
	if !strings.HasSuffix(out, "\n") {
		out += "\n"
	}
	return out
}
