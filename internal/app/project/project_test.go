package project

import (
	"context"
	"errors"
	"io/fs"
	"testing"

	"github.com/wo658/redpact/internal/app/connector"
)

type fakeWorktree struct{ root string }

func (w fakeWorktree) Root(context.Context, string) (string, error) {
	if w.root == "" {
		return "", errors.New("not a git repository")
	}
	return w.root, nil
}

type fakeFiles map[string][]byte

func (f fakeFiles) ReadFile(path string) ([]byte, error) {
	data, ok := f[path]
	if !ok {
		return nil, fs.ErrNotExist
	}
	return data, nil
}

type fakeSkill struct{ got *connector.Request }

func (s fakeSkill) Install(_ context.Context, req connector.Request) (connector.Result, error) {
	*s.got = req
	return connector.Result{Path: "/repo/.claude/skills/redpact/SKILL.md", Action: connector.Created}, nil
}

const settingsPath = "/repo/.redpact/settings.json"

func TestConnect(t *testing.T) {
	tests := []struct {
		name      string
		files     fakeFiles
		wantFound bool
	}{
		{name: "repository without settings", files: fakeFiles{}},
		{name: "repository with settings", files: fakeFiles{settingsPath: []byte("{}")}, wantFound: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var skillReq connector.Request
			s := Service{Worktree: fakeWorktree{root: "/repo"}, Files: tt.files, Skill: fakeSkill{got: &skillReq}}
			res, err := s.Connect(context.Background(), Request{Dir: "/repo/sub", SkillContent: []byte("skill")})
			if err != nil {
				t.Fatalf("Connect() error = %v", err)
			}
			if res.Root != "/repo" || res.SettingsPath != settingsPath || res.SettingsFound != tt.wantFound {
				t.Errorf("result = %+v", res)
			}
			if skillReq.Scope != connector.Repo || skillReq.Target != connector.Claude || skillReq.Dir != "/repo" || string(skillReq.Content) != "skill" {
				t.Errorf("skill request = %+v", skillReq)
			}
			if res.Skill.Action != connector.Created {
				t.Errorf("skill result = %+v", res.Skill)
			}
		})
	}
}

func TestConnectOutsideGit(t *testing.T) {
	s := Service{Worktree: fakeWorktree{}, Files: fakeFiles{}, Skill: fakeSkill{got: &connector.Request{}}}
	_, err := s.Connect(context.Background(), Request{Dir: "/tmp/x", SkillContent: []byte("skill")})
	var perr *Error
	if !errors.As(err, &perr) || perr.Code != NoWorktree {
		t.Fatalf("Connect() error = %v, want %s", err, NoWorktree)
	}
}
