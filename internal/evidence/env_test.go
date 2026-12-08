package evidence

import (
	"reflect"
	"slices"
	"testing"
)

func TestFilter(t *testing.T) {
	env := []string{
		"PATH=/bin",
		"HOME=/home/me",
		"LANG=en_US.UTF-8",
		"LC_ALL=C",
		"GOPATH=/go",
		"GITHUB_TOKEN=ghp_secret",
		"AWS_SECRET_ACCESS_KEY=s",
		"DATABASE_URL=mysql://u:p@h/db",
		"MY_API_KEY=k",
		"EDITOR=vim",
		"broken",
		"=nameless",
	}
	tests := []struct {
		name        string
		passthrough []string
		want        []string
	}{
		{
			name: "allow list only",
			want: []string{"PATH=/bin", "HOME=/home/me", "LANG=en_US.UTF-8", "LC_ALL=C", "GOPATH=/go"},
		},
		{
			name:        "passthrough adds names",
			passthrough: []string{"EDITOR", "DATABASE_URL"},
			want:        []string{"PATH=/bin", "HOME=/home/me", "LANG=en_US.UTF-8", "LC_ALL=C", "GOPATH=/go", "DATABASE_URL=mysql://u:p@h/db", "EDITOR=vim"},
		},
		{
			name:        "passthrough lets a secret through",
			passthrough: []string{"MY_API_KEY"},
			want:        []string{"PATH=/bin", "HOME=/home/me", "LANG=en_US.UTF-8", "LC_ALL=C", "GOPATH=/go", "MY_API_KEY=k"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := FilterEnv(env, tt.passthrough); !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("Filter = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestFilterNeverReturnsNil(t *testing.T) {
	if got := FilterEnv(nil, nil); got == nil {
		t.Fatal("Filter(nil) = nil, want an empty list so commands do not inherit the caller's environment")
	}
}

func TestSecret(t *testing.T) {
	tests := []struct {
		name string
		want bool
	}{
		{"GITHUB_TOKEN", true},
		{"NPM_AUTH_TOKEN", true},
		{"AWS_SECRET_ACCESS_KEY", true},
		{"DB_PASSWORD", true},
		{"PGPASSWORD", true},
		{"SSH_PRIVATE_KEY", true},
		{"API_KEY", true},
		{"GOOGLE_APPLICATION_CREDENTIALS", true},
		{"PATH", false},
		{"KEYBOARD_LAYOUT", false},
		{"MONKEY", false},
		{"HOME", false},
	}
	for _, tt := range tests {
		if got := SecretEnv(tt.name); got != tt.want {
			t.Errorf("Secret(%q) = %v, want %v", tt.name, got, tt.want)
		}
	}
}

func TestApply(t *testing.T) {
	got := ApplyEnv([]string{"PATH=/bin", "MODE=old"}, map[string]string{"MODE": "test", "B": "2", "A": "1"})
	want := []string{"PATH=/bin", "MODE=test", "A=1", "B=2"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Apply = %v, want %v", got, want)
	}
}

func TestPick(t *testing.T) {
	env := []string{"PATH=/usr/bin", "HOME=/Users/me", "CI=true", "broken", "API_TOKEN=t"}
	got := PickEnv(env, []string{"CI", "API_TOKEN"})
	if want := []string{"CI=true", "API_TOKEN=t"}; !slices.Equal(got, want) {
		t.Fatalf("Pick = %q, want %q: a container gets only what the test names", got, want)
	}
	if got := PickEnv(nil, nil); got == nil {
		t.Fatal("Pick(nil) = nil, want empty: nil would inherit the whole environment")
	}
}
