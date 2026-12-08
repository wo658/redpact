package evidence

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestClip(t *testing.T) {
	tail := strings.Repeat("y", MaxText)
	tests := []struct {
		name string
		in   string
		want string
	}{
		{name: "empty", in: "", want: ""},
		{name: "short", in: "boom", want: "boom"},
		{name: "exactly the limit", in: tail, want: tail},
		{name: "one byte over", in: "x" + tail, want: "…truncated 1 bytes…\n" + tail},
		{name: "keeps the end", in: strings.Repeat("x", 100) + tail, want: "…truncated 100 bytes…\n" + tail},
		// A cut inside a rune moves forward to the next whole one.
		{name: "whole runes", in: "é" + strings.Repeat("y", MaxText-1), want: "…truncated 2 bytes…\n" + strings.Repeat("y", MaxText-1)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := Clip(tt.in)
			if got != tt.want {
				t.Fatalf("Clip = %d bytes starting %q, want %d bytes starting %q", len(got), head(got), len(tt.want), head(tt.want))
			}
			if !utf8.ValidString(got) {
				t.Fatal("Clip split a rune")
			}
		})
	}
}

func head(s string) string {
	if len(s) > 30 {
		return s[:30]
	}
	return s
}

func TestLimit(t *testing.T) {
	long := strings.Repeat("z", MaxText+10)
	in := Test{Name: "unit", Detail: long}
	got := Limit(in)
	if want := Clip(long); got.Detail != want {
		t.Errorf("detail is %d bytes, want %d", len(got.Detail), len(want))
	}
	if in.Detail != long {
		t.Error("Limit changed its input")
	}
}
