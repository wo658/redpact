package setup

import (
	"context"
	"errors"
	"io/fs"
	"testing"
)

func TestStatus(t *testing.T) {
	const userPath = "/home/me/.claude/skills/redpact/SKILL.md"
	const repoPath = "/repo/.claude/skills/redpact/SKILL.md"
	tests := []struct {
		name      string
		req       ConnectorRequest
		worktree  error
		existing  map[string]string
		wantPath  string
		wantState ConnectorState
		wantCode  ConnectorCode
	}{
		{name: "nothing there", req: ConnectorRequest{Target: TargetClaude, Scope: ScopeUser}, wantPath: userPath, wantState: ConnectorStateNotInstalled},
		{name: "a skill is there", req: ConnectorRequest{Target: TargetClaude, Scope: ScopeUser}, existing: map[string]string{userPath: "Run `redpact guide`.\n"}, wantPath: userPath, wantState: ConnectorStateInstalled},
		// Redpact no longer writes the file, so whatever is there is the
		// person's, edited or not.
		{name: "an edited skill counts", req: ConnectorRequest{Target: TargetClaude, Scope: ScopeRepo}, existing: map[string]string{repoPath: "mine\n"}, wantPath: repoPath, wantState: ConnectorStateInstalled},
		{name: "codex", req: ConnectorRequest{Target: TargetCodex, Scope: ScopeRepo}, wantPath: "/repo/.agents/skills/redpact/SKILL.md", wantState: ConnectorStateNotInstalled},
		{name: "repo outside a worktree", req: ConnectorRequest{Target: TargetClaude, Scope: ScopeRepo}, worktree: errors.New("gone"), wantCode: ConnectorNoWorktree},
		{name: "unknown target", req: ConnectorRequest{Target: "unknown", Scope: ScopeUser}, wantCode: ConnectorNotSupported},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			files := fakeConnectorFiles{}
			for path, data := range tt.existing {
				files[path] = []byte(data)
			}
			req := tt.req
			req.Dir, req.Home = "/repo", "/home/me"
			s := ConnectorService{Worktree: fakeConnectorWorktree{root: "/repo", err: tt.worktree}, Files: files}
			got, err := s.Status(context.Background(), req)
			if tt.wantCode != "" {
				var cerr *ConnectorError
				if !errors.As(err, &cerr) || cerr.Code != tt.wantCode {
					t.Fatalf("err = %v, want code %s", err, tt.wantCode)
				}
				return
			}
			if err != nil {
				t.Fatalf("err = %v", err)
			}
			if got.Path != tt.wantPath || got.State != tt.wantState {
				t.Fatalf("status = %+v, want path %q and state %s", got, tt.wantPath, tt.wantState)
			}
		})
	}
}

func TestInstallCommand(t *testing.T) {
	tests := []struct {
		target Target
		scope  Scope
		want   string
	}{
		{TargetClaude, ScopeUser, "npx skills add wo658/redpact --skill redpact -a claude-code -g"},
		{TargetClaude, ScopeRepo, "npx skills add wo658/redpact --skill redpact -a claude-code"},
		{TargetCodex, ScopeUser, "npx skills add wo658/redpact --skill redpact -a codex -g"},
		{TargetCodex, ScopeRepo, "npx skills add wo658/redpact --skill redpact -a codex"},
		{"unknown", ScopeUser, ""},
	}
	for _, tt := range tests {
		t.Run(string(tt.target)+"/"+string(tt.scope), func(t *testing.T) {
			if got := InstallCommand(tt.target, tt.scope); got != tt.want {
				t.Fatalf("InstallCommand() = %q, want %q", got, tt.want)
			}
		})
	}
}

type fakeConnectorWorktree struct {
	root string
	err  error
}

func (w fakeConnectorWorktree) Root(context.Context, string) (string, error) { return w.root, w.err }

type fakeConnectorFiles map[string][]byte

func (f fakeConnectorFiles) ReadFile(path string) ([]byte, error) {
	data, ok := f[path]
	if !ok {
		return nil, fs.ErrNotExist
	}
	return data, nil
}
