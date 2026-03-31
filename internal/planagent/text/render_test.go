package text

import (
	"strings"
	"testing"
)

const marker = "<!-- fullsend-plan-agent -->"

func TestRenderIntro_markerAndBanners(t *testing.T) {
	t.Parallel()

	t.Run("banner 1 no plan yet", func(t *testing.T) {
		t.Parallel()
		out := must(RenderIntro(RenderContext{Banner: BannerNoPlanYet}))
		assertContains(t, out, marker)
		assertContains(t, out, "## No plan yet")
		assertContains(t, out, "`plan`")
	})

	t.Run("banner 3 unauthorized", func(t *testing.T) {
		t.Parallel()
		out := must(RenderIntro(RenderContext{Banner: BannerUnauthorized}))
		assertContains(t, out, marker)
		assertContains(t, out, "## Plan outdated — unauthorized content")
		assertContains(t, out, "Do not re-add the `plan` label blindly")
	})

	t.Run("operational error distinct from unauthorized", func(t *testing.T) {
		t.Parallel()
		out := must(RenderIntro(RenderContext{
			Banner:           BannerNoPlanYet,
			OperationalError: "GitHub API: 503",
		}))
		assertContains(t, out, marker)
		assertContains(t, out, "## Operational error")
		assertContains(t, out, "temporarily failing")
		assertContains(t, out, "**not** the same as unauthorized content")
		assertContains(t, out, "re-run the workflow")
		assertContains(t, out, "GitHub API: 503")
		assertNotContains(t, out, "Do not re-add the `plan` label blindly")
	})
}

func TestRenderPlan_markerAndBanners(t *testing.T) {
	t.Parallel()

	t.Run("banner 2 plan up to date", func(t *testing.T) {
		t.Parallel()
		body := "## Tasks\n\n- [ ] one\n"
		out := must(RenderPlan(RenderContext{Banner: BannerPlanUpToDate, PlanBody: body}))
		assertContains(t, out, marker)
		assertContains(t, out, "## Plan up to date")
		assertContains(t, out, "## Tasks")
	})

	t.Run("banner 3 unauthorized", func(t *testing.T) {
		t.Parallel()
		out := must(RenderPlan(RenderContext{Banner: BannerUnauthorized}))
		assertContains(t, out, marker)
		assertContains(t, out, "## Plan outdated — unauthorized content")
		assertContains(t, out, "Do not re-add the `plan` label blindly")
	})

	t.Run("banner 4 trusted no label", func(t *testing.T) {
		t.Parallel()
		out := must(RenderPlan(RenderContext{Banner: BannerTrustedNoLabel}))
		assertContains(t, out, marker)
		assertContains(t, out, "## Plan outdated — all trusted but no `plan` label")
		assertContains(t, out, "Re-add **`plan`** to refresh")
	})

	t.Run("operational error with stale plan body", func(t *testing.T) {
		t.Parallel()
		stale := "## Old plan\n"
		out := must(RenderPlan(RenderContext{
			Banner:           BannerPlanUpToDate,
			PlanBody:         stale,
			OperationalError: "LLM timeout",
		}))
		assertContains(t, out, marker)
		assertContains(t, out, "## Operational error")
		assertContains(t, out, "LLM timeout")
		assertContains(t, out, "## Old plan")
		assertNotContains(t, out, "Do not re-add the `plan` label blindly")
	})
}

func TestRenderedEndsWithNewline(t *testing.T) {
	t.Parallel()
	out := must(RenderIntro(RenderContext{Banner: BannerNoPlanYet}))
	if !strings.HasSuffix(out, "\n") {
		t.Fatalf("rendered output must end with newline, got %q", out)
	}
}

func TestOperationalErrorIsEscaped(t *testing.T) {
	t.Parallel()
	payload := `<script>alert("x")</script> & <tag>`

	out := must(RenderIntro(RenderContext{
		Banner:           BannerNoPlanYet,
		OperationalError: payload,
	}))
	assertNotContains(t, out, payload)
	assertContains(t, out, `&lt;script&gt;alert(&#34;x&#34;)&lt;/script&gt;`)
	assertContains(t, out, `&amp;`)
	assertContains(t, out, `&lt;tag&gt;`)

	out = must(RenderPlan(RenderContext{
		Banner:           BannerPlanUpToDate,
		PlanBody:         "## Old plan\n",
		OperationalError: payload,
	}))
	assertNotContains(t, out, payload)
	assertContains(t, out, `&lt;script&gt;alert(&#34;x&#34;)&lt;/script&gt;`)
	assertContains(t, out, `&amp;`)
	assertContains(t, out, `&lt;tag&gt;`)
}

func TestOperationalOnlyRequiresError(t *testing.T) {
	t.Parallel()
	if _, err := RenderIntro(RenderContext{Banner: BannerOperationalOnly}); err == nil {
		t.Fatalf("expected error for operational_only without OperationalError")
	}
	if _, err := RenderPlan(RenderContext{Banner: BannerOperationalOnly}); err == nil {
		t.Fatalf("expected error for operational_only without OperationalError")
	}
}

func must(out string, err error) string {
	if err != nil {
		panic(err)
	}
	return out
}

func assertContains(t *testing.T, hay, needle string) {
	t.Helper()
	if !strings.Contains(hay, needle) {
		t.Fatalf("expected output to contain %q\n---\n%s\n---", needle, hay)
	}
}

func assertNotContains(t *testing.T, hay, needle string) {
	t.Helper()
	if strings.Contains(hay, needle) {
		t.Fatalf("expected output not to contain %q\n---\n%s\n---", needle, hay)
	}
}
