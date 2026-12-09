package cli

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/wo658/redpact/internal/config"
	"github.com/wo658/redpact/internal/evidence"
	"github.com/wo658/redpact/internal/report"
	"github.com/wo658/redpact/internal/runner"
)

// ResultRequest asks for the work report of the worktree containing Dir,
// after submitting Summary when Submit is set.
type ResultRequest struct {
	Dir     string
	Summary string
	// Format is the summary's, html or markdown.
	Format string
	Submit bool
}

// Reported is a worktree's report and its web page.
type Reported struct {
	Report report.View
	Link   string
}

// Reporter reads and submits work reports through the runtime. Errors with an
// ErrorCode method, or a *runner.Error, name a code
// of schema/result-output.schema.json.
type Reporter interface {
	Result(ctx context.Context, req ResultRequest) (Reported, error)
}

// StatusReport is what `redpact status` tells about a stored report.
type StatusReport struct {
	State   report.State `json:"state"`
	Version int          `json:"version"`
	// ChangeRequests holds the open requests' bodies; never null.
	ChangeRequests []string `json:"changeRequests"`
	// Delivery is the delivery that still stands; nil
	// when there is none.
	Delivery *evidence.Delivery `json:"delivery,omitempty"`
	// redpact holds the bodies of the open requests the merge manager
	// added, so next does not put them in a person's mouth.
	redpact []string
}

// ReportReader reads a worktree's stored report from the data folder,
// without the runtime; nil when none is stored.
type ReportReader interface {
	Report(ctx context.Context, root string) (*StatusReport, error)
}

// resultOutput follows schema/result-output.schema.json: the report plus
// ok, next, link or error.
type resultOutput struct {
	OK bool `json:"ok"`
	*report.View
	Error *errorOut `json:"error,omitempty"`
	Next  string    `json:"next,omitempty"`
	Link  string    `json:"link,omitempty"`
}

// summaryHint shows how to submit a summary. A next that names it ends with
// how to write the report (withStyle).
const summaryHint = "`redpact result --summary-file <file>`"

var resultNext = map[string]string{
	string(runner.NoWorktree): "Run redpact inside a git worktree.",
	string(runner.GitMissing): gitMissingNext,
	"not_tested":              "This worktree has no run yet, so it has no report. Run `redpact test` first, then `redpact result` again.",
	"invalid_request":         "Write the report to a file and pass it with " + summaryHint + ".",
	"uncommitted":             "Commit the tested changes as they are, then submit again with " + summaryHint + ". Committing them as they are keeps the verdict, so no new run is needed.",
}

// resultCodes are the error codes of schema/result-output.schema.json other
// than interrupted; the ones in envCodes exit 3 and the rest 2.
var resultCodes = []string{string(runner.NoWorktree), string(runner.GitMissing), "not_tested", "invalid_request", "uncommitted", "runtime_mismatch", "internal"}

func result(ctx context.Context, args []string, env Env) int {
	req := ResultRequest{Dir: env.Dir}
	var file string
	for i := 0; i < len(args); i++ {
		name, value, inline := strings.Cut(args[i], "=")
		if name != "--summary" && name != "--summary-file" {
			return argumentError(env.Stderr, "redpact result", "unexpected argument", name, "--summary", "--summary-file")
		}
		if !inline {
			if i+1 >= len(args) {
				fmt.Fprintf(env.Stderr, "redpact result: %s needs a value\n%s\n", name, usage)
				return ExitInput
			}
			i++
			value = args[i]
		}
		if req.Submit {
			fmt.Fprintf(env.Stderr, "redpact result: pass --summary or --summary-file once, not both\n%s\n", usage)
			return ExitInput
		}
		req.Submit = true
		if name == "--summary" {
			req.Summary = value
		} else {
			file = value
		}
	}
	if file != "" {
		if !filepath.IsAbs(file) {
			file = filepath.Join(env.Dir, file)
		}
		data, err := env.ReadFile(file)
		if err != nil {
			printJSON(env, resultOutput{
				Error: &errorOut{Code: "invalid_request", Message: fmt.Sprintf("cannot read the summary file: %v", err)},
				Next:  withStyle("Write the report to a file and pass its path: "+summaryHint+".", env.reportStyle(ctx)),
			})
			return ExitInput
		}
		req.Summary = string(data)
	}
	style := env.reportStyle(ctx)
	if req.Submit && strings.TrimSpace(req.Summary) == "" {
		printJSON(env, resultOutput{
			Error: &errorOut{Code: "invalid_request", Message: "the summary is empty"},
			Next:  withStyle(resultNext["invalid_request"], style),
		})
		return ExitInput
	}
	if req.Submit {
		req.Format = report.FormatOf(file, req.Summary)
		if !style.Accepts(req.Format) {
			printJSON(env, formatRefused(style, file, req.Format))
			return ExitInput
		}
	}
	if env.Reporter == nil {
		printJSON(env, resultOutput{Error: &errorOut{Code: "internal", Message: "reports are not available in this build"}})
		return ExitEnv
	}

	reported, err := env.Reporter.Result(ctx, req)
	if err != nil && (ctx.Err() != nil || errors.Is(err, context.Canceled)) {
		printJSON(env, resultOutput{
			Error: &errorOut{Code: "interrupted", Message: "interrupted while waiting for the runtime"},
			Next:  "Run `redpact result` again to see whether the summary was stored.",
		})
		return ExitInterrupted
	}
	if err != nil {
		out, code := resultError(err)
		out.Next = withStyle(out.Next, style)
		printJSON(env, out)
		return code
	}
	printJSON(env, resultOutput{OK: true, View: &reported.Report, Next: withStyle(reportNext(reported.Report, reported.Link), style), Link: reported.Link})
	return ExitPassed
}

