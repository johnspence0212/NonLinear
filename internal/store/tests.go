package store

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/johnspence0212/NonLinear/internal/model"
)

type CreateTest struct {
	Title     string
	Body      string
	Priority  string
	ProjectID int
	BlockedBy []int
}

func (s *Store) CreateTest(in CreateTest) (model.IssueView, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.createTestLocked(in)
}

func (s *Store) createTestLocked(in CreateTest) (model.IssueView, error) {
	title := strings.TrimSpace(in.Title)
	if title == "" {
		return model.IssueView{}, fmt.Errorf("%w: title is required", ErrInvalid)
	}
	if s.findProjectLocked(in.ProjectID) == nil {
		return model.IssueView{}, fmt.Errorf("%w: project %d", ErrNotFound, in.ProjectID)
	}
	priority, err := model.NormalizeBugPriority(in.Priority)
	if err != nil {
		return model.IssueView{}, fmt.Errorf("%w: %s", ErrInvalid, err.Error())
	}
	if s.db.NextTestID < 1 {
		s.db.NextTestID = 1
	}
	pid := in.ProjectID
	blockers := []int{}
	if len(in.BlockedBy) > 0 {
		clean, err := s.cleanTestBlockersLocked(model.Issue{Kind: model.KindTest, ProjectID: &pid}, in.BlockedBy)
		if err != nil {
			return model.IssueView{}, err
		}
		blockers = clean
	}
	body := strings.TrimSpace(in.Body)
	if body == "" {
		body = model.TestSkeleton()
	}
	now := time.Now().UTC()
	id := s.db.NextID
	s.db.NextID++
	testN := s.db.NextTestID
	s.db.NextTestID++
	issue := model.Issue{
		ID:         id,
		Identifier: model.TestIdentifier(testN),
		Title:      title,
		Body:       body,
		State:      model.StateOpen,
		Labels:     []string{},
		BlockedBy:  blockers,
		LinkedMaps: []int{},
		Project:    model.DefaultProject,
		Kind:       model.KindTest,
		Priority:   priority,
		ProjectID:  &pid,
		CreatedAt:  now,
		UpdatedAt:  now,
		Comments:   []model.Comment{},
	}
	s.db.Issues = append(s.db.Issues, issue)
	s.appendEventLocked(s.eventFromIssueLocked(model.EventCreated, "cursor", "", issue))
	if len(issue.BlockedBy) > 0 {
		ids := make([]string, 0, len(issue.BlockedBy))
		for _, bid := range issue.BlockedBy {
			if b, ok := s.findLocked(bid); ok {
				ids = append(ids, b.Identifier)
			}
		}
		s.appendEventLocked(s.eventFromIssueLocked(model.EventBlocked, "cursor", "blocked by "+strings.Join(ids, ", "), issue))
	}
	if err := s.saveLocked(); err != nil {
		return model.IssueView{}, err
	}
	return s.viewLocked(s.byIDLocked()[id]), nil
}

func (s *Store) cleanTestBlockersLocked(issue model.Issue, blockerIDs []int) ([]int, error) {
	seen := map[int]bool{}
	clean := []int{}
	for _, bid := range blockerIDs {
		if bid == issue.ID {
			return nil, ErrSelfRelation
		}
		if seen[bid] {
			continue
		}
		blocker, ok := s.findLocked(bid)
		if !ok {
			return nil, fmt.Errorf("%w: blocker %d", ErrNotFound, bid)
		}
		if err := s.checkTestBlockerLocked(issue, blocker); err != nil {
			return nil, err
		}
		seen[bid] = true
		clean = append(clean, bid)
	}
	return clean, nil
}

func (s *Store) ListTests(projectID int, state, priority string) ([]model.IssueView, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.listTestsLocked(projectID, state, priority)
}

func (s *Store) listTestsLocked(projectID int, state, priority string) ([]model.IssueView, error) {
	want := ""
	if strings.TrimSpace(priority) != "" {
		p, err := model.NormalizeBugPriority(priority)
		if err != nil {
			return nil, fmt.Errorf("%w: %s", ErrInvalid, err.Error())
		}
		want = p
	}
	out := []model.IssueView{}
	state = strings.TrimSpace(state)
	for _, issue := range s.db.Issues {
		if !model.IsTest(issue) {
			continue
		}
		if issue.ProjectID == nil || *issue.ProjectID != projectID {
			continue
		}
		if state != "" && issue.State != state {
			continue
		}
		if want != "" && model.BugPriority(issue) != want {
			continue
		}
		out = append(out, s.viewLocked(issue))
	}
	sort.Slice(out, func(i, j int) bool { return model.LessBug(out[i].Issue, out[j].Issue) })
	return out, nil
}

func (s *Store) RunTest(id *int, query string) (model.IssueView, error) {
	s.mu.Lock()
	issue, err := s.lookupTestLocked(id, query)
	if err != nil {
		s.mu.Unlock()
		return model.IssueView{}, err
	}
	if issue.State != model.StateOpen {
		s.mu.Unlock()
		return model.IssueView{}, fmt.Errorf("%w: test %s is closed", ErrInvalid, issue.Identifier)
	}
	if model.IsBlocked(issue, s.byIDLocked()) {
		s.mu.Unlock()
		return model.IssueView{}, fmt.Errorf("%w: test %s is blocked", ErrInvalid, issue.Identifier)
	}
	issueID := issue.ID
	s.mu.Unlock()
	return s.Claim(issueID, "cursor")
}

