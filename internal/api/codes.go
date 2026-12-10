package api

import (
	"bytes"
	"fmt"
	"io/fs"
	"strings"

	"github.com/wo658/redpact/internal/diagram"
	"github.com/wo658/redpact/internal/guide"
)

// ErrorCode is an error code an agent meets and what it means. The
// meaning says what is the user's to do or decide, and nothing else: how
// to act on it is the agent's call. The manual's tables are written from
// these and nowhere else.
type ErrorCode struct {
	Code    string
	Meaning string
}

// GuideCodes are the codes of the commands `redpact guide` covers.
var GuideCodes = []ErrorCode{
	{"no_worktree", "the folder is not inside a git worktree"},
	{"git_missing", "git is not installed or cannot run; the user installs it (`redpact doctor` lists what is missing)"},
	{"not_setup", "`.redpact/settings.json` is missing; set Redpact up only if the user asks"},
	{"settings_invalid", "the settings file cannot be used, as `message` says; change it only when setting Redpact up is your task"},
	{"no_tests_matched", "a name you passed is not in `tests`"},
	{"not_tested", "the worktree has no run yet"},
	{"uncommitted", "the worktree has changes that are not committed; committing the tested changes as they are keeps the verdict"},
	{"invalid_request", "the summary is empty, cannot be read, or is not in a format `reportSettings` accepts"},
	{"not_supported", "this Redpact version cannot do what was asked; do not work around it"},
	{"docker_unavailable", "Docker is not running or not reachable; the user starts it"},
	{"busy", "a test run of the worktree is queued or running"},
	{"partial", "some of the worktree's containers and volumes were not removed; `failed` lists them"},
	{"runtime_mismatch", "a runtime of another version is running and could not be replaced; the user stops it"},
	{"interrupted", "the command stopped waiting for the runtime; a test run goes on there"},
	{"internal", "a Redpact bug; tell the user `message`"},
}

// SetupGuideCodes are the codes of the commands `redpact guide setup`
// covers; a code missing here means what GuideCodes says.
var SetupGuideCodes = []ErrorCode{
	{"no_worktree", "a folder is not inside a git repository"},
	{"proposal_unreadable", "the proposal file cannot be read"},
	{"settings_invalid", "the proposed settings cannot be used, as `message` says"},
	{"list_invalid", "the proposed project list cannot be used, as `message` says"},
	{"not_supported", "the proposal has out-of-process tests, which this version cannot run"},
	{"not_checked", "the file is not the one the last check passed"},
	{"check_failed", "the last check of the file failed; keep failing tests only if the user agreed"},
	{"settings_exist", "the repository already has settings; replace them only if the user asked"},
	{"list_exists", "this machine already has a project of that name; replace it only if the user asked"},
	{"stack_exists", "the repository already has `.redpact/stack.json`; replace it only if the user asked"},
	{"no_list", "the project has no list on this machine"},
	{"not_member", "the folder is in none of the project's repositories"},
	{"no_remote", "a repository has no origin remote, which a saved list names it by; the user adds it"},
	{"page_unreadable", "the diagram file cannot be read"},
	{"invalid_request", "the diagram page is empty"},
	{"too_large", fmt.Sprintf("the diagram page is over %d KiB", diagram.MaxBytes>>10)},
}

// codesMarker is where a manual's error code table goes.
const codesMarker = "{{error codes}}\n"

// Manual is a manual from the embedded files with its error code table
// written in.
func Manual(files fs.FS, path string) ([]byte, error) {
	data, err := fs.ReadFile(files, path)
	if err != nil {
		return nil, err
	}
	codes := GuideCodes
	if path == guide.SetupPath {
		codes = SetupGuideCodes
	}
	return bytes.Replace(data, []byte(codesMarker), []byte(codeTable(codes)), 1), nil
}

func codeTable(codes []ErrorCode) string {
	var b strings.Builder
	b.WriteString("| Code | Meaning |\n|---|---|\n")
	for _, c := range codes {
		fmt.Fprintf(&b, "| `%s` | %s |\n", c.Code, c.Meaning)
	}
	return b.String()
}

// listed reports whether manual, or GuideCodes after it, explains code.
func listed(manual []ErrorCode, code string) bool {
	for _, codes := range [][]ErrorCode{manual, GuideCodes} {
		for _, c := range codes {
			if c.Code == code {
				return true
			}
		}
	}
	return false
}
