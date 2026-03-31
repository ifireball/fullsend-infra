package policy

import (
	"testing"
	"time"
)

func TestComputeTAuth_UsesMostRecentPlanLabeledByMaintainerUser(t *testing.T) {
	t1 := time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)
	t2 := time.Date(2026, 3, 2, 0, 0, 0, 0, time.UTC)

	events := []LabeledEvent{
		{Label: "plan", CreatedAt: t1, ActorType: "Bot", ActorPermission: "admin"},
		{Label: "plan", CreatedAt: t2, ActorType: "User", ActorPermission: "write"},
	}
	got, ok := ComputeTAuth(events)
	if !ok {
		t.Fatalf("expected ok")
	}
	if !got.Equal(t2) {
		t.Fatalf("expected %v, got %v", t2, got)
	}
}

func TestComputeTAuth_BotPlanLabelExcludedEvenIfNewer(t *testing.T) {
	tUser := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	tBot := time.Date(2026, 3, 5, 0, 0, 0, 0, time.UTC)

	events := []LabeledEvent{
		{Label: "plan", CreatedAt: tUser, ActorType: "User", ActorPermission: "write"},
		{Label: "plan", CreatedAt: tBot, ActorType: "Bot", ActorPermission: "admin"},
	}
	got, ok := ComputeTAuth(events)
	if !ok {
		t.Fatalf("expected ok")
	}
	if !got.Equal(tUser) {
		t.Fatalf("expected user event time %v, got %v", tUser, got)
	}
}

func TestComputeTAuth_LatestMatchingUserWins(t *testing.T) {
	tEarly := time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)
	tLate := time.Date(2026, 3, 10, 0, 0, 0, 0, time.UTC)

	events := []LabeledEvent{
		{Label: "plan", CreatedAt: tLate, ActorType: "User", ActorPermission: "admin"},
		{Label: "plan", CreatedAt: tEarly, ActorType: "User", ActorPermission: "write"},
	}
	got, ok := ComputeTAuth(events)
	if !ok || !got.Equal(tLate) {
		t.Fatalf("got %v ok=%v want %v", got, ok, tLate)
	}
}

func TestComputeTAuth_AdminPermissionAccepted(t *testing.T) {
	ts := time.Date(2026, 3, 3, 0, 0, 0, 0, time.UTC)
	events := []LabeledEvent{
		{Label: "plan", CreatedAt: ts, ActorType: "User", ActorPermission: "admin"},
	}
	got, ok := ComputeTAuth(events)
	if !ok || !got.Equal(ts) {
		t.Fatalf("got %v ok=%v", got, ok)
	}
}

func TestComputeTAuth_NonPlanLabelIgnored(t *testing.T) {
	ts := time.Date(2026, 3, 3, 0, 0, 0, 0, time.UTC)
	events := []LabeledEvent{
		{Label: "triage", CreatedAt: ts, ActorType: "User", ActorPermission: "write"},
	}
	_, ok := ComputeTAuth(events)
	if ok {
		t.Fatalf("expected no match for non-plan label")
	}
}

func TestComputeTAuth_ReadPermissionExcluded(t *testing.T) {
	ts := time.Date(2026, 3, 3, 0, 0, 0, 0, time.UTC)
	events := []LabeledEvent{
		{Label: "plan", CreatedAt: ts, ActorType: "User", ActorPermission: "read"},
	}
	_, ok := ComputeTAuth(events)
	if ok {
		t.Fatalf("expected read permission excluded")
	}
}

func TestComputeTAuth_EmptySlice(t *testing.T) {
	_, ok := ComputeTAuth(nil)
	if ok {
		t.Fatalf("expected ok=false for empty events")
	}
}

func TestComputeTAuth_EqualCreatedAtSameResultRegardlessOfOrder(t *testing.T) {
	ts := time.Date(2026, 3, 15, 12, 30, 0, 0, time.UTC)
	a := LabeledEvent{Label: "plan", CreatedAt: ts, ActorType: "User", ActorPermission: "write"}
	b := LabeledEvent{Label: "plan", CreatedAt: ts, ActorType: "User", ActorPermission: "admin"}

	for _, events := range [][]LabeledEvent{
		{a, b},
		{b, a},
	} {
		got, ok := ComputeTAuth(events)
		if !ok {
			t.Fatalf("expected ok for events %v", events)
		}
		if !got.Equal(ts) {
			t.Fatalf("expected %v, got %v (order should not change the timestamp)", ts, got)
		}
	}
}
