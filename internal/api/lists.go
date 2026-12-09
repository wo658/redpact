package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"path/filepath"
	"time"

	"github.com/wo658/redpact/internal/setup"
)

// Lists drafts, checks, keeps and saves projects' service lists in the
// data folder; setup.Lists is one.
type Lists interface {
	Scan(ctx context.Context, dirs []string) (setup.ProjectScanResult, error)
	Check(ctx context.Context, content []byte) (setup.ProjectCheckResult, error)
	Apply(ctx context.Context, content []byte, replace bool) (setup.WriteResult, error)
	Save(ctx context.Context, name, dir string, replace bool) (setup.WriteResult, error)
}

// ProjectOutput is the answer to drafting, checking, keeping or saving a
// project's service list, or to keeping its diagram. The runtime sends it
// and `redpact project` prints it as it is
// (schema/project-output.schema.json).
type ProjectOutput struct {
	OK         bool               `json:"ok"`
	Project    string             `json:"project,omitempty"`
	Repos      []ProjectRepo      `json:"repos,omitempty"`
	Candidates []ProjectCandidate `json:"candidates,omitempty"`
	Draft      json.RawMessage    `json:"draft,omitempty"`
	State      string             `json:"state,omitempty"`
	Services   []ProjectService   `json:"services,omitempty"`
	Tests      []ProjectTest      `json:"tests,omitempty"`
	// Started is always false: a check starts nothing, runs do.
	Started *bool  `json:"started,omitempty"`
	Path    string `json:"path,omitempty"`
	Action  string `json:"action,omitempty"`
	// UpdatedAt, Bytes and Link describe a diagram just kept.
	UpdatedAt *time.Time `json:"updatedAt,omitempty"`
	Bytes     int        `json:"bytes,omitempty"`
	Link      string     `json:"link,omitempty"`
	Warnings  []string   `json:"warnings,omitempty"`
	Error     *Problem   `json:"error,omitempty"`
	Next      string     `json:"next,omitempty"`
}

// Passed says nothing failed: anything but a check that found problems.
func (o ProjectOutput) Passed() bool {
	return o.Error == nil && (o.State == "" || o.State == string(setup.ListPassed))
}

// ProjectRepo is a repository a scan read or a check looked at.
type ProjectRepo struct {
	Name     string   `json:"name"`
	Root     string   `json:"root,omitempty"`
	Location string   `json:"location,omitempty"`
	Compose  []string `json:"compose,omitempty"`
	Problems []string `json:"problems,omitempty"`
}

// ProjectCandidate is a service a Compose file defines.
type ProjectCandidate struct {
	Name    string `json:"name"`
	From    string `json:"from"`
	Image   string `json:"image,omitempty"`
	Problem string `json:"problem,omitempty"`
}

// ProjectService is a checked service of a list.
type ProjectService struct {
	Name     string   `json:"name"`
	Kind     string   `json:"kind"`
	Repo     string   `json:"repo,omitempty"`
	Detail   string   `json:"detail"`
	Problems []string `json:"problems"`
}

// ProjectTest is a member test and the services it would get.
type ProjectTest struct {
	Repo     string   `json:"repo"`
	Test     string   `json:"test"`
	Services []string `json:"services"`
	Problem  string   `json:"problem,omitempty"`
}

// ProjectScanRequest asks for a draft list from the Compose files of the
// repositories holding Dirs, as `redpact project scan` does.
type ProjectScanRequest struct {
	Dirs []string `json:"dirs"`
}

// ProjectCheckRequest asks to check a proposed list.
type ProjectCheckRequest struct {
	List string `json:"list"`
	// File is the list's path as the person named it; next repeats it.
	File string `json:"file"`
}

// ProjectApplyRequest asks to keep a checked list on this machine.
type ProjectApplyRequest struct {
	List    string `json:"list"`
	Replace bool   `json:"replace"`
}

// ProjectSaveRequest asks to write a kept list into the repository that
// holds Dir.
type ProjectSaveRequest struct {
	Name    string `json:"name"`
	Dir     string `json:"dir"`
	Replace bool   `json:"replace"`
}

// ProjectCodes are the error codes a list check, keep or save answers with.
var ProjectCodes = []string{
	string(setup.ProjectNoWorktree), string(setup.ListInvalid), string(setup.ProjectNotChecked), string(setup.ProjectCheckFailed),
	string(setup.ListExists), string(setup.NoList), string(setup.NotMember), string(setup.NoRemote), string(setup.StackExists), "internal",
}

