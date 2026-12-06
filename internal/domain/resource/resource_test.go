package resource

import "testing"

func TestNames(t *testing.T) {
	tests := []struct{ got, want string }{
		{Network("3f2a9c1e0b7d"), "redpact-3f2a9c1e0b7d"},
		{WorkspaceVolume("3f2a9c1e0b7d", "9c1e3f2a0b7d"), "redpact-3f2a9c1e0b7d-9c1e3f2a0b7d-ws"},
		{CacheVolume("3f2a9c1e0b7d", "0b7d9c1e3f2a", "/root/.gradle"), "redpact-3f2a9c1e0b7d-0b7d9c1e3f2a-cache-9a25cf3b"},
	}
	for _, tt := range tests {
		if tt.got != tt.want {
			t.Errorf("got %q, want %q", tt.got, tt.want)
		}
	}
}
