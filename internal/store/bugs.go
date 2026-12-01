package store

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/johnspence0212/NonLinear/internal/model"
)

type CreateBug struct {
	Title     string
	Body      string
	Priority  string
	ProjectID int
}

func (s *Store) CreateBug(in CreateBug) (model.IssueView, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.createBugLocked(in)
}

func (s *Store) createBugLocked(in CreateBug) (model.IssueView, error) {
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
	if s.db.NextBugID < 1 {
		s.db.NextBugID = 1
	}
	now := time.Now().UTC()
	id := s.db.NextID
	s.db.NextID++
	bugN := s.db.NextBugID
	s.db.NextBugID++
	pid := in.ProjectID
	issue := model.Issue{
		ID:         id,
		Identifier: model.BugIdentifier(bugN),
		Title:      title,
		Body:       in.Body,
		State:      model.StateOpen,
		Labels:     []string{},
		BlockedBy:  []int{},
		LinkedMaps: []int{},
		Project:    model.DefaultProject,
		Kind:       model.KindBug,
		Priority:   priority,
		ProjectID:  &pid,
		CreatedAt:  now,
		UpdatedAt:  now,
		Comments:   []model.Comment{},
	}
	s.db.Issues = append(s.db.Issues, issue)
	s.appendEventLocked(s.eventFromIssueLocked(model.EventCreated, "cursor", "", issue))
	if err := s.saveLocked(); err != nil {
		return model.IssueView{}, err
	}
	return s.viewLocked(s.byIDLocked()[id]), nil
}

func (s *Store) ListBugs(projectID int, state, priority string) ([]model.IssueView, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.listBugsLocked(projectID, state, priority)
}

func (s *Store) listBugsLocked(projectID int, state, priority string) ([]model.IssueView, error) {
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
		if !model.IsBug(issue) {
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
