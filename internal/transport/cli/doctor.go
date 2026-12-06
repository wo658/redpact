package cli

import (
	"context"
	"fmt"
	"io"
	"strings"

	"github.com/wo658/redpact/internal/domain/prereq"
)

// Doctor checks the machine for what Redpact and the worktree's tests need.
type Doctor interface {
	Check(ctx context.Context, dir string) prereq.Report
}

// gitMissingNext is the next step wherever git cannot run.
const gitMissingNext = "Git is missing or cannot run. Ask the user to run `redpact doctor` and install what it lists."

// doctor prints the checks of decision 0012, as a table or with --json as
// schema/doctor-output.schema.json. A failed check exits with 3.
func doctor(ctx context.Context, args []string, env Env) int {
	asJSON := false
	for _, arg := range args {
		if arg != "--json" {
			fmt.Fprintf(env.Stderr, "redpact doctor: unexpected argument %q\n%s\n", arg, usage)
			return ExitInput
		}
		asJSON = true
	}
	report := env.Doctor.Check(ctx, env.Dir)
	if asJSON {
		printJSON(env, report)
	} else {
		printReport(env.Stdout, report)
	}
	if !report.OK {
		return ExitEnv
	}
	return ExitPassed
}

func printReport(w io.Writer, r prereq.Report) {
	width := 0
	for _, c := range r.Checks {
		width = max(width, len(c.Name))
	}
	// Continuation lines start under the summary column.
	indent := strings.Repeat(" ", 9+width+2)
	for _, c := range r.Checks {
		lines := strings.Split(summary(c), "\n")
		fmt.Fprintf(w, "%-8s %-*s  %s\n", c.Level, width, c.Name, lines[0])
		for _, l := range lines[1:] {
			fmt.Fprintf(w, "%s%s\n", indent, l)
		}
		if c.Install != "" {
			fmt.Fprintf(w, "%sinstall: %s\n", indent, c.Install)
		}
	}
	if r.Next != "" {
		fmt.Fprintf(w, "\n%s\n", r.Next)
	}
}

func summary(c prereq.Check) string {
	var parts []string
	for _, p := range []string{c.Version, c.Detail, c.Path} {
		if p != "" && (c.Level == prereq.OK || p != c.Path) {
			parts = append(parts, p)
		}
	}
	s := strings.Join(parts, " ")
	if len(c.UsedBy) > 0 {
		s += " (used by " + strings.Join(c.UsedBy, ", ") + ")"
	}
	return s
}
