package proc

import (
	"slices"
	"testing"
)

func TestRevealCommand(t *testing.T) {
	tests := []struct {
		goos string
		want []string
	}{
		{"darwin", []string{"open", "--", "/wt/a b"}},
		{"linux", []string{"xdg-open", "/wt/a b"}},
		{"windows", []string{"explorer", "/wt/a b"}},
		{"plan9", nil},
	}
	for _, tt := range tests {
		t.Run(tt.goos, func(t *testing.T) {
			name, args, ok := revealCommand(tt.goos, "/wt/a b")
			if ok != (tt.want != nil) {
				t.Fatalf("ok = %v, want %v", ok, tt.want != nil)
			}
			if ok && !slices.Equal(append([]string{name}, args...), tt.want) {
				t.Fatalf("command = %s %v, want %v", name, args, tt.want)
			}
		})
	}
}
