// Package setup lets the user's coding agent set a repository up: the agent
// proposes settings, Redpact runs every proposed test once to check them, and
// only settings that passed that check are written, after the user agreed in
// the conversation.
//
// It holds everything else that puts Redpact on a machine and a repository
// and keeps it there. Detect proposes test commands from the build files a
// project already has. ProjectService connects a repository by installing the
// connector skill (ConnectorService), which points a coding agent at
// `redpact guide` so the guide always matches the installed binary.
// DoctorService checks the machine for what Redpact and the tests need and
// says how to install what is missing. UpdateService replaces the running
// binary with the newest release that Channel downloads, ordered by
// Semantic Versioning (Newer): CI cuts a
// vMAJOR.MINOR.PATCH release from every push to main that holds a feat, fix
// or perf commit (scripts/next-version.sh). VaultService keeps a
// repository's local values, stored on this machine and never in the
// repository.
package setup

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/wo658/redpact/internal/config"
	"github.com/wo658/redpact/internal/runner"
)

// Worktree finds the worktree that contains a folder.
type Worktree interface {
	Root(ctx context.Context, dir string) (string, error)
}

// Files reads and writes files.
type Files interface {
	ReadFile(path string) ([]byte, error)
	// WriteFile creates missing parent folders and replaces the file.
	WriteFile(path string, data []byte) error
}

// Scanner reads the build files of a project's root and the folders right
// below it.
type Scanner interface {
	Scan(root string) (Snapshot, error)
}

// Runner runs test definitions in a worktree the way `redpact test` does,
// in the workspace given rather than the one on disk.
type Runner interface {
	RunIn(ctx context.Context, root string, defs []config.Def, ws *config.Workspace, env []string, vars map[string]string, obs runner.Observer) []runner.TestRun
}

// Checks keeps the last check of each worktree. Losing it only means
// checking again, so it lives in the data folder's cache.
type Checks interface {
	SaveCheck(root string, data []byte) error
	// LoadCheck returns an error matching fs.ErrNotExist when there is none.
	LoadCheck(root string) ([]byte, error)
}

// Clock tells the time.
type Clock interface {
	Now() time.Time
}

// Service sets repositories up. Every field is required.
type Service struct {
	Worktree Worktree
	Files    Files
	Scanner  Scanner
	Runner   Runner
	Checks   Checks
	Clock    Clock
}

// SettingsFile is where a repository keeps its settings, from its root.
const SettingsFile = config.SettingsFile

// LogTail is how much of the end of each test's output a check keeps, enough
// for an agent to see why a command failed.
const LogTail = 4096

// ScanResult is a starting point for the agent's proposal.
type ScanResult struct {
	Root          string
	SettingsPath  string
	SettingsFound bool
	// Candidates are test commands guessed from the build files. The agent
	// confirms, changes or extends them before proposing.
	Candidates []Test
}

// State sums up a check.
type State string

const (
	// Passed means every test exited 0.
	Passed State = "passed"
	// Failing means every command ran but some exited non-zero, which may be
	// a real failure on this branch. Applying it needs the user's consent.
	Failing State = "failing"
	// Broken means a command could not run: not found, not executable,
	// timed out or canceled. Such settings are never applied.
	Broken State = "broken"
)

// Checked is one test of a check.
type Checked struct {
	Name     string
	Dir      string
	Command  string
	Status   runner.Status
	ExitCode int
	Detail   string
	// LogTail is the end of the command's output.
	LogTail string
}

// CheckRequest asks to check proposed settings in the worktree that contains
// Dir.
type CheckRequest struct {
	Dir     string
	Content []byte
	// Env is the caller's environment, as in runner.Request.
	Env []string
	// Observer receives progress; nil means nobody is watching.
	Observer runner.Observer
}

// CheckResult is how the proposed tests ran.
type CheckResult struct {
	Root     string
	State    State
	Tests    []Checked
	Warnings []string
}

// ApplyRequest asks to write proposed settings that were checked.
type ApplyRequest struct {
	Dir     string
	Content []byte
	// AcceptFailed applies a Failing check. Agents set it only when the user
	// agreed that those tests fail for a reason other than the settings.
	AcceptFailed bool
	// Replace allows replacing existing settings.
	Replace bool
}

// Action is what Apply did to the settings file.
type Action string

const (
	Created  Action = "created"
	Replaced Action = "replaced"
)

// ApplyResult is the written settings file.
type ApplyResult struct {
	Path   string
	Action Action
}

// Code identifies why a request could not be done.
type Code string

const (
	NoWorktree      Code = "no_worktree"
	SettingsInvalid Code = "settings_invalid"
	NotSupported    Code = "not_supported"
	// NotChecked means the content was not the last checked proposal.
	NotChecked Code = "not_checked"
	// CheckFailed means the last check does not allow applying.
	CheckFailed Code = "check_failed"
	// SettingsExist means settings exist and Replace was not asked for.
	SettingsExist Code = "settings_exist"
)

