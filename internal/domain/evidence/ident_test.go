package evidence

import (
	"testing"
	"time"
)

func TestRun(t *testing.T) {
	tests := []struct {
		name   string
		at     time.Time
		random []byte
		want   string
	}{
		{name: "utc", at: time.Date(2026, 12, 1, 15, 30, 45, 999, time.UTC), random: []byte{0xa1, 0xb2, 0xc3}, want: "20261201-153045-a1b2c3"},
		{name: "converts to utc", at: time.Date(2026, 12, 2, 0, 30, 45, 0, time.FixedZone("KST", 9*3600)), random: []byte{0, 1, 2, 3}, want: "20261201-153045-000102"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := RunID(tt.at, tt.random); got != tt.want {
				t.Fatalf("RunID = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestValidRun(t *testing.T) {
	tests := []struct {
		id   string
		want bool
	}{
		{"20261201-153045-a1b2c3", true},
		{"20261201-153045-A1B2C3", false},
		{"20261201-153045-a1b2c", false},
		{"20261201-153045-a1b2c3x", false},
		{"../../etc/passwd", false},
		{"", false},
		{"2026120a-153045-a1b2c3", false},
		{"20261201_153045-a1b2c3", false},
	}
	for _, tt := range tests {
		if got := ValidRunID(tt.id); got != tt.want {
			t.Errorf("ValidRunID(%q) = %v, want %v", tt.id, got, tt.want)
		}
	}
}

func TestRepo(t *testing.T) {
	// Repositories use the same rule as checkouts, on the main worktree path.
	if got, want := RepoID("/repo"), "816fc349d3fa"; got != want {
		t.Fatalf("RepoID = %q, want %q", got, want)
	}
}

func TestCheckout(t *testing.T) {
	// The first 12 hex characters of sha256("/repo").
	if got, want := CheckoutID("/repo"), "816fc349d3fa"; got != want {
		t.Fatalf("CheckoutID = %q, want %q", got, want)
	}
	if CheckoutID("/repo") == CheckoutID("/repo2") {
		t.Fatal("CheckoutID must differ between paths")
	}
}

func TestValidCheckout(t *testing.T) {
	tests := []struct {
		id   string
		want bool
	}{
		{"816fc349d3fa", true},
		{"816fc349d3f", false},
		{"816FC349D3FA", false},
		{"../816fc349d", false},
	}
	for _, tt := range tests {
		if got := ValidCheckoutID(tt.id); got != tt.want {
			t.Errorf("ValidCheckoutID(%q) = %v, want %v", tt.id, got, tt.want)
		}
	}
}