var projectNext = map[setup.ProjectCode]string{
	setup.ProjectNoWorktree:  "Pass folders inside the git repositories of the project, or run redpact inside one.",
	setup.ListInvalid:        "Fix the list as error.message says, then check it again.",
	setup.ProjectNotChecked:  "Run `redpact project check` on exactly this file first.",
	setup.ProjectCheckFailed: "Read the last `redpact project check` result, fix the list and check it again.",
	setup.ListExists:         "This machine already has a project of that name. Pass --replace only if the user asked to replace it.",
	setup.NoList:             "Set the project up first: `redpact guide setup` says how.",
	setup.NotMember:          "Run redpact inside one of the project's repositories.",
	setup.NoRemote:           "Ask the user to add an origin remote to those repositories; a saved list names repositories by remote URL.",
	setup.StackExists:        "The repository already has .redpact/stack.json. Pass --replace only if the user asked to replace it.",
}

var projectStatus = map[setup.ProjectCode]int{
	setup.ProjectNotChecked:  http.StatusConflict,
	setup.ProjectCheckFailed: http.StatusConflict,
	setup.ListExists:         http.StatusConflict,
	setup.StackExists:        http.StatusConflict,
	setup.NoList:             http.StatusNotFound,
}

// ProjectRefusal is the answer to a list request that could not be done.
func ProjectRefusal(err error) (int, ProjectOutput) {
	var refused *setup.ProjectError
	if !errors.As(err, &refused) {
		return http.StatusInternalServerError, ProjectOutput{Error: &Problem{Code: "internal", Message: err.Error()}}
	}
	status, ok := projectStatus[refused.Code]
	if !ok {
		status = http.StatusBadRequest
	}
	return status, ProjectOutput{Error: &Problem{Code: string(refused.Code), Message: refused.Err.Error()}, Next: projectNext[refused.Code]}
}

func (h *handler) scanLists(w http.ResponseWriter, r *http.Request) {
	var req ProjectScanRequest
	if !decode(w, r, &req) {
		return
	}
	if len(req.Dirs) == 0 {
		writeError(w, http.StatusBadRequest, "invalid_request", "dirs must name at least one folder")
		return
	}
	for _, dir := range req.Dirs {
		if !filepath.IsAbs(dir) {
			writeError(w, http.StatusBadRequest, "invalid_request", "dirs must be absolute paths")
			return
		}
	}
	if !h.listsReady(w) {
		return
	}
	status, out := projectScanAnswer(h.Lists.Scan(r.Context(), req.Dirs))
	writeJSON(w, status, out)
}

// projectScanAnswer turns a scan into its HTTP status and answer.
func projectScanAnswer(res setup.ProjectScanResult, err error) (int, ProjectOutput) {
	if err != nil {
		return ProjectRefusal(err)
	}
	out := ProjectOutput{OK: true, Draft: res.Draft, Warnings: res.Warnings}
	for _, r := range res.Repos {
		out.Repos = append(out.Repos, ProjectRepo{Name: r.Name, Root: r.Root, Compose: r.Compose})
	}
	for _, c := range res.Candidates {
		out.Candidates = append(out.Candidates, ProjectCandidate(c))
	}
	out.Next = "The draft lists the Compose services found. Add the repositories' apps and the services no Compose file defines, drop what the tests do not need, write it to a file outside .redpact/ and run `redpact project check <file>`."
	return http.StatusOK, out
}

func (h *handler) checkList(w http.ResponseWriter, r *http.Request) {
	var req ProjectCheckRequest
	if !decode(w, r, &req) || !h.listsReady(w) {
		return
	}
	res, err := h.Lists.Check(r.Context(), []byte(req.List))
	status, out := projectCheckAnswer(res, err, req.File)
	writeJSON(w, status, out)
}

func (h *handler) applyList(w http.ResponseWriter, r *http.Request) {
	var req ProjectApplyRequest
	if !decode(w, r, &req) || !h.listsReady(w) {
		return
	}
	res, err := h.Lists.Apply(r.Context(), []byte(req.List), req.Replace)
	status, out := projectApplyAnswer(res, err, []byte(req.List))
	writeJSON(w, status, out)
}

func (h *handler) saveList(w http.ResponseWriter, r *http.Request) {
	var req ProjectSaveRequest
	if !decode(w, r, &req) {
		return
	}
	if !filepath.IsAbs(req.Dir) {
		writeError(w, http.StatusBadRequest, "invalid_request", "dir must be an absolute path")
		return
	}
	if !h.listsReady(w) {
		return
	}
	res, err := h.Lists.Save(r.Context(), req.Name, req.Dir, req.Replace)
	status, out := projectSaveAnswer(res, err, req.Name)
	writeJSON(w, status, out)
}