// Error is a request that could not be done.
type Error struct {
	Code Code
	Err  error
}

func (e *Error) Error() string { return string(e.Code) + ": " + e.Err.Error() }

func (e *Error) Unwrap() error { return e.Err }

// record is a stored check.
type record struct {
	Digest       string       `json:"digest"`
	DefaultImage string       `json:"defaultImage,omitempty"`
	State        State        `json:"state"`
	Tests        []recordTest `json:"tests"`
	CheckedAt    time.Time    `json:"checkedAt"`
	_            struct{}     `json:"-"`
}

type recordTest struct {
	Name     string        `json:"name"`
	Status   runner.Status `json:"status"`
	ExitCode int           `json:"exitCode"`
}

// Scan guesses test commands from the build files.
func (s Service) Scan(ctx context.Context, dir string) (ScanResult, error) {
	root, err := s.root(ctx, dir)
	if err != nil {
		return ScanResult{}, err
	}
	res := ScanResult{Root: root, SettingsPath: filepath.Join(root, SettingsFile)}
	res.SettingsFound, err = s.exists(res.SettingsPath)
	if err != nil {
		return ScanResult{}, err
	}
	snap, err := s.Scanner.Scan(root)
	if err != nil {
		return ScanResult{}, err
	}
	res.Candidates = Detect(snap)
	return res, nil
}

// Check runs every test of the proposed settings once and records the
// outcome for Apply. It writes nothing in the worktree.
func (s Service) Check(ctx context.Context, req CheckRequest) (CheckResult, error) {
	root, err := s.root(ctx, req.Dir)
	if err != nil {
		return CheckResult{}, err
	}
	settings, warnings, err := config.Parse(req.Content)
	if err != nil {
		return CheckResult{}, &Error{Code: SettingsInvalid, Err: err}
	}
	names := make([]string, 0, len(settings.Tests))
	for name := range settings.Tests {
		names = append(names, name)
	}
	slices.Sort(names)
	defs := make([]config.Def, 0, len(names))
	for _, name := range names {
		def := settings.Tests[name]
		if def.Mode == config.OutOfProcess {
			return CheckResult{}, &Error{Code: NotSupported, Err: fmt.Errorf("test %q is out-of-process; starting the app is not supported yet", name)}
		}
		defs = append(defs, def)
	}

	image, err := s.defaultImage(root, req.Content, settings)
	if err != nil {
		return CheckResult{}, err
	}
	if image != "" {
		settings.Workspace = &config.Workspace{Image: image}
		warnings = append(warnings, "Using default workspace image "+image+"; set workspace.image to override it.")
	}

	tails := &tailObserver{next: req.Observer, tails: map[string][]byte{}}
	runs := s.Runner.RunIn(ctx, root, defs, settings.Workspace, req.Env, nil, tails)
	res := CheckResult{Root: root, State: Passed, Warnings: warnings}
	rec := record{DefaultImage: image, Digest: digest(req.Content), CheckedAt: s.Clock.Now().UTC()}
	for i, run := range runs {
		res.Tests = append(res.Tests, Checked{
			Name:     run.Name,
			Dir:      defs[i].Dir,
			Command:  run.Command,
			Status:   run.Status,
			ExitCode: run.ExitCode,
			Detail:   run.Detail,
			LogTail:  string(tails.tails[run.Name]),
		})
		rec.Tests = append(rec.Tests, recordTest{Name: run.Name, Status: run.Status, ExitCode: run.ExitCode})
		res.State = worse(res.State, stateOf(run))
	}
	rec.State = res.State
	data, err := json.Marshal(rec)
	if err != nil {
		return CheckResult{}, err
	}
	if err := s.Checks.SaveCheck(root, data); err != nil {
		return CheckResult{}, err
	}
	return res, nil
}

