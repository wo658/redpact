package setup

import "testing"

func TestNewer(t *testing.T) {
	tests := []struct {
		latest, current string
		want            bool
	}{
		{"v0.2.0", "v0.1.0", true},
		{"v0.1.0", "v0.1.0", false},
		{"v0.1.0", "v0.2.0", false},
		{"v0.10.0", "v0.9.0", true},
		{"v1.0.0", "v0.99.9", true},
		{"v0.1.1", "v0.1.0", true},
		// A release beats its own prerelease, and prereleases count up.
		{"v0.2.0", "v0.2.0-rc.1", true},
		{"v0.2.0-rc.2", "v0.2.0-rc.1", true},
		{"v0.2.0-rc.10", "v0.2.0-rc.9", true},
		{"v0.2.0-rc.1", "v0.2.0", false},
		// Edge builds count up, across a stable release too.
		{"v0.2.0-edge.10", "v0.2.0-edge.9", true},
		{"v0.2.1-edge.1", "v0.2.0-edge.9", true},
		{"v0.2.0-edge.1", "v0.1.0", true},
		// Build metadata does not order versions.
		{"v0.2.0+abc", "v0.2.0", false},
		// A build that is not a release, such as an old main-<commit> edge
		// build, moves onto the newest release.
		{"v0.1.0", "main-71f30f9", true},
		// Nothing that is not a release is offered.
		{"main-71f30f9", "v0.1.0", false},
		{"", "v0.1.0", false},
	}
	for _, tt := range tests {
		t.Run(tt.latest+" over "+tt.current, func(t *testing.T) {
			if got := Newer(tt.latest, tt.current); got != tt.want {
				t.Fatalf("Newer(%q, %q) = %v, want %v", tt.latest, tt.current, got, tt.want)
			}
		})
	}
}
