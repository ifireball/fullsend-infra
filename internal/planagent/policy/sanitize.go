package policy

import "unicode"

// SanitizeOptions configures SanitizeText.
type SanitizeOptions struct {
	// MaxRunes is the maximum number of runes in the output. Zero means no limit.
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
func SanitizeText(s string, opts SanitizeOptions) (string, SanitizeResult) {
	var flags []string
	var out []rune
	stripped := false

	for _, r := range s {
		if shouldStripRune(r) {
			stripped = true
			continue
		}
		out = append(out, r)
	}

	if stripped {
		flags = append(flags, "stripped_format_controls")
	}

	truncated := false
	if opts.MaxRunes > 0 && len(out) > opts.MaxRunes {
		out = out[:opts.MaxRunes]
		truncated = true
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