// Apply writes the proposed settings when they are exactly what the last
// check ran and that check allows it.
func (s Service) Apply(ctx context.Context, req ApplyRequest) (ApplyResult, error) {
	root, err := s.root(ctx, req.Dir)
	if err != nil {
		return ApplyResult{}, err
	}
	if _, _, err := config.Parse(req.Content); err != nil {
		return ApplyResult{}, &Error{Code: SettingsInvalid, Err: err}
	}
	rec, err := s.lastCheck(root)
	if err != nil {
		return ApplyResult{}, err
	}
	if rec.Digest != digest(req.Content) {
		return ApplyResult{}, &Error{Code: NotChecked, Err: errors.New("these settings differ from the last ones `redpact setup check` ran")}
	}
	switch {
	case rec.State == Broken:
		return ApplyResult{}, &Error{Code: CheckFailed, Err: fmt.Errorf("these commands could not run: %s", failedNames(rec, true))}
	case rec.State == Failing && !req.AcceptFailed:
		return ApplyResult{}, &Error{Code: CheckFailed, Err: fmt.Errorf("these tests failed in the check: %s", failedNames(rec, false))}
	}

	res := ApplyResult{Path: filepath.Join(root, SettingsFile), Action: Created}
	found, err := s.exists(res.Path)
	if err != nil {
		return ApplyResult{}, err
	}
	if found {
		if !req.Replace {
			return ApplyResult{}, &Error{Code: SettingsExist, Err: fmt.Errorf("%s already exists", res.Path)}
		}
		res.Action = Replaced
	}
	content := req.Content
	if rec.DefaultImage != "" {
		var fields map[string]json.RawMessage
		if err := json.Unmarshal(content, &fields); err != nil {
			return ApplyResult{}, err
		}
		fields["workspace"], err = json.Marshal(map[string]string{"image": rec.DefaultImage})
		if err != nil {
			return ApplyResult{}, err
		}
		content, err = json.MarshalIndent(fields, "", "  ")
		if err != nil {
			return ApplyResult{}, err
		}
		content = append(content, '\n')
	}
	if err := s.Files.WriteFile(res.Path, content); err != nil {
		return ApplyResult{}, err
	}
	return res, nil
}

// defaultImage resolves the execution environment once, before running a new
// repository's check. Apply persists the image that actually ran.
func (s Service) defaultImage(root string, content []byte, settings config.Settings) (string, error) {
	if settings.Workspace != nil {
		return "", nil
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(content, &fields); err != nil {
		return "", err
	}
	if _, explicit := fields["workspace"]; explicit {
		return "", nil // An explicit null requests the host.
	}
	found, err := s.exists(filepath.Join(root, SettingsFile))
	if err != nil || found {
		return "", err
	}
	snap, err := s.Scanner.Scan(root)
	if err != nil {
		return "", err
	}
	return WorkspaceImage(snap), nil
}

func (s Service) root(ctx context.Context, dir string) (string, error) {
	root, err := s.Worktree.Root(ctx, dir)
	if err != nil {
		return "", &Error{Code: NoWorktree, Err: err}
	}
	return root, nil
}

func (s Service) exists(path string) (bool, error) {
	_, err := s.Files.ReadFile(path)
	switch {
	case err == nil:
		return true, nil
	case errors.Is(err, fs.ErrNotExist):
		return false, nil
	default:
		return false, err
	}
}

func (s Service) lastCheck(root string) (record, error) {
	data, err := s.Checks.LoadCheck(root)
	if errors.Is(err, fs.ErrNotExist) {
		return record{}, &Error{Code: NotChecked, Err: errors.New("no `redpact setup check` ran in this worktree")}
	}
	if err != nil {
		return record{}, err
	}
	var rec record
	if err := json.Unmarshal(data, &rec); err != nil {
		return record{}, &Error{Code: NotChecked, Err: fmt.Errorf("the last check cannot be read: %w", err)}
	}
	return rec, nil
}

// stateOf classifies one test. A command that did not run to its end, which
// includes one the shell could not run, means the settings or the machine
// are wrong rather than the code.
func stateOf(run runner.TestRun) State {
	switch run.Status {
	case runner.RunnerFailed:
		return Broken
	case runner.Failed:
		return Failing
	default:
		return Passed
	}
}

func worse(a, b State) State {
	rank := map[State]int{Passed: 0, Failing: 1, Broken: 2}
	if rank[b] > rank[a] {
		return b
	}
	return a
}

func failedNames(rec record, broken bool) string {
	var names []string
	for _, t := range rec.Tests {
		st := stateOf(runner.TestRun{Status: t.Status, ExitCode: t.ExitCode})
		if st == Broken || (!broken && st == Failing) {
			names = append(names, t.Name)
		}
	}
	return strings.Join(names, ", ")
}

func digest(content []byte) string {
	sum := sha256.Sum256(content)
	return hex.EncodeToString(sum[:])
}

// tailObserver keeps the end of each test's output and passes everything on.
type tailObserver struct {
	next  runner.Observer
	tails map[string][]byte
}

func (o *tailObserver) TestStarted(name, command string) {
	if o.next != nil {
		o.next.TestStarted(name, command)
	}
}

func (o *tailObserver) TestOutput(name string, p []byte) {
	t := append(o.tails[name], p...)
	if len(t) > LogTail {
		t = slices.Clone(t[len(t)-LogTail:])
	}
	o.tails[name] = t
	if o.next != nil {
		o.next.TestOutput(name, p)
	}
}

func (o *tailObserver) TestFinished(run runner.TestRun) {
	if o.next != nil {
		o.next.TestFinished(run)
	}
}
