package evidence

import (
	"reflect"
	"strings"
	"testing"

	"github.com/wo658/redpact/internal/domain/verdict"
)

func TestFailures(t *testing.T) {
	long := strings.Repeat("x", MaxMessage+10)
	tests := []struct {
		name       string
		all        []Case
		wantNames  []string
		wantCounts CaseCounts
	}{
		{name: "none", wantCounts: CaseCounts{}},
		{
			name: "keeps failed cases in order",
			all: []Case{
				{Name: "a", Status: CasePassed},
				{Name: "b", Status: CaseFailed},
				{Name: "c", Status: CaseSkipped},
				{Name: "d", Status: CaseFailed},
			},
			wantNames:  []string{"b", "d"},
			wantCounts: CaseCounts{Passed: 1, Failed: 2, Skipped: 1},
		},
		{
			name:       "clips long messages",
			all:        []Case{{Name: "a", Status: CaseFailed, Message: long}},
			wantNames:  []string{"a"},
			wantCounts: CaseCounts{Failed: 1},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, counts := Failures(tt.all)
			var names []string
			for _, c := range got {
				names = append(names, c.Name)
				if len(c.Message) > MaxMessage {
					t.Fatalf("message of %s is %d bytes, want at most %d", c.Name, len(c.Message), MaxMessage)
				}
			}
			if !reflect.DeepEqual(names, tt.wantNames) || counts != tt.wantCounts {
				t.Fatalf("failures = %v %+v, want %v %+v", names, counts, tt.wantNames, tt.wantCounts)
			}
		})
	}
}

func TestFailuresKeepsAtMostMaxCases(t *testing.T) {
	all := make([]Case, MaxCases+5)
	for i := range all {
		all[i] = Case{Name: "c", Status: CaseFailed}
	}
	got, counts := Failures(all)
	if len(got) != MaxCases || counts.Failed != MaxCases+5 {
		t.Fatalf("kept %d of %d failures, want %d of %d", len(got), counts.Failed, MaxCases, MaxCases+5)
	}
}

func TestMarkCases(t *testing.T) {
	here := []Case{
		{Suite: "s", Name: "a", Status: CaseFailed},
		{Suite: "s", Name: "b", Status: CaseFailed},
		{Suite: "t", Name: "a", Status: CaseFailed},
	}
	tests := []struct {
		name      string
		base      []Case
		want      []verdict.TestState
		wantNew   int
		wantOnBas int
	}{
		{
			name:    "base has no failures",
			base:    []Case{{Suite: "s", Name: "a", Status: CasePassed}},
			want:    []verdict.TestState{verdict.NewFailure, verdict.NewFailure, verdict.NewFailure},
			wantNew: 3,
		},
		{
			name: "matched by suite and name",
			base: []Case{
				{Suite: "s", Name: "a", Status: CaseFailed},
				{Suite: "t", Name: "b", Status: CaseFailed},
				{Suite: "s", Name: "b", Status: CaseSkipped},
			},
			want:      []verdict.TestState{verdict.BrokenOnBase, verdict.NewFailure, verdict.NewFailure},
			wantNew:   2,
			wantOnBas: 1,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, gotNew, gotBase := MarkCases(here, tt.base)
			var states []verdict.TestState
			for _, c := range got {
				states = append(states, c.State)
			}
			if !reflect.DeepEqual(states, tt.want) || gotNew != tt.wantNew || gotBase != tt.wantOnBas {
				t.Fatalf("marked %v, %d new, %d on base; want %v, %d, %d", states, gotNew, gotBase, tt.want, tt.wantNew, tt.wantOnBas)
			}
			if here[0].State != "" {
				t.Fatal("MarkCases changed its input")
			}
		})
	}
}

func TestLines(t *testing.T) {
	log := []byte("one\ntwo\nthree\nfour")
	tests := []struct {
		name string
		r    LineRange
		want string
	}{
		{name: "middle", r: LineRange{From: 2, To: 3}, want: "two\nthree\n"},
		{name: "one line", r: LineRange{From: 1, To: 1}, want: "one\n"},
		{name: "last line without newline", r: LineRange{From: 4, To: 4}, want: "four"},
		{name: "past the end is clipped", r: LineRange{From: 3, To: 99}, want: "three\nfour"},
		{name: "wholly past the end", r: LineRange{From: 9, To: 10}, want: ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := string(Lines(log, tt.r)); got != tt.want {
				t.Fatalf("Lines(%+v) = %q, want %q", tt.r, got, tt.want)
			}
		})
	}
}
