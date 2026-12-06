package history

import (
	"slices"
	"strings"
	"testing"
)

func TestValidSHA(t *testing.T) {
	tests := []struct {
		sha  string
		want bool
	}{
		{"0123456789abcdef0123456789abcdef01234567", true},
		{"0123456789ABCDEF0123456789abcdef01234567", false},
		{"0123456789abcdef", false},
		{"0123456789abcdef0123456789abcdef012345678", false},
		{"0123456789abcdef0123456789abcdef0123456g", false},
		{"HEAD", false},
		{"--output=x", false},
		{"", false},
	}
	for _, tt := range tests {
		if got := ValidSHA(tt.sha); got != tt.want {
			t.Errorf("ValidSHA(%q) = %v, want %v", tt.sha, got, tt.want)
		}
	}
}

func TestValidPath(t *testing.T) {
	tests := []struct {
		path string
		want bool
	}{
		{"a.txt", true},
		{"dir/sub/a.go", true},
		{".github/workflows/ci.yml", true},
		{"a..b", true},
		{"-rf", true},
		{"", false},
		{"/etc/passwd", false},
		{"../a", false},
		{"a/../../b", false},
		{"a/..", false},
		{"..", false},
		{"./a", false},
		{"a//b", false},
		{"a/", false},
		{`a\b`, false},
		{"a\x00b", false},
	}
	for _, tt := range tests {
		if got := ValidPath(tt.path); got != tt.want {
			t.Errorf("ValidPath(%q) = %v, want %v", tt.path, got, tt.want)
		}
	}
}

func TestBase(t *testing.T) {
	tests := []struct {
		name  string
		facts BaseFacts
		want  string
	}{
		{"origin head with a local branch", BaseFacts{OriginHead: "develop", Local: []string{"develop", "main"}, Current: "x"}, "develop"},
		{"origin head without a local branch", BaseFacts{OriginHead: "trunk", Local: []string{"main"}, Current: "x"}, "origin/trunk"},
		{"main", BaseFacts{Local: []string{"master", "main", "x"}, Current: "x"}, "main"},
		{"master", BaseFacts{Local: []string{"master", "x"}, Current: "x"}, "master"},
		{"current branch", BaseFacts{Local: []string{"trunk"}, Current: "trunk"}, "trunk"},
		{"nothing", BaseFacts{}, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Base(tt.facts); got != tt.want {
				t.Fatalf("Base = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestLines(t *testing.T) {
	big := strings.Repeat("a", MaxFileBytes+1)
	tests := []struct {
		name string
		data []byte
		want []string
	}{
		{"empty file", []byte{}, []string{}},
		{"trailing newline", []byte("a\nb\n"), []string{"a", "b"}},
		{"no trailing newline", []byte("a\nb"), []string{"a", "b"}},
		{"blank lines kept", []byte("a\n\nb\n"), []string{"a", "", "b"}},
		{"binary", []byte("a\x00b\n"), nil},
		{"too large", []byte(big), nil},
		{"exactly the limit", []byte(strings.Repeat("a", MaxFileBytes)), []string{strings.Repeat("a", MaxFileBytes)}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := Lines(tt.data)
			if (got == nil) != (tt.want == nil) || !slices.Equal(got, tt.want) {
				t.Fatalf("Lines = %q (nil %v), want %q (nil %v)", got, got == nil, tt.want, tt.want == nil)
			}
		})
	}
}

func TestChangeStatus(t *testing.T) {
	tests := []struct {
		letter byte
		want   Status
		ok     bool
	}{
		{'A', Added, true},
		{'M', Modified, true},
		{'T', Modified, true},
		{'D', Deleted, true},
		{'X', "", false},
	}
	for _, tt := range tests {
		got, ok := ChangeStatus(tt.letter)
		if got != tt.want || ok != tt.ok {
			t.Errorf("ChangeStatus(%q) = %q, %v; want %q, %v", tt.letter, got, ok, tt.want, tt.ok)
		}
	}
}
