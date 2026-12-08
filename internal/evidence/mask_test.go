package evidence

import (
	"strings"
	"testing"
)

func TestMaskerHidesValuesAcrossWrites(t *testing.T) {
	tests := []struct {
		name   string
		values []string
		writes []string
		want   string
	}{
		{"whole value in one write", []string{"hunter22"}, []string{"pw=hunter22\n"}, "pw=***\n"},
		{"value split over writes", []string{"hunter22"}, []string{"pw=hun", "ter", "22 ok\n"}, "pw=*** ok\n"},
		{"several values", []string{"alpha123", "beta4567"}, []string{"alpha123 beta4567\n"}, "*** ***\n"},
		{"longer value wins", []string{"abcd", "abcdefgh"}, []string{"abcdefgh abcd\n"}, "*** ***\n"},
		{"short values are not masked", []string{"dev"}, []string{"dev mode\n"}, "dev mode\n"},
		{"prefix that never completes", []string{"hunter22"}, []string{"pw=hunt", "er!\n"}, "pw=hunter!\n"},
		{"partial value at the end", []string{"hunter22"}, []string{"pw=hunter2"}, "pw=hunter2"},
		{"no values", nil, []string{"plain\n"}, "plain\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := NewMasker(tt.values)
			var got strings.Builder
			for _, w := range tt.writes {
				got.Write(m.Write([]byte(w)))
			}
			got.Write(m.Flush())
			if got.String() != tt.want {
				t.Errorf("got %q, want %q", got.String(), tt.want)
			}
		})
	}
}

func TestMaskerHoldsOnlyAPossiblePrefix(t *testing.T) {
	m := NewMasker([]string{"hunter22"})
	if got := string(m.Write([]byte("line one\n"))); got != "line one\n" {
		t.Errorf("output without a prefix was held back: got %q", got)
	}
	if got := string(m.Write([]byte("pw=hun"))); got != "pw=" {
		t.Errorf("got %q, want the text before the possible value", got)
	}
}

func TestValidName(t *testing.T) {
	tests := []struct {
		name string
		want bool
	}{
		{"DATABASE_URL", true},
		{"_x1", true},
		{"lower_ok", true},
		{"", false},
		{"1ABC", false},
		{"A-B", false},
		{"A B", false},
	}
	for _, tt := range tests {
		if got := ValidEnvName(tt.name); got != tt.want {
			t.Errorf("ValidName(%q) = %v, want %v", tt.name, got, tt.want)
		}
	}
}
