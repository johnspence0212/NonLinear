package model

import (
	"fmt"
	"strings"
)

const (
	PriorityCritical = "critical"
	PriorityHigh     = "high"
	PriorityMedium   = "medium"
	PriorityLow      = "low"
)

// BugPriorities is the canonical order, highest first.
func BugPriorities() []string {
	return []string{PriorityCritical, PriorityHigh, PriorityMedium, PriorityLow}
}

// NormalizeBugPriority maps a user value to a stored priority.
// Empty becomes medium. Accepts p0–p3 and a few aliases.
func NormalizeBugPriority(s string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "", "medium", "med", "normal", "p2":
		return PriorityMedium, nil
	case "critical", "p0", "urgent":
		return PriorityCritical, nil
	case "high", "p1":
		return PriorityHigh, nil
	case "low", "p3":
		return PriorityLow, nil
	default:
		return "", fmt.Errorf("priority must be critical, high, medium, or low")
	}
}

// HasPriority is true for bugs and tests. Tickets and artifacts have none.
func HasPriority(issue Issue) bool {
	return IsBug(issue) || IsTest(issue)
}

// BugPriority is the effective priority for a bug or test. Missing or unknown
// values count as medium. Other kinds have no priority.
func BugPriority(issue Issue) string {
	if !HasPriority(issue) {
		return ""
	}
	p, err := NormalizeBugPriority(issue.Priority)
	if err != nil {
		return PriorityMedium
	}
	return p
}

func bugPriorityRank(priority string) int {
	p, err := NormalizeBugPriority(priority)
	if err != nil {
		p = PriorityMedium
	}
	switch p {
	case PriorityCritical:
		return 0
	case PriorityHigh:
		return 1
	case PriorityMedium:
		return 2
	case PriorityLow:
		return 3
	default:
		return 2
	}
}

// LessBug sorts bugs or tests by priority (critical first) then id.
func LessBug(a, b Issue) bool {
	ra, rb := bugPriorityRank(a.Priority), bugPriorityRank(b.Priority)
	if ra != rb {
		return ra < rb
	}
	return a.ID < b.ID
}

// LessBugPriority sorts status rows the same way as LessBug.
func LessBugPriority(priorityA string, idA int, priorityB string, idB int) bool {
	ra, rb := bugPriorityRank(priorityA), bugPriorityRank(priorityB)
	if ra != rb {
		return ra < rb
	}
	return idA < idB
}
