package policy

import "time"

// Comment is issue-comment metadata for authorization classification.
type Comment struct {
	ID           int64
	AuthorType   string
	AuthorLogin  string
	IsMaintainer bool
	UpdatedAt    time.Time
	Body         string
}

// CommentClassification is the policy outcome for a single comment.
type CommentClassification struct {
	Excluded   bool
	Authorized bool
	Flagged    bool
}

// ClassifyComment applies managed-comment exclusion, maintainer vs third-party rules,
// and sanitizer blocking. Issue title/body timeline checks are handled elsewhere.
//
// Rules:
//   - If c.ID equals managedCommentID, Excluded is true (managed bot comment).
//   - Non-maintainer User: unauthorized when UpdatedAt is after tauth.
//   - Bot not matching managedCommentID: same as non-maintainer (unauthorized if UpdatedAt after tauth).
//   - Maintainer User: base-authorized regardless of UpdatedAt vs tauth (maintainers are not gated by tauth).
//   - v1: SanitizeText is applied to every non-excluded comment; ANY sanitizer flag sets Flagged and forces Authorized false (including for maintainers and comments before tauth).
func ClassifyComment(tauth time.Time, managedCommentID int64, c Comment) CommentClassification {
	if c.ID == managedCommentID {
		return CommentClassification{
			Excluded:   true,
			Authorized: false,
			Flagged:    false,
		}
	}

	baseAuth := baseAuthorizedForComment(tauth, c)

	_, san := SanitizeText(c.Body, SanitizeOptions{MaxRunes: DefaultMaxRunesForUntrustedInput})
	blocked := len(san.Flags) > 0

	return CommentClassification{
		Excluded:   false,
		Authorized: baseAuth && !blocked,
		Flagged:    blocked,
	}
}

func baseAuthorizedForComment(tauth time.Time, c Comment) bool {
	switch c.AuthorType {
	case "User":
		if c.IsMaintainer {
			return true
		}
		return !c.UpdatedAt.After(tauth)
	case "Bot":
		return !c.UpdatedAt.After(tauth)
	default:
		// Unknown actor types: conservative default (same as non-maintainer).
		return !c.UpdatedAt.After(tauth)
	}
}
