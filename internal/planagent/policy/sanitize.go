package policy

import "unicode"

// DefaultMaxRunesForUntrustedInput is the recommended MaxRunes for SanitizeText on untrusted strings.
const DefaultMaxRunesForUntrustedInput = 10_000

// SanitizeOptions configures SanitizeText.
type SanitizeOptions struct {
	// MaxRunes is the maximum number of runes in the output. Zero or negative means no limit.
	// For untrusted input, callers should set a positive MaxRunes to bound output size.
	MaxRunes int
}

// SanitizeResult describes how SanitizeText changed the input.
type SanitizeResult struct {
	Modified  bool
	Truncated bool
	Flags     []string
}

// SanitizeText removes invisible and format-control codepoints and optionally truncates.
// Stripping includes all Unicode format characters (Cf) and explicitly covers common
// zero-width (e.g. U+200B) and bidi override/control codepoints (e.g. U+202E, U+202C).
//
// Invalid UTF-8 is replaced with U+FFFD per range over string in Go.
// For untrusted input, use a positive opts.MaxRunes to cap output length.
func SanitizeText(s string, opts SanitizeOptions) (string, SanitizeResult) {
	var flags []string
	var out []rune
	stripped := false
	truncated := false
	max := opts.MaxRunes
	if max < 0 {
		max = 0
	}

	for _, r := range s {
		if shouldStripRune(r) {
			stripped = true
			continue
		}
		if max > 0 {
			if len(out) < max {
				out = append(out, r)
			} else {
				truncated = true
			}
		} else {
			out = append(out, r)
		}
	}

	if stripped {
		flags = append(flags, "stripped_format_controls")
	}
	if truncated {
		flags = append(flags, "truncated")
	}

	modified := stripped || truncated
	return string(out), SanitizeResult{
		Modified:  modified,
		Truncated: truncated,
		Flags:     flags,
	}
}

func shouldStripRune(r rune) bool {
	// Explicit zero-width / bidi controls (also Cf; listed for clarity and spec).
	switch r {
	case '\u200b', '\u200c', '\u200d', '\u2060', '\ufeff':
		return true
	case '\u202a', '\u202b', '\u202c', '\u202d', '\u202e':
		return true
	case '\u2066', '\u2067', '\u2068', '\u2069':
		return true
	}
	return unicode.Is(unicode.Cf, r)
}
