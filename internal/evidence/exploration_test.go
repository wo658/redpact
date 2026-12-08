package evidence

import (
	"strings"
	"testing"
)

func TestPreview(t *testing.T) {
	long := strings.Repeat("a", PreviewLimit+1)
	for _, tc := range []struct {
		name string
		text string
		want string
	}{
		{"short text stays", "hello", "hello"},
		{"text at the limit stays", long[:PreviewLimit], long[:PreviewLimit]},
		{"longer text is cut", long, long[:PreviewLimit] + "\n[truncated]"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := Preview(tc.text); got != tc.want {
				t.Fatalf("Preview = %d bytes, want %d", len(got), len(tc.want))
			}
		})
	}
}
