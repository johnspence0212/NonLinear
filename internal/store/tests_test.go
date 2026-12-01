package store

import (
	"errors"
	"strings"
	"testing"

	"github.com/johnspence0212/NonLinear/internal/model"
)

func TestCreateAndListTests(t *testing.T) {
	s := testStore(t)
	p, err := s.CreateProject(CreateProject{Title: "Tracker"})
	if err != nil {
		t.Fatal(err)
	}

	first, err := s.CreateTest(CreateTest{Title: "Sign in on mobile", ProjectID: p.ID})
	if err != nil {
		t.Fatal(err)
	}
	if first.Identifier != "T-1" || first.Kind != model.KindTest || first.Priority != model.PriorityMedium || first.ProjectID == nil || *first.ProjectID != p.ID {
		t.Fatalf("first: %+v", first)
	}
	if first.Body != model.TestSkeleton() {
		t.Fatalf("skeleton: %q", first.Body)
	}
	if !first.Frontier || first.Blocked {
		t.Fatalf("ready test should be frontier in the test zone: %+v", first)
	}

	second, err := s.CreateTest(CreateTest{Title: "Create a project", Body: "## Steps\n\n1. Click new\n", ProjectID: p.ID})
	if err != nil {
		t.Fatal(err)
	}
	if second.Identifier != "T-2" {
		t.Fatalf("second identifier %s", second.Identifier)
	}
	if second.Body != "## Steps\n\n1. Click new" && second.Body != "## Steps\n\n1. Click new\n" {
		t.Fatalf("custom body: %q", second.Body)
	}

	if _, err := s.CreateTest(CreateTest{Title: "No project"}); err == nil {
		t.Fatal("expected missing project to fail")
	}

	proj, err := s.GetProject(p.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(proj.Tests) != 2 || proj.Tests[0].Identifier != "T-1" || proj.Tests[1].Identifier != "T-2" {
		t.Fatalf("project tests: %+v", proj.Tests)
	}

	open, err := s.ListTests(p.ID, model.StateOpen, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(open) != 2 {
		t.Fatalf("open: %d", len(open))
	}
	closed := model.StateClosed
	if _, err := s.Update(first.ID, UpdateIssue{State: &closed}); err != nil {
		t.Fatal(err)
	}
	got, err := s.ListTests(p.ID, model.StateOpen, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].ID != second.ID {
		t.Fatalf("after close: %+v", got)
	}

	status, err := s.ProjectStatus(&p.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	if status.Progress.Tests.Total != 2 || status.Progress.Tests.Open != 1 || status.Progress.Tests.Closed != 1 {
		t.Fatalf("status tests: %+v", status.Progress.Tests)
	}
	if status.Progress.Tickets.Total != 0 {
		t.Fatalf("tests should not count as tickets: %+v", status.Progress.Tickets)
	}
	if len(status.Tests) != 2 {
		t.Fatalf("status tests list: %+v", status.Tests)
	}
	if status.Next != nil && strings.HasPrefix(status.Next.Identifier, "T-") {
		t.Fatalf("tests must not be wayfinding next: %+v", status.Next)
	}
	for _, item := range status.Frontier {
		if item.Identifier == "T-1" || item.Identifier == "T-2" {
			t.Fatalf("test on wayfinding frontier: %+v", status.Frontier)
		}
	}

	front := s.Frontier(nil)
	for _, issue := range front {
		if issue.Kind == model.KindTest {
			t.Fatalf("test on wayfinding frontier list: %+v", issue)
		}
	}

	home := s.Home()
	for _, item := range append(append(append([]model.IssueSummary{}, home.Frontier...), home.Claimed...), home.Blocked...) {
		if item.ID == second.ID {
			t.Fatalf("test on home now strip: %+v", item)
		}
	}

	foundCreated := false
	for _, ev := range home.Events {
		if ev.IssueID != nil && *ev.IssueID == first.ID && ev.TargetKind == "test" && ev.Kind == model.EventCreated {
			foundCreated = true
		}
	}
	if !foundCreated {
		t.Fatalf("expected created event with targetKind test: %+v", home.Events)
	}

	if _, err := s.Wipe(); err != nil {
		t.Fatal(err)
	}
	p2, err := s.CreateProject(CreateProject{Title: "Again"})
	if err != nil {
		t.Fatal(err)
	}
	again, err := s.CreateTest(CreateTest{Title: "First after wipe", ProjectID: p2.ID})
	if err != nil {
		t.Fatal(err)
	}
	if again.Identifier != "T-1" {
		t.Fatalf("after wipe identifier %s", again.Identifier)
	}
}

func TestTestBlockersMustBeOtherTests(t *testing.T) {
	s := testStore(t)
	p, err := s.CreateProject(CreateProject{Title: "Tracker"})
	if err != nil {
		t.Fatal(err)
	}
	ticket, err := s.Create(CreateIssue{Title: "A ticket", ProjectID: &p.ID})
	if err != nil {
		t.Fatal(err)
	}
	t1, err := s.CreateTest(CreateTest{Title: "First", ProjectID: p.ID})
	if err != nil {
		t.Fatal(err)
	}

	if _, err := s.CreateTest(CreateTest{Title: "Blocked by ticket", ProjectID: p.ID, BlockedBy: []int{ticket.ID}}); err == nil {
		t.Fatal("expected ticket blocker to fail")
	} else if !errors.Is(err, ErrInvalid) || !strings.Contains(err.Error(), "other tests") {
		t.Fatalf("ticket blocker: %v", err)
	}

	if _, err := s.SetBlockedBy(t1.ID, []int{ticket.ID}); err == nil {
		t.Fatal("expected set_blocked_by ticket to fail")
	} else if !errors.Is(err, ErrInvalid) || !strings.Contains(err.Error(), "other tests") {
		t.Fatalf("set ticket blocker: %v", err)
	}

	t2, err := s.CreateTest(CreateTest{Title: "Second", ProjectID: p.ID, BlockedBy: []int{t1.ID}})
	if err != nil {
		t.Fatal(err)
	}
	if len(t2.BlockedBy) != 1 || t2.BlockedBy[0] != t1.ID || !t2.Blocked {
		t.Fatalf("blocked test: %+v", t2)
	}
	if t2.Frontier {
		t.Fatal("blocked test should not be ready")
	}
	if len(t2.Blockers) != 1 || t2.Blockers[0].ID != t1.ID || !t2.Blockers[0].Frontier || t2.Blockers[0].Blocked {
		t.Fatalf("blocker summary should show T-1 as ready: %+v", t2.Blockers)
	}

	other, err := s.CreateProject(CreateProject{Title: "Other"})
	if err != nil {
		t.Fatal(err)
	}
	foreign, err := s.CreateTest(CreateTest{Title: "Elsewhere", ProjectID: other.ID})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetBlockedBy(t2.ID, []int{foreign.ID}); err == nil {
		t.Fatal("expected cross-project test blocker to fail")
	} else if !errors.Is(err, ErrInvalid) || !strings.Contains(err.Error(), "same project") {
		t.Fatalf("cross-project: %v", err)
	}
}

func TestRunTestAndRunAllTests(t *testing.T) {
	s := testStore(t)
	p, err := s.CreateProject(CreateProject{Title: "Tracker"})
	if err != nil {
		t.Fatal(err)
	}
	t1, err := s.CreateTest(CreateTest{Title: "Sign in", ProjectID: p.ID})
	if err != nil {
		t.Fatal(err)
	}
	t2, err := s.CreateTest(CreateTest{Title: "Create a project", ProjectID: p.ID, BlockedBy: []int{t1.ID}})
	if err != nil {
		t.Fatal(err)
	}

	if _, err := s.RunTest(&t2.ID, ""); err == nil {
		t.Fatal("expected blocked run to fail")
	} else if !errors.Is(err, ErrInvalid) || !strings.Contains(err.Error(), "blocked") {
		t.Fatalf("blocked run: %v", err)
	}

	suite, err := s.RunAllTests(&p.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	if suite.Kind != model.TestRunKind || len(suite.Tests) != 2 {
		t.Fatalf("suite: %+v", suite)
	}
	if suite.Tests[0].Identifier != "T-1" || !suite.Tests[0].Runnable {
		t.Fatalf("first row: %+v", suite.Tests[0])
	}
	if suite.Tests[1].Identifier != "T-2" || suite.Tests[1].Runnable {
		t.Fatalf("second row: %+v", suite.Tests[1])
	}
	if suite.Next == nil || suite.Next.Identifier != "T-1" {
		t.Fatalf("next: %+v", suite.Next)
	}
	if suite.Next.Assignee != nil && *suite.Next.Assignee != "" {
		t.Fatal("run_all_tests must not claim")
	}
	got, err := s.Get(t1.ID)
	if err != nil {
		t.Fatal(err)
	}
	if model.AssigneeValue(got.Issue) != "" {
		t.Fatalf("T-1 claimed by run all: %+v", got)
	}

	ran, err := s.RunTest(nil, "T-1")
	if err != nil {
		t.Fatal(err)
	}
	if ran.Identifier != "T-1" || model.AssigneeValue(ran.Issue) != "cursor" {
		t.Fatalf("claimed: %+v", ran)
	}
	if ran.Body != model.TestSkeleton() {
		t.Fatalf("body: %q", ran.Body)
	}

	closed := model.StateClosed
	if _, err := s.Update(t1.ID, UpdateIssue{State: &closed}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.RunTest(&t1.ID, ""); err == nil {
		t.Fatal("expected closed run to fail")
	}

	after, err := s.RunAllTests(nil, "P-1")
	if err != nil {
		t.Fatal(err)
	}
	if len(after.Tests) != 1 || after.Tests[0].Identifier != "T-2" || !after.Tests[0].Runnable {
		t.Fatalf("after close: %+v", after.Tests)
	}
	if after.Next == nil || after.Next.Identifier != "T-2" {
		t.Fatalf("next after close: %+v", after.Next)
	}

	status, err := s.ProjectStatus(&p.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	if status.Next != nil {
		t.Fatalf("wayfinding next should stay empty: %+v", status.Next)
	}
}

func TestTitlesDoNotAutoChain(t *testing.T) {
	s := testStore(t)
	p, err := s.CreateProject(CreateProject{Title: "Tracker"})
	if err != nil {
		t.Fatal(err)
	}
	a, err := s.CreateTest(CreateTest{Title: "A", ProjectID: p.ID})
	if err != nil {
		t.Fatal(err)
	}
	b, err := s.CreateTest(CreateTest{Title: "B", ProjectID: p.ID})
	if err != nil {
		t.Fatal(err)
	}
	if len(a.BlockedBy) != 0 || len(b.BlockedBy) != 0 {
		t.Fatalf("titles must not auto-chain: %+v %+v", a, b)
	}
}

func TestTestPriority(t *testing.T) {
	s := testStore(t)
	p, err := s.CreateProject(CreateProject{Title: "Tracker"})
	if err != nil {
		t.Fatal(err)
	}
	low, err := s.CreateTest(CreateTest{Title: "Smoke", Priority: "low", ProjectID: p.ID})
	if err != nil {
		t.Fatal(err)
	}
	crit, err := s.CreateTest(CreateTest{Title: "Checkout", Priority: "p0", ProjectID: p.ID})
	if err != nil {
		t.Fatal(err)
	}
	if crit.Priority != model.PriorityCritical {
		t.Fatalf("p0: %s", crit.Priority)
	}
	if _, err := s.CreateTest(CreateTest{Title: "Bad", Priority: "urgent-ish", ProjectID: p.ID}); err == nil {
		t.Fatal("expected invalid priority")
	}

	listed, err := s.ListTests(p.ID, "", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(listed) != 2 || listed[0].ID != crit.ID || listed[1].ID != low.ID {
		t.Fatalf("order: %+v", listed)
	}
	high := model.PriorityHigh
	updated, err := s.Update(low.ID, UpdateIssue{Priority: &high})
	if err != nil {
		t.Fatal(err)
	}
	if updated.Priority != model.PriorityHigh {
		t.Fatalf("updated: %s", updated.Priority)
	}
	only, err := s.ListTests(p.ID, "", "critical")
	if err != nil {
		t.Fatal(err)
	}
	if len(only) != 1 || only[0].ID != crit.ID {
		t.Fatalf("filter: %+v", only)
	}

	proj, err := s.GetProject(p.ID)
	if err != nil {
		t.Fatal(err)
	}
	if proj.Tests[0].ID != crit.ID {
		t.Fatalf("project order: %+v", proj.Tests)
	}

	suite, err := s.RunAllTests(&p.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	if suite.Next == nil || suite.Next.ID != crit.ID {
		t.Fatalf("run all next: %+v", suite.Next)
	}
	if len(suite.Tests) != 2 || suite.Tests[0].ID != crit.ID {
		t.Fatalf("run all order: %+v", suite.Tests)
	}
}
