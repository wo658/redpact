package checkout

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/wo658/redpact/internal/evidence"
	"github.com/wo658/redpact/internal/git"
)

var at = time.Date(2026, 12, 3, 9, 0, 0, 0, time.UTC)

func checkout() evidence.Checkout {
	ahead, behind := 2, 1
	return evidence.Checkout{
		ID: "c1", RepoID: "r1", Repo: "/r1", Path: "/wt/c1", Branch: "feature/search",
		Ahead: &ahead, Behind: &behind, UpdatedAt: at,
		Verdict: &evidence.Verdict{State: "ready", Reasons: nil},
	}
}

func TestNewItem(t *testing.T) {
	tests := []struct {
		name            string
		commits         []git.Commit
		working         []git.FileChange
		changedAt       time.Time
		wantTitle       string
		wantForkedFrom  string
		wantUncommitted *Uncommitted
	}{
		{
			name:      "no commits, clean",
			wantTitle: "feature/search",
		},
		{
			name: "titled by the branch, not its first commit",
			commits: []git.Commit{
				{SHA: "c2", Parents: []string{"c1"}, Message: "Rank by score"},
				{SHA: "c1", Parents: []string{"b0"}, Message: "Add search index"},
			},
			wantTitle:      "feature/search",
			wantForkedFrom: "b0",
		},
		{
			name: "uncommitted changes are counted",
			working: []git.FileChange{
				{Path: "a.go", Status: git.StatusModified, Old: []string{"x", "y"}, New: []string{"x", "z", "w"}},
				{Path: "b.go", Status: git.StatusAdded, New: []string{"1"}},
			},
			wantTitle:       "feature/search",
			wantUncommitted: &Uncommitted{Files: 2, Insertions: 3, Deletions: 1, At: at},
		},
		{
			name:            "uncommitted changes are dated by the files, not the last run",
			working:         []git.FileChange{{Path: "b.go", Status: git.StatusAdded, New: []string{"1"}}},
			changedAt:       at.Add(time.Hour),
			wantTitle:       "feature/search",
			wantUncommitted: &Uncommitted{Files: 1, Insertions: 1, At: at.Add(time.Hour)},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			it := NewItem(checkout(), "main", tt.commits, git.Changes{Files: tt.working, ChangedAt: tt.changedAt})
			if it.CheckoutID != "c1" || it.Path != "/wt/c1" || it.Branch != "feature/search" || it.Base != "main" {
				t.Fatalf("item = %+v", it)
			}
			if it.Title != tt.wantTitle || it.ForkedFrom != tt.wantForkedFrom {
				t.Fatalf("title %q forkedFrom %q, want %q %q", it.Title, it.ForkedFrom, tt.wantTitle, tt.wantForkedFrom)
			}
			if *it.Ahead != 2 || *it.Behind != 1 || it.Verdict.State != "ready" || !it.UpdatedAt.Equal(at) {
				t.Fatalf("checkout facts not carried: %+v", it)
			}
			if (it.Uncommitted == nil) != (tt.wantUncommitted == nil) || (it.Uncommitted != nil && *it.Uncommitted != *tt.wantUncommitted) {
				t.Fatalf("uncommitted = %+v, want %+v", it.Uncommitted, tt.wantUncommitted)
			}
			if it.AgentState != AgentStateIdle || it.Delivery.State != evidence.DeliveryStateNone {
				t.Fatalf("defaults = %s %s", it.AgentState, it.Delivery.State)
			}
		})
	}
}

func TestItemCarriesTheDelivery(t *testing.T) {
	c := checkout()
	c.Delivery = &evidence.Delivery{State: evidence.DeliveryStateMerged, How: evidence.HowMerge, Into: "main", Commit: "m1"}
	it := NewItem(c, "main", nil, git.Changes{})
	if it.Delivery.State != evidence.DeliveryStateMerged || it.Delivery.Commit != "m1" || it.Delivery.Conflicts == nil {
		t.Fatalf("delivery = %+v, want the checkout's with a list of conflicts", it.Delivery)
	}
}

// The web reads a list, never null, for an item's files.
func TestItemJSON(t *testing.T) {
	b, err := json.Marshal(NewItem(checkout(), "main", nil, git.Changes{}))
	if err != nil {
		t.Fatal(err)
	}
	for _, gone := range []string{`"agent"`, `"session"`, `"forkedAt"`, `"activity"`} {
		if strings.Contains(string(b), gone+":") {
			t.Fatalf("item JSON %s still has %s, which nothing fills", b, gone)
		}
	}
	for _, want := range []string{`"files":[]`, `"uncommitted":null`, `"delivery":{"state":"none","how":"","into":"","head":"","commit":"","runId":"","reason":"","detail":"","conflicts":[],"agentId":"","url":""}`, `"agentState":"idle"`} {
		if !strings.Contains(string(b), want) {
			t.Fatalf("item JSON %s lacks %s", b, want)
		}
	}
}

func TestLineStats(t *testing.T) {
	tests := []struct {
		name     string
		old, new []string
		ins, del int
	}{
		{"same", []string{"a", "b"}, []string{"a", "b"}, 0, 0},
		{"added file", nil, []string{"a", "b"}, 2, 0},
		{"deleted file", []string{"a"}, nil, 0, 1},
		{"changed line", []string{"a", "b"}, []string{"a", "c"}, 1, 1},
		{"duplicate lines count each", []string{"x"}, []string{"x", "x"}, 1, 0},
		{"both nil", nil, nil, 0, 0},
		{"both empty", []string{}, []string{}, 0, 0},
		{"lines added around kept ones", []string{"a", "b"}, []string{"z", "a", "m", "b", "y"}, 3, 0},
		{"lines removed around kept ones", []string{"z", "a", "m", "b", "y"}, []string{"a", "b"}, 0, 3},
		{"every line replaced", []string{"a", "b"}, []string{"c", "d", "e"}, 3, 2},
		{"moved lines are not counted", []string{"a", "b", "c"}, []string{"c", "a", "b"}, 0, 0},
		{"removed duplicate counts once", []string{"x", "x", "x"}, []string{"x"}, 0, 2},
		{"blank lines are lines", []string{"a", ""}, []string{"", "", "a"}, 1, 0},
		{"lines differ by whitespace", []string{"a"}, []string{"a "}, 1, 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if ins, del := LineStats(tt.old, tt.new); ins != tt.ins || del != tt.del {
				t.Fatalf("LineStats = %d %d, want %d %d", ins, del, tt.ins, tt.del)
			}
		})
	}
}

func TestWithAgent(t *testing.T) {
	now := time.Date(2026, 12, 3, 10, 0, 0, 0, time.UTC)
	tests := []struct {
		name    string
		item    Item
		agentID string
		state   AgentState
	}{
		{"nothing", Item{}, "", AgentStateIdle},
		{"files changed just now", Item{Uncommitted: &Uncommitted{At: now.Add(-30 * time.Second)}}, "", AgentStateEditing},
		{"files changed a while ago", Item{Uncommitted: &Uncommitted{At: now.Add(-ActiveWindow - time.Second)}}, "", AgentStateIdle},
		{"an agent Redpact started", Item{Uncommitted: &Uncommitted{At: now}}, "a1", AgentStateWorking},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := WithAgent(tt.item, now, tt.agentID)
			if got.AgentState != tt.state || got.AgentID != tt.agentID {
				t.Fatalf("got %s %q, want %s %q", got.AgentState, got.AgentID, tt.state, tt.agentID)
			}
		})
	}
}
