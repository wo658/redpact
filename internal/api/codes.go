package api

import (
	"bytes"
	"fmt"
	"io/fs"
	"strings"

	"github.com/wo658/redpact/internal/diagram"
	"github.com/wo658/redpact/internal/guide"
)

// ErrorCode is an error code an agent meets, as the manual explains it:
// when it comes and what to do. The manual's tables are written from these
// and nowhere else, so what an answer's code means and what the manual says
// of it cannot drift apart.
type ErrorCode struct {
	Code    string
	Meaning string
	Do      string
}

// GuideCodes are the codes of the commands `redpact guide` covers.
var GuideCodes = []ErrorCode{
	{"no_worktree", "the folder is not inside a git worktree", "`cd` into the worktree and run again"},
	{"git_missing", "git is not installed or cannot run", "ask the user to run `redpact doctor` and install what it lists; do not install it yourself"},
	{"not_setup", "`.redpact/settings.json` is missing", "tell the user; set Redpact up only if they ask (`redpact guide setup`)"},
	{"settings_invalid", "the settings file cannot be used; `message` says where", "report it to the user, or fix it only if setting Redpact up is your task"},
	{"no_tests_matched", "a name you passed is not in `tests`", "use a name from `redpact status`, or pass no names"},
	{"not_tested", "`redpact result` in a worktree with no run yet", "run `redpact test --full` first"},
	{"uncommitted", "`redpact result` in a worktree with changes that are not committed", "commit the tested changes as they are and submit again; that keeps the verdict, so no new run is needed"},
	{"invalid_request", "`redpact result` got an empty summary, a file it cannot read, or a format the settings do not ask for", "write the report as Work report says and submit it again"},
	{"not_supported", "this Redpact version cannot do what was asked", "tell the user; do not work around it"},
	{"docker_unavailable", "Docker is not running or not reachable", "ask the user to start Docker"},
	{"busy", "`redpact release` while a test run of the worktree is queued or running", "wait for the run to end, then release again"},
	{"partial", "`redpact release` removed some of the worktree's containers and volumes, not all; `failed` lists the rest", "run `redpact release` again; if it keeps failing, tell the user"},
	{"runtime_mismatch", "a runtime of another version is running and could not be replaced", "ask the user to stop the old runtime, then run again"},
	{"interrupted", "the command was stopped while waiting for the runtime; a test run goes on there", "`redpact status` and `redpact result` show where things stand; `link`, when present, opens the run"},
	{"internal", "a Redpact bug", "report `message` to the user"},
}

// SetupGuideCodes are the codes of the commands `redpact guide setup`
// covers; a code missing here means what GuideCodes says.
var SetupGuideCodes = []ErrorCode{
	{"no_worktree", "a folder is not inside a git repository", "pass folders inside the project's git repositories, or run inside one"},
	{"proposal_unreadable", "the proposal file cannot be read", "write the proposal to a file and pass its path"},
	{"settings_invalid", "the proposed settings cannot be used; `message` says where", "fix the proposal as `message` says and check again"},
	{"list_invalid", "the proposed project list cannot be used; `message` says where", "fix the proposal as `message` says and check again"},
	{"not_supported", "the proposal asks for what this version cannot do", "leave out out-of-process tests; to start the app for a test, name it in `uses`"},
	{"not_checked", "`apply` got a file that was not checked as it is", "run the check on exactly the file you apply"},
	{"check_failed", "the last check of the file failed", "read the last check, fix the proposal and check again; pass `--accept-failed` only if the user agreed to keep failing tests"},
	{"settings_exist", "the repository already has settings", "pass `--replace` only if the user asked to replace them"},
	{"list_exists", "this machine already has a project of that name", "pass `--replace` only if the user asked to replace it"},
	{"stack_exists", "the repository already has `.redpact/stack.json`", "pass `--replace` only if the user asked to replace it"},
	{"no_list", "the project has no list on this machine", "apply the project first"},
	{"not_member", "the folder is not in one of the project's repositories", "run `project save` inside one of them"},
	{"no_remote", "a repository has no origin remote; a saved list names repositories by remote URL", "ask the user to add an origin remote to the repositories named"},
	{"page_unreadable", "the diagram file cannot be read", "write the diagram to a file and pass its path"},
	{"invalid_request", "the diagram page is empty", "write the diagram to a file that is not empty and pass its path"},
	{"too_large", fmt.Sprintf("the diagram page is over %d KiB", diagram.MaxBytes>>10), "draw with SVG shapes rather than embedded images, and load nothing from elsewhere"},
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
	b.WriteString("| Code | Meaning | What to do |\n|---|---|---|\n")
	for _, c := range codes {
		fmt.Fprintf(&b, "| `%s` | %s | %s |\n", c.Code, c.Meaning, c.Do)
	}
	return b.String()
}

// what is what to do about code, from manual and then GuideCodes, as a
// sentence; "" for a code neither lists.
func what(manual []ErrorCode, code string) string {
	for _, codes := range [][]ErrorCode{manual, GuideCodes} {
		for _, c := range codes {
			if c.Code == code {
				return strings.ToUpper(c.Do[:1]) + c.Do[1:] + "."
			}
		}
	}
	return ""
}
