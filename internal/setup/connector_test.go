package setup

import (
	"context"
	"errors"
	"io/fs"
	"testing"
)

func TestStatus(t *testing.T) {
	const (
		userSettings = "/home/me/.claude/settings.json"
		repoSettings = "/repo/.claude/settings.json"
		userCodex    = "/home/me/.codex/config.toml"
		repoCodex    = "/repo/.codex/config.toml"
		userSkill    = "/home/me/.claude/skills/redpact/SKILL.md"
		repoSkill    = "/repo/.claude/skills/redpact/SKILL.md"
		codexSkill   = "/repo/.agents/skills/redpact/SKILL.md"
	)
	enabled := `{"enabledPlugins": {"redpact@redpact": true}}`
	tests := []struct {
		name      string
		req       ConnectorRequest
		worktree  error
		existing  map[string]string
		wantPath  string
		wantState ConnectorState
		wantCode  ConnectorCode
	}{
		{name: "nothing there", req: ConnectorRequest{Target: TargetClaude, Scope: ScopeUser}, wantPath: userSettings, wantState: ConnectorStateNotInstalled},
		{name: "the plugin is on for the user", req: ConnectorRequest{Target: TargetClaude, Scope: ScopeUser}, existing: map[string]string{userSettings: enabled}, wantPath: userSettings, wantState: ConnectorStateInstalled},
		{name: "the plugin is on for the repository", req: ConnectorRequest{Target: TargetClaude, Scope: ScopeRepo}, existing: map[string]string{repoSettings: enabled}, wantPath: repoSettings, wantState: ConnectorStateInstalled},
		{name: "the plugin is turned off", req: ConnectorRequest{Target: TargetClaude, Scope: ScopeRepo}, existing: map[string]string{repoSettings: `{"enabledPlugins": {"redpact@redpact": false}}`}, wantPath: repoSettings, wantState: ConnectorStateNotInstalled},
		{name: "settings that cannot be read hold no plugin", req: ConnectorRequest{Target: TargetClaude, Scope: ScopeRepo}, existing: map[string]string{repoSettings: `{`}, wantPath: repoSettings, wantState: ConnectorStateNotInstalled},
		// A skill copied in by hand or by the skills CLI still counts, and
		// whatever it holds is the person's.
		{name: "a skill file counts", req: ConnectorRequest{Target: TargetClaude, Scope: ScopeUser}, existing: map[string]string{userSkill: "mine\n"}, wantPath: userSkill, wantState: ConnectorStateInstalled},
		{name: "a repository skill file counts", req: ConnectorRequest{Target: TargetClaude, Scope: ScopeRepo}, existing: map[string]string{repoSkill: "mine\n"}, wantPath: repoSkill, wantState: ConnectorStateInstalled},
		{name: "codex plugin for the user", req: ConnectorRequest{Target: TargetCodex, Scope: ScopeUser}, existing: map[string]string{userCodex: "[plugins.\"redpact@redpact\"]\nenabled = true\n"}, wantPath: userCodex, wantState: ConnectorStateInstalled},
		{name: "codex plugin turned off", req: ConnectorRequest{Target: TargetCodex, Scope: ScopeUser}, existing: map[string]string{userCodex: "[plugins.\"redpact@redpact\"]\nenabled = false\n"}, wantPath: userCodex, wantState: ConnectorStateNotInstalled},
		{name: "codex plugin for the repository", req: ConnectorRequest{Target: TargetCodex, Scope: ScopeRepo}, existing: map[string]string{repoCodex: "[plugins.\"redpact@redpact\"]\n"}, wantPath: repoCodex, wantState: ConnectorStateInstalled},
		{name: "codex skill file in the repository", req: ConnectorRequest{Target: TargetCodex, Scope: ScopeRepo}, existing: map[string]string{codexSkill: "x"}, wantPath: codexSkill, wantState: ConnectorStateInstalled},
		{name: "codex in a repository without it", req: ConnectorRequest{Target: TargetCodex, Scope: ScopeRepo}, wantPath: codexSkill, wantState: ConnectorStateNotInstalled},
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
		{TargetClaude, ScopeUser, "claude plugin install redpact --marketplace wo658/redpact --scope user"},
		{TargetClaude, ScopeRepo, "claude plugin install redpact --marketplace wo658/redpact --scope project"},
		{TargetCodex, ScopeUser, "codex plugin marketplace add wo658/redpact && codex plugin add redpact@redpact"},
		// Codex installs plugins for the user only, so a repository gets
		// the skill file.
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
