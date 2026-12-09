package setup

import (
	"context"
	"errors"
	"io/fs"
	"testing"
)

type fakeProjectWorktree struct{ root string }

func (w fakeProjectWorktree) Root(context.Context, string) (string, error) {
	if w.root == "" {
		return "", errors.New("not a git repository")
	}
	return w.root, nil
}

type fakeProjectFiles map[string][]byte

func (f fakeProjectFiles) ReadFile(path string) ([]byte, error) {
	data, ok := f[path]
	if !ok {
		return nil, fs.ErrNotExist
	}
	return data, nil
}

type fakeSkill struct{ got *ConnectorRequest }

func (s fakeSkill) Install(_ context.Context, req ConnectorRequest) (ConnectorResult, error) {
	*s.got = req
	return ConnectorResult{Path: "/repo/.claude/skills/redpact/SKILL.md", Action: ConnectorActionCreated}, nil
}

const projectSettingsPath = "/repo/.redpact/settings.json"

func TestConnect(t *testing.T) {
	tests := []struct {
		name      string
		files     fakeProjectFiles
		wantFound bool
	}{
		{name: "repository without settings", files: fakeProjectFiles{}},
		{name: "repository with settings", files: fakeProjectFiles{projectSettingsPath: []byte("{}")}, wantFound: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var skillReq ConnectorRequest
			s := ProjectService{Worktree: fakeProjectWorktree{root: "/repo"}, Files: tt.files, Skill: fakeSkill{got: &skillReq}}
			res, err := s.Connect(context.Background(), Request{Dir: "/repo/sub", SkillContent: []byte("skill")})
			if err != nil {
				t.Fatalf("Connect() error = %v", err)
			}
			if res.Root != "/repo" || res.SettingsPath != projectSettingsPath || res.SettingsFound != tt.wantFound {
				t.Errorf("result = %+v", res)
			}
			if skillReq.Scope != ScopeRepo || skillReq.Target != TargetClaude || skillReq.Dir != "/repo" || string(skillReq.Content) != "skill" {
				t.Errorf("skill request = %+v", skillReq)
			}
			if res.Skill.Action != ConnectorActionCreated {
				t.Errorf("skill result = %+v", res.Skill)
			}
		})
	}
}

func TestConnectOutsideGit(t *testing.T) {
	s := ProjectService{Worktree: fakeProjectWorktree{}, Files: fakeProjectFiles{}, Skill: fakeSkill{got: &ConnectorRequest{}}}
	_, err := s.Connect(context.Background(), Request{Dir: "/tmp/x", SkillContent: []byte("skill")})
	var perr *ProjectError
	if !errors.As(err, &perr) || perr.Code != ProjectNoWorktree {
		t.Fatalf("Connect() error = %v, want %s", err, ProjectNoWorktree)
	}
}
