package model

import (
	"sort"
	"strings"
	"time"
	"unicode"
)

const (
	MapBundleKind    = "nonlinear.map"
	MapBundleVersion = 1

	ProjectBundleKind    = "nonlinear.project"
	ProjectBundleVersion = 1
	ProjectBundleReadme  = "NonLinear project snapshot for review by a person or an AI. Start with status (stage, counts, frontier, nextAction). Then read maps (wayfinding tickets nested, with bodies and comments), specs, plans (implementation tickets nested), bugs, manual tests (markdown UI scripts), and events. P-n is the project, NL-n is an issue, B-n is a bug, T-n is a manual test. This file is a review dump, not an import_map bundle."
)

// MapBundle is a portable single-map document: the map issue plus every
// descendant, comments included. IDs inside the bundle are local to the
// file; importers allocate new tracker ids.
type MapBundle struct {
	Kind       string    `json:"kind"`
	Version    int       `json:"version"`
	ExportedAt time.Time `json:"exportedAt"`
	RootID     int       `json:"rootId"`
	Issues     []Issue   `json:"issues"`
}

func (b MapBundle) Filename() string {
	name := "map"
	for _, issue := range b.Issues {
		if issue.ID != b.RootID {
			continue
		}
		name = issue.Identifier
		if slug := SlugTitle(issue.Title); slug != "" {
			name += "-" + slug
		}
		break
	}
	if name == "" {
		name = "map"
	}
	return name + ".nlmap.json"
}

// ExportIssue is a full issue in a project snapshot, with tickets nested
// under maps and plans so a reviewer can follow the tree without joining ids.
type ExportIssue struct {
	Issue
	Frontier     bool          `json:"frontier"`
	Blocked      bool          `json:"blocked"`
	OpenBlockers int           `json:"openBlockers"`
	Tickets      []ExportIssue `json:"tickets,omitempty"`
}

// ProjectSnapshot is the project identity in a review dump.
type ProjectSnapshot struct {
	ID          int       `json:"id"`
	Identifier  string    `json:"identifier"`
	Title       string    `json:"title"`
	Destination string    `json:"destination,omitempty"`
	Repo        string    `json:"repo,omitempty"`
	Stage       string    `json:"stage"`
	CreatedAt   time.Time `json:"createdAt"`
	UpdatedAt   time.Time `json:"updatedAt"`
}

// ProjectBundle is a project-level JSON dump for a human or AI reviewer.
// It is not an import format.
type ProjectBundle struct {
	Kind       string          `json:"kind"`
	Version    int             `json:"version"`
	ExportedAt time.Time       `json:"exportedAt"`
	Readme     string          `json:"readme"`
	Project    ProjectSnapshot `json:"project"`
	Status     ProjectStatus   `json:"status"`
	Maps       []ExportIssue   `json:"maps"`
	Specs      []ExportIssue   `json:"specs"`
	Plans      []ExportIssue   `json:"plans"`
	Bugs       []ExportIssue   `json:"bugs"`
	Tests      []ExportIssue   `json:"tests"`
	Other      []ExportIssue   `json:"other,omitempty"`
	Events     []Event         `json:"events"`
}

func (b ProjectBundle) Filename() string {
	name := strings.TrimSpace(b.Project.Identifier)
	if name == "" {
		name = "project"
	}
	if slug := SlugTitle(b.Project.Title); slug != "" {
		name += "-" + slug
	}
	return name + ".nlproject.json"
}

// BuildProjectBundle assembles a nested review dump from a Project and the
// issues on it. byID should include every issue in the tracker so blocker
// edges resolve. Tickets nest under their map or plan; leftover non-artifact
// issues land in Other.
func BuildProjectBundle(project Project, issues []Issue, byID map[int]Issue, events []Event) ProjectBundle {
	nested := map[int]bool{}
	bundle := ProjectBundle{
		Kind:       ProjectBundleKind,
		Version:    ProjectBundleVersion,
		ExportedAt: time.Now().UTC(),
		Readme:     ProjectBundleReadme,
		Project: ProjectSnapshot{
			ID:          project.ID,
			Identifier:  project.Identifier,
			Title:       project.Title,
			Destination: ProjectDestination(project, issues),
			Repo:        project.Repo,
			Stage:       DeriveStage(issues),
			CreatedAt:   project.CreatedAt,
			UpdatedAt:   project.UpdatedAt,
		},
		Status: BuildProjectStatus(project, issues, byID),
		Maps:   []ExportIssue{},
		Specs:  []ExportIssue{},
		Plans:  []ExportIssue{},
		Bugs:   []ExportIssue{},
		Tests:  []ExportIssue{},
		Events: append([]Event(nil), events...),
	}
	if bundle.Events == nil {
		bundle.Events = []Event{}
	}
	for _, issue := range issues {
		switch {
		case IsMap(issue):
			item := exportIssue(issue, byID)
			item.Tickets = ticketTree(issue.ID, issues, byID, nested)
			bundle.Maps = append(bundle.Maps, item)
		case IsSpec(issue):
			bundle.Specs = append(bundle.Specs, exportIssue(issue, byID))
		case IsPlan(issue):
			item := exportIssue(issue, byID)
			item.Tickets = ticketTree(issue.ID, issues, byID, nested)
			bundle.Plans = append(bundle.Plans, item)
		case IsBug(issue):
			bundle.Bugs = append(bundle.Bugs, exportIssue(issue, byID))
		case IsTest(issue):
			bundle.Tests = append(bundle.Tests, exportIssue(issue, byID))
		}
	}
	for _, issue := range issues {
		if IsArtifact(issue) || IsBug(issue) || IsTest(issue) || nested[issue.ID] {
			continue
		}
		bundle.Other = append(bundle.Other, exportIssue(issue, byID))
	}
	sortExportIssues(bundle.Maps)
	sortExportIssues(bundle.Specs)
	sortExportIssues(bundle.Plans)
	sortExportIssues(bundle.Bugs)
	sortExportIssues(bundle.Tests)
	sortExportIssues(bundle.Other)
	return bundle
}

func exportIssue(issue Issue, byID map[int]Issue) ExportIssue {
	frontier := IsFrontier(issue, byID)
	if IsTest(issue) {
		frontier = IsTestReady(issue, byID)
	}
	return ExportIssue{
		Issue:        CloneIssue(issue),
		Frontier:     frontier,
		Blocked:      IsBlocked(issue, byID),
		OpenBlockers: OpenBlockerCount(issue, byID),
	}
}

func ticketTree(parentID int, issues []Issue, byID map[int]Issue, nested map[int]bool) []ExportIssue {
	kids := []ExportIssue{}
	for _, issue := range issues {
		if issue.ParentID == nil || *issue.ParentID != parentID {
			continue
		}
		if IsArtifact(issue) || IsBug(issue) || IsTest(issue) {
			continue
		}
		nested[issue.ID] = true
		item := exportIssue(issue, byID)
		item.Tickets = ticketTree(issue.ID, issues, byID, nested)
		kids = append(kids, item)
	}
	sortExportIssues(kids)
	return kids
}

func sortExportIssues(items []ExportIssue) {
	sort.Slice(items, func(i, j int) bool { return items[i].ID < items[j].ID })
}

func SlugTitle(title string) string {
	var b strings.Builder
	dash := false
	n := 0
	for _, r := range strings.ToLower(strings.TrimSpace(title)) {
		if n >= 40 {
			break
		}
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
			dash = false
			n++
			continue
		}
		if !dash && b.Len() > 0 {
			b.WriteByte('-')
			dash = true
			n++
		}
	}
	return strings.Trim(b.String(), "-")
}
