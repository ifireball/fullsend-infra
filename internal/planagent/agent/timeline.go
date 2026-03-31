package agent

import (
	"encoding/json"
	"time"

	"github.com/ifireball/fullsend-infra/internal/planagent/policy"
)

type timelineActor struct {
	Login string
	Type  string
}

type timelineParsed struct {
	Event     string
	CreatedAt time.Time
	LabelName string
	Actor     *timelineActor
}

func parseTimelineEntry(raw json.RawMessage) (timelineParsed, bool) {
	var aux struct {
		Event     string `json:"event"`
		CreatedAt string `json:"created_at"`
		Label     *struct {
			Name string `json:"name"`
		} `json:"label"`
		Actor *struct {
			Login string `json:"login"`
			Type  string `json:"type"`
		} `json:"actor"`
	}
	if err := json.Unmarshal(raw, &aux); err != nil || aux.Event == "" {
		return timelineParsed{}, false
	}
	ts, err := time.Parse(time.RFC3339, aux.CreatedAt)
	if err != nil {
		return timelineParsed{}, false
	}
	out := timelineParsed{
		Event:     aux.Event,
		CreatedAt: ts.UTC(),
	}
	if aux.Label != nil {
		out.LabelName = aux.Label.Name
	}
	if aux.Actor != nil {
		out.Actor = &timelineActor{Login: aux.Actor.Login, Type: aux.Actor.Type}
	}
	return out, true
}

// labeledEventsForTAuth converts timeline JSON into policy.LabeledEvent values for ComputeTAuth.
// Maintainer logins map to write permission; other Users get read; Bot keeps type Bot (permission ignored by policy).
func labeledEventsForTAuth(items []json.RawMessage, isMaintainerUser func(login string) bool) []policy.LabeledEvent {
	var out []policy.LabeledEvent
	for _, raw := range items {
		ev, ok := parseTimelineEntry(raw)
		if !ok || ev.Event != "labeled" || ev.LabelName != "plan" || ev.Actor == nil {
			continue
		}
		perm := "read"
		switch ev.Actor.Type {
		case "User":
			if isMaintainerUser(ev.Actor.Login) {
				perm = "write"
			}
		case "Bot":
			perm = "admin"
		}
		out = append(out, policy.LabeledEvent{
			Label:           ev.LabelName,
			CreatedAt:       ev.CreatedAt,
			ActorType:       ev.Actor.Type,
			ActorPermission: perm,
		})
	}
	return out
}

// lastPlanLabelAddIllegal reports whether the issue currently has the plan label and the last timeline
// transition that added plan (while not subsequently removed) was by a Bot or a non-maintainer User.
func lastPlanLabelAddIllegal(items []json.RawMessage, issueHasPlan bool, isAuthorizedPlanLabeler func(login, typ string) bool) bool {
	if !issueHasPlan {
		return false
	}
	planOn := false
	var lastAddIllegal bool
	var haveAdd bool
	for _, raw := range items {
		ev, ok := parseTimelineEntry(raw)
		if !ok {
			continue
		}
		switch ev.Event {
		case "labeled":
			if ev.LabelName != "plan" {
				continue
			}
			planOn = true
			haveAdd = true
			if ev.Actor == nil {
				lastAddIllegal = true
				continue
			}
			lastAddIllegal = !isAuthorizedPlanLabeler(ev.Actor.Login, ev.Actor.Type)
		case "unlabeled":
			if ev.LabelName != "plan" {
				continue
			}
			planOn = false
		}
	}
	if !planOn || !haveAdd {
		return false
	}
	return lastAddIllegal
}

// issueEditedUnauthorizedAfterTAuth returns true if a title/body edit event occurs after tauth by a non-maintainer User or any Bot.
func issueEditedUnauthorizedAfterTAuth(items []json.RawMessage, tauth time.Time, tauthOk bool, isUnauthorizedEditor func(login, typ string) bool) bool {
	if !tauthOk {
		return false
	}
	for _, raw := range items {
		ev, ok := parseTimelineEntry(raw)
		if !ok {
			continue
		}
		if ev.Event != "renamed" && ev.Event != "edited" {
			continue
		}
		if !ev.CreatedAt.After(tauth) {
			continue
		}
		if ev.Actor == nil {
			return true
		}
		if isUnauthorizedEditor(ev.Actor.Login, ev.Actor.Type) {
			return true
		}
	}
	return false
}
