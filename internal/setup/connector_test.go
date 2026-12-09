package setup

import (
	"context"
	"errors"
	"io/fs"
	"testing"
)

const content = "---\nname: redpact\n---\n" + Marker + " more words -->\n\nRun `redpact guide`.\n"

func TestConnectorInstall(t *testing.T) {
	const userPath = "/home/me/.claude/skills/redpact/SKILL.md"
	const repoPath = "/repo/.claude/skills/redpact/SKILL.md"
	tests := []struct {
		name       string
		req        ConnectorRequest
		worktree   error
		existing   map[string]string
		wantPath   string
		wantAction ConnectorAction
		wantCode   ConnectorCode
		wantErr    bool
		wantFile   string // content left at wantPath, or at the existing file on error
	}{
		{
			name:       "user scope creates the file",
			req:        ConnectorRequest{Target: TargetClaude, Scope: ScopeUser},
			wantPath:   userPath,
			wantAction: ConnectorActionCreated,
			wantFile:   content,
		},
		{
			name:       "repo scope writes under the worktree root",
			req:        ConnectorRequest{Target: TargetClaude, Scope: ScopeRepo},
			wantPath:   repoPath,
			wantAction: ConnectorActionCreated,
			wantFile:   content,
		},
		{
			name:       "replaces a file Redpact wrote",
			req:        ConnectorRequest{Target: TargetClaude, Scope: ScopeUser},
			existing:   map[string]string{userPath: "old\n" + Marker + " -->\n"},
			wantPath:   userPath,
			wantAction: ConnectorActionUpdated,
			wantFile:   content,
		},
		{
			name:       "leaves an identical file alone",
			req:        ConnectorRequest{Target: TargetClaude, Scope: ScopeUser},
			existing:   map[string]string{userPath: content},
			wantPath:   userPath,
			wantAction: ConnectorActionUnchanged,
			wantFile:   content,
		},
		{
			name:     "refuses to replace someone else's file",
			req:      ConnectorRequest{Target: TargetClaude, Scope: ScopeUser},
			existing: map[string]string{userPath: "my own skill\n"},
			wantPath: userPath,
			wantCode: Conflict,
			wantFile: "my own skill\n",
		},
		{
			name:     "repo scope outside a worktree",
			req:      ConnectorRequest{Target: TargetClaude, Scope: ScopeRepo},
			worktree: errors.New("not a git repository"),
			wantCode: ConnectorNoWorktree,
		},
		{
			name:       "codex user skill",
			req:        ConnectorRequest{Target: TargetCodex, Scope: ScopeUser},
			wantPath:   "/home/me/.agents/skills/redpact/SKILL.md",
			wantAction: ConnectorActionCreated,
			wantFile:   content,
		},
		{
			name:    "content without the marker",
			req:     ConnectorRequest{Target: TargetClaude, Scope: ScopeUser, Content: []byte("no marker\n")},
			wantErr: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			files := fakeConnectorFiles{}
			for path, data := range tt.existing {
				files[path] = []byte(data)
			}
			req := tt.req
			req.Dir = "/repo/sub"
			req.Home = "/home/me"
			if req.Content == nil {
				req.Content = []byte(content)
			}
			s := ConnectorService{Worktree: fakeConnectorWorktree{root: "/repo", err: tt.worktree}, Files: files}
			got, err := s.Install(context.Background(), req)

			var cerr *ConnectorError
			switch {
			case tt.wantCode != "":
				if !errors.As(err, &cerr) || cerr.Code != tt.wantCode {
					t.Fatalf("err = %v, want code %s", err, tt.wantCode)
				}
			case tt.wantErr:
				if err == nil {
					t.Fatal("err = nil, want an error")
				}
			case err != nil:
				t.Fatalf("err = %v", err)
			default:
				if got.Path != tt.wantPath || got.Action != tt.wantAction {
					t.Fatalf("result = %+v, want path %s and action %s", got, tt.wantPath, tt.wantAction)
				}
			}
			if tt.wantFile != "" && string(files[tt.wantPath]) != tt.wantFile {
				t.Fatalf("file = %q, want %q", files[tt.wantPath], tt.wantFile)
			}
			if tt.wantFile == "" && len(files) != len(tt.existing) {
				t.Fatalf("files = %v, want nothing written", files)
			}
		})
	}
}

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
		{name: "same file", req: ConnectorRequest{Target: TargetClaude, Scope: ScopeUser}, existing: map[string]string{userPath: content}, wantPath: userPath, wantState: ConnectorStateInstalled},
		{name: "older file Redpact wrote", req: ConnectorRequest{Target: TargetClaude, Scope: ScopeRepo}, existing: map[string]string{repoPath: "old\n" + Marker + " -->\n"}, wantPath: repoPath, wantState: ConnectorStateUpdateAvailable},
		{name: "someone else's file", req: ConnectorRequest{Target: TargetClaude, Scope: ScopeRepo}, existing: map[string]string{repoPath: "mine\n"}, wantPath: repoPath, wantState: ConnectorStateConflict},
		{name: "codex", req: ConnectorRequest{Target: TargetCodex, Scope: ScopeRepo}, wantPath: "/repo/.agents/skills/redpact/SKILL.md", wantState: ConnectorStateNotInstalled},
		{name: "repo outside a worktree", req: ConnectorRequest{Target: TargetClaude, Scope: ScopeRepo}, worktree: errors.New("gone"), wantCode: ConnectorNoWorktree},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			files := fakeConnectorFiles{}
			for path, data := range tt.existing {
				files[path] = []byte(data)
			}
			req := tt.req
			req.Dir, req.Home, req.Content = "/repo", "/home/me", []byte(content)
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
			if len(files) != len(tt.existing) {
				t.Fatalf("files = %v, want nothing written", files)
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

func (f fakeConnectorFiles) WriteFile(path string, data []byte) error {
	f[path] = append([]byte(nil), data...)
	return nil
}
