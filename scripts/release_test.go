package scripts_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// repo is a throwaway git repository the release scripts run in.
type repo struct {
	t   *testing.T
	dir string
}

func newRepo(t *testing.T) *repo {
	t.Helper()
	r := &repo{t: t, dir: t.TempDir()}
	r.git("init", "-q", "-b", "main")
	return r
}

func (r *repo) git(args ...string) string {
	r.t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = r.dir
	cmd.Env = append(os.Environ(),
		"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.com",
		"GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.com",
		"GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null",
	)
	out, err := cmd.CombinedOutput()
	if err != nil {
		r.t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func (r *repo) commit(message string) {
	r.t.Helper()
	r.git("commit", "-q", "--allow-empty", "-m", message)
}

// run runs a script from this folder inside the repository.
func (r *repo) run(script string, args ...string) (string, error) {
	r.t.Helper()
	path, err := filepath.Abs(script)
	if err != nil {
		r.t.Fatal(err)
	}
	cmd := exec.Command("sh", append([]string{path}, args...)...)
	cmd.Dir = r.dir
	out, err := cmd.CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

func TestNextVersion(t *testing.T) {
	tests := []struct {
		name    string
		tag     string // the last release, if any
		commits []string
		want    string // empty: nothing to release
	}{
		{name: "first release", commits: []string{"feat: start"}, want: "v0.1.0"},
		{name: "first release from any commit", commits: []string{"Initial public release"}, want: "v0.1.0"},
		{name: "nothing since the tag", tag: "v0.1.0", want: ""},
		{name: "only chores", tag: "v0.1.0", commits: []string{"docs: fix a typo", "ci: cache npm", "chore: bump tools"}, want: ""},
		{name: "fix is a patch", tag: "v0.1.0", commits: []string{"fix: keep logs"}, want: "v0.1.1"},
		{name: "perf is a patch", tag: "v0.1.3", commits: []string{"perf(runner): copy less"}, want: "v0.1.4"},
		{name: "feat is a minor", tag: "v0.1.3", commits: []string{"fix: a", "feat(cli): add status"}, want: "v0.2.0"},
		{name: "breaking before 1.0 is a minor", tag: "v0.4.2", commits: []string{"feat!: drop the old settings"}, want: "v0.5.0"},
		{name: "breaking footer before 1.0 is a minor", tag: "v0.4.2", commits: []string{"fix: rename\n\nBREAKING CHANGE: the flag is gone"}, want: "v0.5.0"},
		{name: "breaking after 1.0 is a major", tag: "v1.4.2", commits: []string{"refactor(api)!: new routes"}, want: "v2.0.0"},
		{name: "feat after 1.0 is a minor", tag: "v1.4.2", commits: []string{"feat: x"}, want: "v1.5.0"},
		{name: "prerelease tags are not a base", tag: "v0.2.0-rc.1", commits: []string{"fix: y"}, want: "v0.2.0"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRepo(t)
			r.commit("feat: base")
			if tt.tag == "v0.2.0-rc.1" {
				r.git("tag", "v0.1.0")
				r.commit("feat: next")
			}
			if tt.tag != "" {
				r.git("tag", tt.tag)
			}
			if tt.tag == "" {
				// The base commit counts as the only history.
				r.git("commit", "-q", "--amend", "--allow-empty", "-m", tt.commits[0])
				tt.commits = tt.commits[1:]
			}
			for _, c := range tt.commits {
				r.commit(c)
			}
			got, err := r.run("next-version.sh")
			if err != nil {
				t.Fatalf("next-version.sh: %v\n%s", err, got)
			}
			if got != tt.want {
				t.Errorf("next version = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestEdgeVersion(t *testing.T) {
	r := newRepo(t)
	r.commit("feat: start")
	steps := []struct {
		name   string
		commit string
		tag    string
		want   string // empty: nothing to publish
	}{
		{name: "before the first release", want: "v0.1.0-edge.1"},
		{name: "nothing since the release", tag: "v0.1.0", want: ""},
		{name: "only a chore", commit: "chore: bump tools", want: ""},
		{name: "a fix", commit: "fix: a", want: "v0.1.1-edge.2"},
		{name: "a chore still counts up", commit: "docs: b", want: "v0.1.1-edge.3"},
		{name: "a feature raises the version", commit: "feat: c", want: "v0.2.0-edge.4"},
		{name: "after the next release", tag: "v0.2.0", want: ""},
		{name: "the count starts over", commit: "fix: d", want: "v0.2.1-edge.1"},
	}
	for _, s := range steps {
		if s.commit != "" {
			r.commit(s.commit)
		}
		if s.tag != "" {
			r.git("tag", s.tag)
		}
		// The rolling tag is no release and must not change the number.
		r.git("tag", "-f", "edge")
		got, err := r.run("edge-version.sh")
		if err != nil {
			t.Fatalf("%s: edge-version.sh: %v\n%s", s.name, err, got)
		}
		if got != s.want {
			t.Errorf("%s: edge version = %q, want %q", s.name, got, s.want)
		}
	}
}

func TestCheckCommits(t *testing.T) {
	tests := []struct {
		name    string
		message string
		ok      bool
	}{
		{name: "feat", message: "feat: add status", ok: true},
		{name: "scope", message: "fix(runner): keep logs", ok: true},
		{name: "breaking", message: "refactor(api)!: new routes", ok: true},
		{name: "every type", message: "build: pin Go", ok: true},
		{name: "merge commit", message: "Merge branch 'release-pipeline'", ok: true},
		{name: "revert", message: "Revert \"feat: add status\"", ok: true},
		{name: "plain sentence", message: "Prepare GitHub releases", ok: false},
		{name: "unknown type", message: "feature: add status", ok: false},
		{name: "no space", message: "fix:keep logs", ok: false},
		{name: "empty description", message: "fix: ", ok: false},
		{name: "capital type", message: "Fix: keep logs", ok: false},
		{name: "bad scope", message: "fix(Run Ner): keep logs", ok: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRepo(t)
			r.commit("Initial commit")
			base := r.git("rev-parse", "HEAD")
			r.commit(tt.message)
			out, err := r.run("check-commits.sh", base+"..HEAD")
			if (err == nil) != tt.ok {
				t.Errorf("check-commits.sh on %q: err %v, want ok=%v\n%s", tt.message, err, tt.ok, out)
			}
		})
	}

	t.Run("a message file", func(t *testing.T) {
		r := newRepo(t)
		file := filepath.Join(r.dir, "MSG")
		for message, ok := range map[string]bool{
			"fix: keep logs\n\n# Please enter the commit message\n": true,
			"Keep logs\n": false,
		} {
			if err := os.WriteFile(file, []byte(message), 0o644); err != nil {
				t.Fatal(err)
			}
			out, err := r.run("check-commits.sh", "--file", file)
			if (err == nil) != ok {
				t.Errorf("--file %q: err %v, want ok=%v\n%s", message, err, ok, out)
			}
		}
	})
}