// withStyle ends a next that asks for a summary with how to write the
// report: the agent reads it at the moment it writes one.
func withStyle(next string, style config.Report) string {
	if !strings.Contains(next, summaryHint) {
		return next
	}
	return next + " " + style.Instruction()
}

// formatRefused says why a summary in format does not meet the settings
// and what to write instead.
func formatRefused(style config.Report, file, format string) resultOutput {
	what := "the summary"
	if file != "" {
		what = filepath.Base(file)
	}
	example := "report.html"
	if style.Format == config.FormatMarkdown {
		example = "report.md"
	}
	return resultOutput{
		Error: &errorOut{Code: "invalid_request", Message: fmt.Sprintf("the settings ask for %s reports, and %s is %s", style.Format, what, format)},
		Next:  fmt.Sprintf("%s Pass it with `redpact result --summary-file %s`.", style.Instruction(), example),
	}
}

func resultError(err error) (resultOutput, int) {
	code := "internal"
	message := err.Error()
	var rerr *runner.Error
	var coded interface{ ErrorCode() string }
	switch {
	case errors.As(err, &rerr):
		code, message = string(rerr.Code), rerr.Err.Error()
	case errors.As(err, &coded):
		code = coded.ErrorCode()
	}
	// A code this command's schema does not list is the runtime's business.
	if !slices.Contains(resultCodes, code) {
		code = "internal"
	}
	return resultOutput{Error: &errorOut{Code: code, Message: message}, Next: resultNext[code]}, exitFor(runner.Code(code))
}

// reportNext tells the agent what the report's state asks of it. A delivery
// comes first, then open change requests: nothing else matters until they
// are met.
func reportNext(v report.View, link string) string {
	people, redpact := openRequests(v.ChangeRequests)
	if merge := mergeNext(v.State, v.Delivery, people, redpact); merge != "" {
		return merge
	}
	if asked := changeRequestsNext(people, redpact); asked != "" {
		if len(people) == 0 {
			// The merge manager's request says all of it.
			return asked
		}
		return asked + " Make them, run `redpact test --full`, then submit a new summary with " + summaryHint + "."
	}
	problem, fix := verdictProblem(v.Facts.Verdict)
	if v.State == report.Draft {
		if problem == "" && v.Facts.Uncommitted {
			return "Commit the tested changes as they are, then submit your summary with " + summaryHint + ". A report covers committed work only."
		}
		if problem == "" {
			return "Submit your summary with " + summaryHint + "."
		}
		return fmt.Sprintf("%s. %s, then submit your summary with %s.", upperFirst(problem), fix, summaryHint)
	}
	// In review.
	switch {
	case v.Summary != nil && v.Summary.Stale && problem == "":
		return "The code changed after the summary was written. Submit a new summary with " + summaryHint + "."
	case v.Summary != nil && v.Summary.Stale:
		return fmt.Sprintf("The code changed after the summary was written, and %s. Run `redpact test --full`, then submit a new summary with %s.", problem, summaryHint)
	case problem != "":
		return fmt.Sprintf("%s. %s, then submit a new summary with %s. The report is waiting for a person, who sees this verdict.", upperFirst(problem), fix, summaryHint)
	}
	return fmt.Sprintf("The report is waiting for a person to review it at %s. Wait for their decision; never merge your own work.", link)
}

// verdictProblem says, as a clause, why a verdict is not ready, and how to
// start on it; both are empty for a ready verdict.
func verdictProblem(v *evidence.Verdict) (problem, fix string) {
	switch {
	case v == nil:
		return "no full run has finished here yet", "Run `redpact test --full`"
	case v.State == evidence.Ready:
		return "", ""
	}
	reasons := make([]string, len(v.Reasons))
	for i, r := range v.Reasons {
		reasons[i] = string(r)
	}
	return fmt.Sprintf("the verdict is %s (%s), not ready", v.State, strings.Join(reasons, ", ")), "Fix what `redpact test --full` reports and run it again"
}

func upperFirst(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

// changeRequestsNext quotes the open change requests people wrote and
// repeats the ones the merge manager added, which are instructions already;
// it returns "" when there are none.
func changeRequestsNext(people, redpact []string) string {
	var asked string
	if len(people) > 0 {
		quoted := make([]string, len(people))
		for i, body := range people {
			quoted[i] = fmt.Sprintf("%q", body)
		}
		asked = "A person asked for changes: " + strings.Join(quoted, "; ") + "."
	}
	return join(asked, strings.Join(redpact, " "))
}
