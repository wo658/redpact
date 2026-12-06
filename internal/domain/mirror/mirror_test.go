package mirror

import (
	"errors"
	"slices"
	"testing"
)

func TestDiff(t *testing.T) {
	tests := []struct {
		name       string
		changes    []Change
		include    []string
		wantDelete []string
		wantCopy   []string
	}{
		{
			name:     "nothing changed copies only what is included",
			include:  []string{"local.properties"},
			wantCopy: []string{"local.properties"},
		},
		{
			name:     "added and modified files are copied",
			changes:  []Change{{Added, "src/b.kt"}, {Modified, "src/a.kt"}},
			wantCopy: []string{"src/a.kt", "src/b.kt"},
		},
		{
			name:       "deleted files are deleted, not copied",
			changes:    []Change{{Deleted, "old.kt"}, {Modified, "a.kt"}},
			wantDelete: []string{"old.kt"},
			wantCopy:   []string{"a.kt"},
		},
		{
			name:       "a rename arrives as a delete and an add",
			changes:    []Change{{Deleted, "Foo.kt"}, {Added, "foo.kt"}},
			wantDelete: []string{"Foo.kt"},
			wantCopy:   []string{"foo.kt"},
		},
		{
			name:       "a type change is deleted before it is copied",
			changes:    []Change{{TypeChanged, "link"}},
			wantDelete: []string{"link"},
			wantCopy:   []string{"link"},
		},
		{
			name:     "an included path that also changed is copied once",
			changes:  []Change{{Modified, "gradle.properties"}},
			include:  []string{"gradle.properties"},
			wantCopy: []string{"gradle.properties"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Diff(tt.changes, tt.include)
			if err != nil {
				t.Fatalf("Diff: %v", err)
			}
			if got.Full {
				t.Error("Full = true, want false")
			}
			if !slices.Equal(got.Delete, tt.wantDelete) {
				t.Errorf("Delete = %q, want %q", got.Delete, tt.wantDelete)
			}
			if !slices.Equal(got.Copy, tt.wantCopy) {
				t.Errorf("Copy = %q, want %q", got.Copy, tt.wantCopy)
			}
		})
	}
}

func TestDiffRejects(t *testing.T) {
	tests := []struct {
		name    string
		changes []Change
		include []string
	}{
		{"unknown status", []Change{{Status('U'), "a"}}, nil},
		{"absolute path", []Change{{Added, "/etc/passwd"}}, nil},
		{"path out of the tree", []Change{{Added, "../x"}}, nil},
		{"empty path", []Change{{Added, ""}}, nil},
		{"the marker itself", []Change{{Added, Marker}}, nil},
		{"included path out of the tree", nil, []string{"../secret"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := Diff(tt.changes, tt.include); !errors.Is(err, ErrPath) {
				t.Fatalf("Diff error = %v, want ErrPath", err)
			}
		})
	}
}

func TestFull(t *testing.T) {
	got, err := Full([]string{"b.kt", "a.kt", "a.kt"}, []string{"local.properties"})
	if err != nil {
		t.Fatalf("Full: %v", err)
	}
	if !got.Full {
		t.Error("Full = false, want true")
	}
	if len(got.Delete) != 0 {
		t.Errorf("Delete = %q, want none: a full copy keeps build output", got.Delete)
	}
	if want := []string{"a.kt", "b.kt", "local.properties"}; !slices.Equal(got.Copy, want) {
		t.Errorf("Copy = %q, want %q", got.Copy, want)
	}
	if _, err := Full([]string{"../x"}, nil); !errors.Is(err, ErrPath) {
		t.Errorf("Full with a path out of the tree: error = %v, want ErrPath", err)
	}
}
