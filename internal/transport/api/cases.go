package api

import (
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/wo658/redpact/internal/app/scheduler"
	"github.com/wo658/redpact/internal/domain/evidence"
	"github.com/wo658/redpact/internal/domain/report"
)

// notFoundf is an error writeAppError answers with not_found.
func notFoundf(format string, args ...any) error {
	return fmt.Errorf("%w: "+format, append([]any{scheduler.ErrNotFound}, args...)...)
}

// getLog serves a test's log, or part of it: ?case=<index> gives the lines
// of one failed case, ?from=<line>&to=<line> any lines (decision 0020).
func (h *handler) getLog(w http.ResponseWriter, r *http.Request) {
	id, test := r.PathValue("id"), r.PathValue("test")
	lines, ok := h.logRange(w, r, id, test)
	if !ok {
		return
	}
	data, err := h.Runs.Log(id, test)
	if err != nil {
		writeAppError(w, err)
		return
	}
	if lines != nil {
		data = evidence.Lines(data, *lines)
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, _ = w.Write(data)
}

// logRange reads the part of a log a request asks for: nil for all of it.
// It answers the request itself when it returns false.
func (h *handler) logRange(w http.ResponseWriter, r *http.Request, id, test string) (*evidence.LineRange, bool) {
	q := r.URL.Query()
	c, from, to := q.Get("case"), q.Get("from"), q.Get("to")
	switch {
	case c != "" && (from != "" || to != ""):
		writeError(w, http.StatusBadRequest, "invalid_request", "ask for a case or for lines, not both")
		return nil, false
	case c != "":
		return h.caseRange(w, id, test, c)
	case from == "" && to == "":
		return nil, true
	}
	f, errFrom := strconv.Atoi(from)
	t, errTo := strconv.Atoi(to)
	if errFrom != nil || errTo != nil || f < 1 || t < f {
		writeError(w, http.StatusBadRequest, "invalid_request", "from and to must be line numbers from 1, with from at most to")
		return nil, false
	}
	return &evidence.LineRange{From: f, To: t}, true
}

func (h *handler) caseRange(w http.ResponseWriter, id, test, index string) (*evidence.LineRange, bool) {
	n, err := strconv.Atoi(index)
	if err != nil || n < 0 {
		writeError(w, http.StatusBadRequest, "invalid_request", "case must be the case's index in the test's cases, from 0")
		return nil, false
	}
	c, err := h.failedCase(id, test, n)
	if err != nil {
		writeAppError(w, err)
		return nil, false
	}
	if c.Log == nil {
		writeError(w, http.StatusNotFound, "not_found", fmt.Sprintf("case %d of %s has no lines in the log", n, test))
		return nil, false
	}
	return c.Log, true
}

// failureChoice names failed cases of one test of a run by their index in
// the test's cases.
type failureChoice struct {
	Run   string `json:"run"`
	Test  string `json:"test"`
	Cases []int  `json:"cases"`
}

// failureText writes the change request for chosen failures of one of the
// checkout's runs. It answers the request itself when it returns false.
func (h *handler) failureText(w http.ResponseWriter, checkout string, choice failureChoice) (string, bool) {
	invalid := func(format string, args ...any) (string, bool) {
		writeError(w, http.StatusBadRequest, "invalid_request", "failures: "+fmt.Sprintf(format, args...))
		return "", false
	}
	if len(choice.Cases) == 0 {
		return invalid("cases must name at least one case")
	}
	run, err := h.Runs.Run(choice.Run)
	if err != nil {
		writeAppError(w, err)
		return "", false
	}
	if run.CheckoutID != checkout {
		return invalid("run %s belongs to checkout %s, not %s", run.ID, run.CheckoutID, checkout)
	}
	idx := slices.IndexFunc(run.Tests, func(t evidence.Test) bool { return t.Name == choice.Test })
	if idx < 0 {
		return invalid("run %s has no test %q", run.ID, choice.Test)
	}
	test := run.Tests[idx]
	// A log that cannot be read costs the excerpts, not the request.
	log, _ := h.Runs.Log(run.ID, test.Name)
	var failures []report.Failure
	seen := map[int]bool{}
	for _, n := range choice.Cases {
		if n < 0 || n >= len(test.Cases) {
			return invalid("test %s has %d failed cases; there is no case %d", test.Name, len(test.Cases), n)
		}
		if seen[n] {
			continue
		}
		seen[n] = true
		f := report.Failure{Test: test.Name, Case: test.Cases[n]}
		if c := test.Cases[n]; c.Log != nil {
			f.Log = string(evidence.Lines(log, *c.Log))
		}
		failures = append(failures, f)
	}
	base := "the base branch"
	if run.Base != nil {
		base = run.Base.Branch
	}
	return report.FailureRequest(base, failures), true
}

// joinText puts a person's note before the generated text.
func joinText(note, text string) string {
	if strings.TrimSpace(note) == "" {
		return text
	}
	return strings.TrimRight(note, "\n") + "\n\n" + text
}

// failedCase finds case n of a run's test; the error maps to not_found when
// there is none.
func (h *handler) failedCase(id, test string, n int) (evidence.Case, error) {
	run, err := h.Runs.Run(id)
	if err != nil {
		return evidence.Case{}, err
	}
	for _, t := range run.Tests {
		if t.Name != test {
			continue
		}
		if n >= len(t.Cases) {
			return evidence.Case{}, notFoundf("test %s of run %s has %d failed cases; there is no case %d", test, id, len(t.Cases), n)
		}
		return t.Cases[n], nil
	}
	return evidence.Case{}, notFoundf("run %s has no test %s", id, test)
}
