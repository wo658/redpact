package evidence

import (
	"encoding/json"
	"reflect"
	"testing"
)

func TestNoDelivery(t *testing.T) {
	got := NoDelivery()
	if got.State != DeliveryStateNone {
		t.Fatalf("NoDelivery().State = %q, want %q", got.State, DeliveryStateNone)
	}
	if got.Conflicts == nil || len(got.Conflicts) != 0 {
		t.Fatalf("NoDelivery().Conflicts = %v, want an empty, non-nil slice", got.Conflicts)
	}
	if got.InProgress() {
		t.Fatal("NoDelivery().InProgress() = true, want false")
	}
	// Callers marshal the delivery as it is, so the conflicts must
	// come out as an array, not null.
	encoded, err := json.Marshal(got)
	if err != nil {
		t.Fatalf("marshal NoDelivery: %v", err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(encoded, &decoded); err != nil {
		t.Fatalf("unmarshal NoDelivery: %v", err)
	}
	if conflicts, ok := decoded["conflicts"].([]any); !ok || len(conflicts) != 0 {
		t.Fatalf("NoDelivery JSON conflicts = %v, want []", decoded["conflicts"])
	}
}

func TestDeliveryWhole(t *testing.T) {
	tests := []struct {
		name string
		in   Delivery
		want Delivery
	}{
		{
			name: "zero value gains the none state and empty conflicts",
			in:   Delivery{},
			want: Delivery{State: DeliveryStateNone, Conflicts: []string{}},
		},
		{
			name: "a state without conflicts gains empty conflicts",
			in:   Delivery{State: DeliveryStateMerged, How: HowMerge, Into: "main"},
			want: Delivery{State: DeliveryStateMerged, How: HowMerge, Into: "main", Conflicts: []string{}},
		},
		{
			name: "conflicts without a state gain the none state",
			in:   Delivery{Conflicts: []string{"a.go"}},
			want: Delivery{State: DeliveryStateNone, Conflicts: []string{"a.go"}},
		},
		{
			name: "a whole delivery is left as it is",
			in: Delivery{
				State: DeliveryStateConflict, How: HowPR, Into: "main",
				Reason: DeliveryReasonConflict, Conflicts: []string{"a.go", "b.go"},
			},
			want: Delivery{
				State: DeliveryStateConflict, How: HowPR, Into: "main",
				Reason: DeliveryReasonConflict, Conflicts: []string{"a.go", "b.go"},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.in.Whole(); !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("Whole() = %+v, want %+v", got, tt.want)
			}
			// Whole is applied to stored deliveries on every read, so
			// applying it again must change nothing.
			if got := tt.in.Whole().Whole(); !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("Whole().Whole() = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestDeliveryInProgress(t *testing.T) {
	tests := []struct {
		state DeliveryState
		want  bool
	}{
		{DeliveryStateNone, false},
		{DeliveryStateQueued, true},
		{DeliveryStateMerging, true},
		{DeliveryStateResolving, true},
		{DeliveryStatePushing, true},
		// An open pull request waits for people, not for the merge
		// manager, so it is not in progress.
		{DeliveryStatePROpen, false},
		{DeliveryStateMerged, false},
		{DeliveryStateResolved, false},
		{DeliveryStateConflict, false},
		{DeliveryStateFailed, false},
		// A stored delivery that left the state out is not in progress.
		{"", false},
	}
	for _, tt := range tests {
		name := string(tt.state)
		if name == "" {
			name = "empty"
		}
		t.Run(name, func(t *testing.T) {
			if got := (Delivery{State: tt.state}).InProgress(); got != tt.want {
				t.Fatalf("Delivery{State: %q}.InProgress() = %v, want %v", tt.state, got, tt.want)
			}
		})
	}
}