func (s *Store) RunAllTests(id *int, query string) (model.TestRun, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, err := s.lookupProjectLocked(id, query)
	if err != nil {
		return model.TestRun{}, err
	}
	open, err := s.listTestsLocked(p.ID, model.StateOpen, "")
	if err != nil {
		return model.TestRun{}, err
	}
	ordered := orderTests(open)
	items := make([]model.TestRunItem, 0, len(ordered))
	var next *model.IssueView
	for _, test := range ordered {
		item := model.TestRunItem{IssueView: test, Runnable: !test.Blocked}
		items = append(items, item)
		if next == nil && item.Runnable {
			cp := test
			next = &cp
		}
	}
	return model.TestRun{
		Kind:  model.TestRunKind,
		Next:  next,
		Tests: items,
	}, nil
}

func orderTests(tests []model.IssueView) []model.IssueView {
	ids := map[int]bool{}
	byID := map[int]model.IssueView{}
	for _, t := range tests {
		ids[t.ID] = true
		byID[t.ID] = t
	}
	inDeg := map[int]int{}
	deps := map[int][]int{}
	for _, t := range tests {
		inDeg[t.ID] = 0
	}
	for _, t := range tests {
		for _, bid := range t.BlockedBy {
			if !ids[bid] {
				continue
			}
			inDeg[t.ID]++
			deps[bid] = append(deps[bid], t.ID)
		}
	}
	ready := []int{}
	for _, t := range tests {
		if inDeg[t.ID] == 0 {
			ready = append(ready, t.ID)
		}
	}
	sortTestIDs(ready, byID)
	out := make([]model.IssueView, 0, len(tests))
	seen := map[int]bool{}
	for len(ready) > 0 {
		cur := ready[0]
		ready = ready[1:]
		if seen[cur] {
			continue
		}
		seen[cur] = true
		out = append(out, byID[cur])
		nextIDs := append([]int{}, deps[cur]...)
		sortTestIDs(nextIDs, byID)
		for _, nid := range nextIDs {
			inDeg[nid]--
			if inDeg[nid] == 0 {
				ready = append(ready, nid)
				sortTestIDs(ready, byID)
			}
		}
	}
	rest := []int{}
	for _, t := range tests {
		if !seen[t.ID] {
			rest = append(rest, t.ID)
		}
	}
	sortTestIDs(rest, byID)
	for _, id := range rest {
		out = append(out, byID[id])
	}
	return out
}

func sortTestIDs(ids []int, byID map[int]model.IssueView) {
	sort.SliceStable(ids, func(i, j int) bool {
		return model.LessBug(byID[ids[i]].Issue, byID[ids[j]].Issue)
	})
}

func (s *Store) lookupTestLocked(id *int, query string) (model.Issue, error) {
	if id != nil {
		issue, ok := s.findLocked(*id)
		if !ok || !model.IsTest(issue) {
			return model.Issue{}, fmt.Errorf("%w: test %d", ErrNotFound, *id)
		}
		return issue, nil
	}
	q := strings.TrimSpace(query)
	if q == "" {
		return model.Issue{}, fmt.Errorf("%w: id or query is required", ErrInvalid)
	}
	if n, ok := model.ParseTestIdentifier(q); ok {
		for _, issue := range s.db.Issues {
			if model.IsTest(issue) {
				if tn, ok := model.ParseTestIdentifier(issue.Identifier); ok && tn == n {
					return issue, nil
				}
			}
		}
		return model.Issue{}, fmt.Errorf("%w: test %q", ErrNotFound, q)
	}
	if n, err := strconv.Atoi(q); err == nil && n > 0 {
		issue, ok := s.findLocked(n)
		if !ok || !model.IsTest(issue) {
			return model.Issue{}, fmt.Errorf("%w: test %d", ErrNotFound, n)
		}
		return issue, nil
	}
	lower := strings.ToLower(q)
	var exact, partial []model.Issue
	for _, issue := range s.db.Issues {
		if !model.IsTest(issue) {
			continue
		}
		title := strings.ToLower(issue.Title)
		if title == lower {
			exact = append(exact, issue)
			continue
		}
		if strings.Contains(title, lower) {
			partial = append(partial, issue)
		}
	}
	if len(exact) == 1 {
		return exact[0], nil
	}
	if len(exact) > 1 {
		return model.Issue{}, fmt.Errorf("%w: query %q matches multiple tests", ErrInvalid, q)
	}
	if len(partial) == 1 {
		return partial[0], nil
	}
	if len(partial) > 1 {
		return model.Issue{}, fmt.Errorf("%w: query %q matches multiple tests", ErrInvalid, q)
	}
	return model.Issue{}, fmt.Errorf("%w: test %q", ErrNotFound, q)
}
