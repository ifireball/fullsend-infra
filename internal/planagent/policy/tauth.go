package policy

import "time"

// LabeledEvent is a label timeline entry with actor metadata for authorization policy.
type LabeledEvent struct {
	Label             string
	CreatedAt         time.Time
	ActorType         string
	ActorPermission   string
}

// ComputeTAuth returns the latest CreatedAt among events that add the "plan" label
// by a human user with write or admin permission. If none match, ok is false.
//
// When several qualifying events share the same CreatedAt, the returned timestamp
// is that instant regardless of slice order; tie-breaking among those events is
// therefore irrelevant to the result.
func ComputeTAuth(events []LabeledEvent) (time.Time, bool) {
	var best time.Time
	var ok bool
	for _, e := range events {
		if e.Label != "plan" || e.ActorType != "User" {
			continue
		}
		if e.ActorPermission != "write" && e.ActorPermission != "admin" {
			continue
		}
		if !ok || e.CreatedAt.After(best) {
			best = e.CreatedAt
			ok = true
		}
	}
	return best, ok
}
