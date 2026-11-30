package model

import (
	"testing"
	"time"
)

func TestBuildProjectBundleNestsTicketsAndKeepsComments(t *testing.T) {
	pid := 1
	mapID := 2
	ticketID := 3
	grandID := 4
	blockedID := 5
	specID := 6
	planID := 7
	planTicketID := 8
	bugID := 9
	orphanID := 10
	now := time.Date(2026, 11, 30, 16, 0, 0, 0, time.UTC)
	issues := []Issue{
		{
			ID: mapID, Identifier: "NL-2", Title: "Chart the destination",
			Body: "## Destination\n\nShip it.\n", State: StateOpen,
			Labels: []string{"wayfinder:map"}, Kind: KindDecisionMap,
			Lifecycle: MapLifecycleReadyForSpec, ProjectID: &pid,
		},
		{
			ID: ticketID, Identifier: "NL-3", Title: "What store?",
			Body: "JSON on disk?", State: StateClosed,
			Labels: []string{"wayfinder:grilling"}, ParentID: &mapID, ProjectID: &pid,
			Comments: []Comment{{ID: "c1", Author: "cursor", Body: "One JSON file.", CreatedAt: now}},
		},
		{
			ID: grandID, Identifier: "NL-4", Title: "Nested follow-up",
			State: StateOpen, Labels: []string{"wayfinder:task"},
			ParentID: &ticketID, ProjectID: &pid,
		},
		{
			ID: blockedID, Identifier: "NL-5", Title: "How to expose MCP?",
			State: StateOpen, Labels: []string{"wayfinder:grilling"},
			ParentID: &mapID, BlockedBy: []int{ticketID}, ProjectID: &pid,
		},
		{
			ID: specID, Identifier: "NL-6", Title: "Spec: Chart the destination",
			Body: "## Problem Statement\n", State: StateOpen, Kind: KindSpec,
			Lifecycle: SpecLifecycleApproved, DerivedFromArtifactID: &mapID, ProjectID: &pid,
		},
		{
			ID: planID, Identifier: "NL-7", Title: "Tickets: Chart the destination",
			Body: "## Tickets\n", State: StateOpen, Kind: KindPlan,
			Lifecycle: PlanLifecycleActive, DerivedFromArtifactID: &specID, ProjectID: &pid,
		},
		{
			ID: planTicketID, Identifier: "NL-8", Title: "Wire MCP",
			Body: "Streamable HTTP.", State: StateOpen, ParentID: &planID, ProjectID: &pid,
		},
		{
			ID: bugID, Identifier: "B-1", Title: "Overflow on mobile",
			Body: "The row wraps.", State: StateOpen, Kind: KindBug, ProjectID: &pid,
		},
		{
			ID: orphanID, Identifier: "NL-10", Title: "Loose ticket",
			State: StateOpen, ProjectID: &pid,
		},
	}
	byID := map[int]Issue{}
	for _, issue := range issues {
		byID[issue.ID] = issue
	}
	events := []Event{{
		ID: "e1", At: now, Actor: "cursor", Kind: EventCreated,
		Identifier: "P-1", Title: "Tracker", ProjectID: &pid, TargetKind: "project",
	}}

	bundle := BuildProjectBundle(Project{
		ID: 1, Identifier: "P-1", Title: "Tracker", Destination: "Ship it.",
		CreatedAt: now, UpdatedAt: now,
	}, issues, byID, events)

	if bundle.Kind != ProjectBundleKind || bundle.Version != ProjectBundleVersion {
		t.Fatalf("header: %+v", bundle)
	}
	if bundle.Readme != ProjectBundleReadme {
		t.Fatalf("readme: %q", bundle.Readme)
	}
	if bundle.Filename() != "P-1-tracker.nlproject.json" {
		t.Fatalf("filename: %s", bundle.Filename())
	}
	if bundle.Status.Kind != ProjectStatusKind || bundle.Project.Stage != StageImplementing {
		t.Fatalf("status/stage: %+v %+v", bundle.Status, bundle.Project)
	}
	if len(bundle.Maps) != 1 || len(bundle.Specs) != 1 || len(bundle.Plans) != 1 || len(bundle.Bugs) != 1 {
		t.Fatalf("artifacts maps=%d specs=%d plans=%d bugs=%d", len(bundle.Maps), len(bundle.Specs), len(bundle.Plans), len(bundle.Bugs))
	}
	m := bundle.Maps[0]
	if m.Body == "" || len(m.Tickets) != 2 {
		t.Fatalf("map tickets: %+v", m)
	}
	if m.Tickets[0].ID != ticketID || m.Tickets[0].Body != "JSON on disk?" || len(m.Tickets[0].Comments) != 1 {
		t.Fatalf("map ticket: %+v", m.Tickets[0])
	}
	if len(m.Tickets[0].Tickets) != 1 || m.Tickets[0].Tickets[0].ID != grandID {
		t.Fatalf("nested grandchild: %+v", m.Tickets[0].Tickets)
	}
	if m.Tickets[1].Blocked || m.Tickets[1].OpenBlockers != 0 {
		t.Fatalf("closed blocker should not keep ticket blocked: %+v", m.Tickets[1])
	}
	if bundle.Plans[0].Tickets[0].ID != planTicketID || bundle.Plans[0].Tickets[0].Body != "Streamable HTTP." {
		t.Fatalf("plan tickets: %+v", bundle.Plans[0].Tickets)
	}
	if bundle.Bugs[0].Identifier != "B-1" || bundle.Bugs[0].Body != "The row wraps." {
		t.Fatalf("bug: %+v", bundle.Bugs[0])
	}
	if len(bundle.Other) != 1 || bundle.Other[0].ID != orphanID {
		t.Fatalf("other: %+v", bundle.Other)
	}
	if len(bundle.Events) != 1 || bundle.Events[0].ID != "e1" {
		t.Fatalf("events: %+v", bundle.Events)
	}
}

func TestProjectBundleFilenameFallback(t *testing.T) {
	b := ProjectBundle{Project: ProjectSnapshot{Title: "Hello, World!"}}
	if b.Filename() != "project-hello-world.nlproject.json" {
		t.Fatalf("filename: %s", b.Filename())
	}
}
