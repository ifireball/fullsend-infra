package policy

import (
	"strings"
	"testing"
)

func TestSanitize_StripsZeroWidthAndBidiControls(t *testing.T) {
	in := "a\u200bb\u202Eevil\u202Cc"
	out, res := SanitizeText(in, SanitizeOptions{MaxRunes: 10_000})
	if out == in {
		t.Fatalf("expected sanitization to modify text")
	}
	if !res.Modified {
		t.Fatalf("expected Modified=true")
	}
	if len(res.Flags) == 0 {
		t.Fatalf("expected some flags/reasons")
	}
	want := "abevilc"
	if out != want {
		t.Fatalf("got %q want %q", out, want)
	}
	if !containsFlag(res.Flags, "stripped_format_controls") {
		t.Fatalf("expected stripped_format_controls flag, got %v", res.Flags)
	}
}

func TestSanitize_TruncatesToMaxRunes(t *testing.T) {
	in := strings.Repeat("x", 5)
	out, res := SanitizeText(in, SanitizeOptions{MaxRunes: 3})
	if out != "xxx" {
		t.Fatalf("got %q want xxx", out)
	}
	if !res.Modified || !res.Truncated {
		t.Fatalf("expected Modified and Truncated true, got %+v", res)
	}
	if !containsFlag(res.Flags, "truncated") {
		t.Fatalf("expected truncated flag, got %v", res.Flags)
	}
}

func TestSanitize_CleanTextUnchanged(t *testing.T) {
	in := "hello world"
	out, res := SanitizeText(in, SanitizeOptions{MaxRunes: 0})
	if out != in {
		t.Fatalf("got %q want %q", out, in)
	}
	if res.Modified || res.Truncated || len(res.Flags) != 0 {
		t.Fatalf("expected no changes, got %+v", res)
	}
}

func TestSanitize_MaxRunesNegative_NoLimit(t *testing.T) {
	in := strings.Repeat("x", 50)
	out, res := SanitizeText(in, SanitizeOptions{MaxRunes: -1})
	if out != in {
		t.Fatalf("got len %d want len %d", len(out), len(in))
	}
	if res.Modified || res.Truncated || len(res.Flags) != 0 {
		t.Fatalf("expected no changes, got %+v", res)
	}
}

func TestSanitize_MaxRunesEqualsKeptCount_NotTruncated(t *testing.T) {
	in := "abc"
	out, res := SanitizeText(in, SanitizeOptions{MaxRunes: 3})
	if out != "abc" {
		t.Fatalf("got %q want abc", out)
	}
	if res.Truncated || containsFlag(res.Flags, "truncated") {
		t.Fatalf("expected no truncation at exact limit, got %+v", res)
	}
}

func TestSanitize_StrippedAndTruncated_BothFlags(t *testing.T) {
	in := "a\u200bbcd"
	out, res := SanitizeText(in, SanitizeOptions{MaxRunes: 2})
	if out != "ab" {
		t.Fatalf("got %q want ab", out)
	}
	if !containsFlag(res.Flags, "stripped_format_controls") {
		t.Fatalf("expected stripped_format_controls, got %v", res.Flags)
	}
	if !containsFlag(res.Flags, "truncated") {
		t.Fatalf("expected truncated, got %v", res.Flags)
	}
	if !res.Modified || !res.Truncated {
		t.Fatalf("expected Modified and Truncated true, got %+v", res)
	}
}

func containsFlag(flags []string, want string) bool {
	for _, f := range flags {
		if f == want {
			return true
		}
	}
	return false
}
