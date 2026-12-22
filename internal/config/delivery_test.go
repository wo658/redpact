package config

import (
	"strings"
	"testing"
)

func TestDeliverySettings(t *testing.T) {
	const tests = `"tests": {"unit": {"mode": "in-process", "command": "go test"}}`
	cases := []struct {
		name    string
		data    string
		want    Delivery
		wantErr string
	}{
		{name: "unset", data: `{` + tests + `}`, want: Delivery{}},
		{name: "pull request", data: `{` + tests + `, "delivery": {"how": "pr"}}`, want: Delivery{How: "pr"}},
		{name: "merge", data: `{` + tests + `, "delivery": {"how": "merge"}}`, want: Delivery{How: "merge"}},
		{name: "conflicts are reviewed", data: `{` + tests + `, "delivery": {"conflicts": "review"}}`, want: Delivery{Conflicts: "review"}},
		{name: "unknown conflict policy", data: `{` + tests + `, "delivery": {"conflicts": "ask"}}`, wantErr: `delivery.conflicts must be merge or review`},
		{name: "unknown way", data: `{` + tests + `, "delivery": {"how": "email"}}`, wantErr: `delivery.how must be merge or pr`},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			got, _, err := Parse([]byte(tt.data))
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("error = %v, want %q", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if got.Delivery != tt.want {
				t.Fatalf("delivery = %+v, want %+v", got.Delivery, tt.want)
			}
		})
	}
}

func TestDeliveryInLocal(t *testing.T) {
	got, err := ParseLocal([]byte(`{"delivery": {"how": "pr"}}`))
	if err != nil || got.Delivery.How != "pr" {
		t.Fatalf("ParseLocal = %+v, %v; want delivery pr", got.Delivery, err)
	}
	if _, err := ParseLocal([]byte(`{"delivery": {"how": "fax"}}`)); err == nil || !strings.Contains(err.Error(), "delivery.how") {
		t.Fatalf("ParseLocal error = %v, want a delivery.how error", err)
	}
}

func TestDeliveryOver(t *testing.T) {
	tests := []struct {
		name          string
		repo, machine Delivery
		want          How
	}{
		{name: "neither", want: "merge"},
		{name: "machine", machine: Delivery{How: "pr"}, want: "pr"},
		{name: "repository wins", repo: Delivery{How: "merge"}, machine: Delivery{How: "pr"}, want: "merge"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.repo.Over(tt.machine).How; got != tt.want {
				t.Fatalf("How = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestDeliveryConflictsOver(t *testing.T) {
	tests := []struct {
		name          string
		repo, machine Delivery
		want          Conflicts
	}{
		{name: "neither", want: ConflictsMerge},
		{name: "machine", machine: Delivery{Conflicts: ConflictsReview}, want: ConflictsReview},
		{name: "repository wins", repo: Delivery{Conflicts: ConflictsMerge}, machine: Delivery{Conflicts: ConflictsReview}, want: ConflictsMerge},
		{name: "the way is set apart", repo: Delivery{How: HowPR}, machine: Delivery{Conflicts: ConflictsReview}, want: ConflictsReview},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.repo.Over(tt.machine).Conflicts; got != tt.want {
				t.Fatalf("Conflicts = %q, want %q", got, tt.want)
			}
		})
	}
}
