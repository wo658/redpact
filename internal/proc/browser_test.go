package proc

import (
	"slices"
	"testing"
)

func TestBrowserCommand(t *testing.T) {
	const link = "http://127.0.0.1:23357/?code=abc"
	tests := []struct {
		name    string
		browser Browser
		want    []string
	}{
		{"macOS", Browser{OS: "darwin"}, []string{"open", link}},
		{"macOS with a chosen browser", Browser{OS: "darwin", App: "Firefox"}, []string{"open", "-a", "Firefox", link}},
		{"Linux", Browser{OS: "linux"}, []string{"xdg-open", link}},
		// xdg-open takes no browser name.
		{"Linux ignores a chosen browser", Browser{OS: "linux", App: "Firefox"}, []string{"xdg-open", link}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.browser.command(link); !slices.Equal(got, tt.want) {
				t.Fatalf("command = %v, want %v", got, tt.want)
			}
		})
	}
}
