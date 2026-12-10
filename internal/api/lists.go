package api

import (
	"context"
	"encoding/json"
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
// and `redpact project` prints it as it is.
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
	Next      *Next      `json:"next,omitempty"`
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

var projectRefusals = refusals{manual: SetupGuideCodes, setup: true, other: http.StatusBadRequest, codes: map[string]refusal{
	string(setup.ProjectNoWorktree):  {},
	string(setup.ListInvalid):        {},
	string(setup.ProjectNotChecked):  {http.StatusConflict},
	string(setup.ProjectCheckFailed): {http.StatusConflict},
	string(setup.ListExists):         {http.StatusConflict},
	string(setup.NoList):             {http.StatusNotFound},
	string(setup.NotMember):          {},
	string(setup.NoRemote):           {},
	string(setup.StackExists):        {http.StatusConflict},
}}

// ProjectRefusal is the answer to a list request that could not be done.
func ProjectRefusal(err error) (int, ProjectOutput) {
	status, problem, next := coded(projectRefusals, err, func(e *setup.ProjectError) (string, error) { return string(e.Code), e.Err })
	return status, ProjectOutput{Error: problem, Next: next}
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
	out.Next = &Next{Command: "redpact project check <file>", Guide: GuideSetupProject}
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
		out.Next = &Next{Command: "redpact project apply " + file, Guide: GuideSetupProject}
		return http.StatusOK, out
	}
	out.Next = &Next{Command: "redpact project check " + file, Guide: GuideSetupProject}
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
		Next:    &Next{Command: "redpact project save " + head.Name, Guide: GuideSetupProject},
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
		Next:    &Next{Guide: GuideSetupProject},
	}
}

// ScanProjects drafts a list from the Compose files of the repositories
// holding req.Dirs. A refusal is an answer, not an error: its Error says
// why.
func (c Client) ScanProjects(ctx context.Context, req ProjectScanRequest) (ProjectOutput, error) {
	return ask[ProjectOutput](ctx, c, http.MethodPost, "/api/v1/projectLists:scan", req)
}

// CheckProjectList checks a proposed list in the runtime. A check the
// runtime refused is an answer, not an error: its Error says why; so for
// ApplyProjectList and SaveProjectList.
func (c Client) CheckProjectList(ctx context.Context, req ProjectCheckRequest) (ProjectOutput, error) {
	return ask[ProjectOutput](ctx, c, http.MethodPost, "/api/v1/projectLists:check", req)
}

// ApplyProjectList keeps a checked list on this machine.
func (c Client) ApplyProjectList(ctx context.Context, req ProjectApplyRequest) (ProjectOutput, error) {
	return ask[ProjectOutput](ctx, c, http.MethodPost, "/api/v1/projectLists:apply", req)
}

// SaveProjectList writes a kept list into the repository holding req.Dir.
func (c Client) SaveProjectList(ctx context.Context, req ProjectSaveRequest) (ProjectOutput, error) {
	return ask[ProjectOutput](ctx, c, http.MethodPost, "/api/v1/projectLists:save", req)
}