func (h *handler) listsReady(w http.ResponseWriter) bool {
	if h.Lists != nil {
		return true
	}
	writeJSON(w, http.StatusServiceUnavailable, ProjectOutput{Error: &Problem{Code: "internal", Message: "this runtime cannot keep project lists"}})
	return false
}

// projectCheckAnswer turns a list check into its HTTP status and answer;
// file is the list as the person named it.
func projectCheckAnswer(res setup.ProjectCheckResult, err error, file string) (int, ProjectOutput) {
	if err != nil {
		return ProjectRefusal(err)
	}
	started := false
	out := ProjectOutput{OK: true, Project: res.Name, State: string(res.State), Started: &started}
	for _, r := range res.Repos {
		out.Repos = append(out.Repos, ProjectRepo{Name: r.Name, Location: r.Location, Problems: r.Problems})
	}
	for _, s := range res.Services {
		problems := s.Problems
		if problems == nil {
			problems = []string{}
		}
		out.Services = append(out.Services, ProjectService{Name: s.Name, Kind: string(s.Kind), Repo: s.Repo, Detail: s.Detail, Problems: problems})
	}
	for _, t := range res.Tests {
		out.Tests = append(out.Tests, ProjectTest(t))
	}
	if res.State == setup.ListPassed {
		out.Next = fmt.Sprintf("Show the user the list and this result, and ask whether to keep it. Only after they agree, run `redpact project apply %s`. The check starts nothing; `redpact test` starts the services each test uses.", file)
		return http.StatusOK, out
	}
	out.Next = "Fix every problem listed under repos, services and tests, then check again. Ask the user when a problem needs something only they can do, such as setting a variable or adding a remote."
	return http.StatusOK, out
}

// projectApplyAnswer turns keeping a list into its HTTP status and answer.
func projectApplyAnswer(res setup.WriteResult, err error, content []byte) (int, ProjectOutput) {
	if err != nil {
		return ProjectRefusal(err)
	}
	var head struct {
		Name string `json:"name"`
	}
	// The list parsed, or the write would have been refused.
	_ = json.Unmarshal(content, &head)
	return http.StatusOK, ProjectOutput{
		OK:      true,
		Project: head.Name,
		Path:    res.Path,
		Action:  string(res.Action),
		Next:    fmt.Sprintf("The project is kept on this machine. To share it, ask the user which repository should hold it, then run `redpact project save %s` inside that repository.", head.Name),
	}
}

// projectSaveAnswer turns saving a list into its HTTP status and answer.
func projectSaveAnswer(res setup.WriteResult, err error, name string) (int, ProjectOutput) {
	if err != nil {
		return ProjectRefusal(err)
	}
	return http.StatusOK, ProjectOutput{
		OK:      true,
		Project: name,
		Path:    res.Path,
		Action:  string(res.Action),
		Next:    "Tell the user to commit .redpact/stack.json.",
	}
}

func projectAnswered(out *ProjectOutput) func() bool {
	return func() bool { return out.OK || out.Error != nil }
}

// ScanProjects drafts a list from the Compose files of the repositories
// holding req.Dirs. A refusal is an answer, not an error: its Error says
// why.
func (c Client) ScanProjects(ctx context.Context, req ProjectScanRequest) (ProjectOutput, error) {
	var out ProjectOutput
	err := c.answer(ctx, http.MethodPost, "/api/v1/projectLists:scan", req, &out, projectAnswered(&out))
	return out, err
}

// CheckProjectList checks a proposed list in the runtime. A check the
// runtime refused is an answer, not an error: its Error says why; so for
// ApplyProjectList and SaveProjectList.
func (c Client) CheckProjectList(ctx context.Context, req ProjectCheckRequest) (ProjectOutput, error) {
	var out ProjectOutput
	err := c.answer(ctx, http.MethodPost, "/api/v1/projectLists:check", req, &out, projectAnswered(&out))
	return out, err
}

// ApplyProjectList keeps a checked list on this machine.
func (c Client) ApplyProjectList(ctx context.Context, req ProjectApplyRequest) (ProjectOutput, error) {
	var out ProjectOutput
	err := c.answer(ctx, http.MethodPost, "/api/v1/projectLists:apply", req, &out, projectAnswered(&out))
	return out, err
}

// SaveProjectList writes a kept list into the repository holding req.Dir.
func (c Client) SaveProjectList(ctx context.Context, req ProjectSaveRequest) (ProjectOutput, error) {
	var out ProjectOutput
	err := c.answer(ctx, http.MethodPost, "/api/v1/projectLists:save", req, &out, projectAnswered(&out))
	return out, err
}
