package api

import (
	"context"
	"net/http"

	"github.com/wo658/redpact/internal/checkout"
)

// WorktreeApps runs a repository's app from the files of the worktree at
// root; *runner.WorktreeApps is one.
type WorktreeApps interface {
	Get(ctx context.Context, root string) (checkout.WorktreeApp, error)
	Start(ctx context.Context, root string) (checkout.WorktreeApp, error)
	Stop(ctx context.Context, root string) (checkout.WorktreeApp, error)
}

// worktreeApp answers with what call does to the app of the checkout the
// path names.
func (h *handler) worktreeApp(call func(WorktreeApps, context.Context, string) (checkout.WorktreeApp, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		c, ok := h.checkoutAt(w, r)
		if !ok {
			return
		}
		if h.WorktreeApps == nil {
			writeJSON(w, http.StatusServiceUnavailable, WorktreeAppOutput{Error: &Problem{Code: "internal", Message: "this runtime cannot run worktree apps"}})
			return
		}
		// A start goes on in the runtime whether or not the client waits.
		app, err := call(h.WorktreeApps, context.WithoutCancel(r.Context()), c.Path)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, WorktreeAppOutput{Error: &Problem{Code: "internal", Message: err.Error()}})
			return
		}
		writeJSON(w, http.StatusOK, WorktreeAppOutput{OK: true, App: &app})
	}
}
