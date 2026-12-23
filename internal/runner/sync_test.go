package runner

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/wo658/redpact/internal/evidence"
)

type fakeWorkspaceGit struct {
	tree    string
	trees   map[string]bool
	files   []string
	changes []evidence.TreeChange
	ref     string
}

func (g *fakeWorkspaceGit) WorktreeTree(_ context.Context, _, ref string) (string, error) {
	g.ref = ref
	return g.tree, nil
}

func (g *fakeWorkspaceGit) TreeFiles(context.Context, string, string) ([]string, error) {
	return g.files, nil
}

func (g *fakeWorkspaceGit) DiffTrees(context.Context, string, string, string) ([]evidence.TreeChange, error) {
	return g.changes, nil
}

func (g *fakeWorkspaceGit) HasTree(_ context.Context, _, tree string) bool { return g.trees[tree] }

type fakeVolume struct {
	marker  string
	deleted []string
	copied  []string
	copyErr error
	log     []string
}

func (v *fakeVolume) Marker(context.Context) (string, error) { return v.marker, nil }

func (v *fakeVolume) Delete(_ context.Context, paths []string) error {
	v.deleted = paths
	v.log = append(v.log, "delete")
	return nil
}

func (v *fakeVolume) Copy(_ context.Context, _ string, paths []string) error {
	v.copied = paths
	v.log = append(v.log, "copy")
	return v.copyErr
}

func (v *fakeVolume) SetMarker(_ context.Context, tree string) error {
	v.marker = tree
	v.log = append(v.log, "marker "+tree)
	return nil
}

func TestSync(t *testing.T) {
	tests := []struct {
		name        string
		marker      string
		known       bool
		wantFull    bool
		wantCopied  []string
		wantDeleted []string
		wantLog     []string
	}{
		{
			name: "a new volume gets every file", marker: "",
			wantFull: true, wantCopied: []string{"a.kt", "b.kt", "local.properties"},
			wantLog: []string{"marker syncing", "copy", "marker t2"},
		},
		{
			name: "a known marker gets the diff", marker: "t1", known: true,
			wantCopied: []string{"a.kt", "local.properties"}, wantDeleted: []string{"gone.kt"},
			wantLog: []string{"marker syncing", "delete", "copy", "marker t2"},
		},
		{
			name: "a marker git no longer has gets every file", marker: "lost",
			wantFull: true, wantCopied: []string{"a.kt", "b.kt", "local.properties"},
			wantLog: []string{"marker syncing", "copy", "marker t2"},
		},
		{
			name: "an unchanged tree still copies what is included", marker: "t2", known: true,
			wantCopied: []string{"local.properties"},
			wantLog:    []string{"marker syncing", "copy", "marker t2"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			g := &fakeWorkspaceGit{tree: "t2", files: []string{"a.kt", "b.kt"}, trees: map[string]bool{}}
			if tt.known {
				g.trees[tt.marker] = true
			}
			if tt.marker == "t1" {
				g.changes = []evidence.TreeChange{{Status: evidence.ChangeModified, Path: "a.kt"}, {Status: evidence.ChangeDeleted, Path: "gone.kt"}}
			}
			v := &fakeVolume{marker: tt.marker}
			got, err := Sync(context.Background(), g, v, "/wt", "abc", []string{"local.properties"})
			if err != nil {
				t.Fatalf("Sync: %v", err)
			}
			if got.Full != tt.wantFull {
				t.Errorf("Full = %v, want %v", got.Full, tt.wantFull)
			}
			if !slices.Equal(v.copied, tt.wantCopied) {
				t.Errorf("copied %q, want %q", v.copied, tt.wantCopied)
			}
			if !slices.Equal(v.deleted, tt.wantDeleted) {
				t.Errorf("deleted %q, want %q", v.deleted, tt.wantDeleted)
			}
			if !slices.Equal(v.log, tt.wantLog) {
				t.Errorf("steps %q, want %q", v.log, tt.wantLog)
			}
			if v.marker != "t2" {
				t.Errorf("marker %q, want t2", v.marker)
			}
			if g.ref != "refs/redpact/synced/abc" {
				t.Errorf("ref %q, want refs/redpact/synced/abc", g.ref)
			}
		})
	}
}

func TestSyncInvalidatesMarkerWhenCopyFails(t *testing.T) {
	g := &fakeWorkspaceGit{tree: "t2", trees: map[string]bool{"t1": true}, changes: []evidence.TreeChange{{Status: evidence.ChangeModified, Path: "a.kt"}}}
	v := &fakeVolume{marker: "t1", copyErr: errors.New("tar failed")}
	if _, err := Sync(context.Background(), g, v, "/wt", "abc", nil); err == nil {
		t.Fatal("Sync: want an error")
	}
	if v.marker != syncInProgress {
		t.Fatalf("marker %q after a failed copy, want an incomplete sync", v.marker)
	}
}
