package model

import "testing"

func TestNormalizeBugPriority(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"", PriorityMedium},
		{"MEDIUM", PriorityMedium},
		{"p2", PriorityMedium},
		{"p0", PriorityCritical},
		{"urgent", PriorityCritical},
		{"P1", PriorityHigh},
		{"low", PriorityLow},
		{"p3", PriorityLow},
	}
	for _, tc := range cases {
		got, err := NormalizeBugPriority(tc.in)
		if err != nil || got != tc.want {
			t.Errorf("%q: got %q %v want %q", tc.in, got, err, tc.want)
		}
	}
	if _, err := NormalizeBugPriority("urgent-ish"); err == nil {
		t.Fatal("expected invalid priority")
	}
}

func TestLessBug(t *testing.T) {
	low := Issue{ID: 1, Kind: KindBug, Priority: PriorityLow}
	crit := Issue{ID: 2, Kind: KindBug, Priority: PriorityCritical}
	high := Issue{ID: 3, Kind: KindBug, Priority: PriorityHigh}
	if !LessBug(crit, high) || !LessBug(high, low) {
		t.Fatal("expected critical < high < low")
	}
	a := Issue{ID: 4, Kind: KindBug, Priority: PriorityHigh}
	b := Issue{ID: 8, Kind: KindBug, Priority: PriorityHigh}
	if !LessBug(a, b) {
		t.Fatal("same priority sorts by id")
	}
	legacy := Issue{ID: 9, Kind: KindBug}
	if !LessBug(crit, legacy) {
		t.Fatal("missing priority counts as medium")
	}
	lowTest := Issue{ID: 1, Kind: KindTest, Priority: PriorityLow}
	critTest := Issue{ID: 2, Kind: KindTest, Priority: PriorityCritical}
	if !HasPriority(critTest) || BugPriority(critTest) != PriorityCritical {
		t.Fatal("tests share bug priority")
	}
	if !LessBug(critTest, lowTest) {
		t.Fatal("tests sort critical first")
	}
	ticket := Issue{ID: 3, Kind: ""}
	if HasPriority(ticket) || BugPriority(ticket) != "" {
		t.Fatal("tickets have no priority")
	}
}
