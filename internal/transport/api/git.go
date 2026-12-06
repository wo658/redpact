package api

import (
	"context"
	"errors"
	"net/http"

	"github.com/wo658/redpact/internal/app/repos"
	"github.com/wo658/redpact/internal/domain/board"
	"github.com/wo658/redpact/internal/domain/config"
	"github.com/wo658/redpact/internal/domain/history"
	"github.com/wo658/redpact/internal/domain/inbox"
)

// Repos reads repositories and checkouts through Git (M4).
type Repos interface {
	List(ctx context.Context) ([]history.Repo, error)
	Get(ctx context.Context, id string) (history.Repo, error)
	Graph(ctx context.Context, id string) (history.Graph, error)
	CommitChanges(ctx context.Context, id, sha string) (history.Changes, error)
	Tree(ctx context.Context, id, sha string) (history.Tree, error)
	File(ctx context.Context, id, sha, path string) (history.File, error)
	CheckoutGraph(ctx context.Context, id string) ([]history.Commit, error)
	CheckoutChanges(ctx context.Context, id string) (history.Changes, error)
	CheckoutTree(ctx context.Context, id string) (history.Tree, error)
	CheckoutFile(ctx context.Context, id, path string) (history.File, error)
	Tests(ctx context.Context, repoID string) (config.Listing, error)
	Projects(ctx context.Context) ([]history.Project, error)
	Stack(ctx context.Context, projectID string) (history.Stack, error)
	Inbox(ctx context.Context, projectID string) (inbox.Inbox, error)
	Work(ctx context.Context, repoID string) (board.Board, error)
}

func (h *handler) listProjects(w http.ResponseWriter, r *http.Request) {
	v, err := h.Repos.Projects(r.Context())
	writeGit(w, v, err)
}

func (h *handler) projectStack(w http.ResponseWriter, r *http.Request) {
	v, err := h.Repos.Stack(r.Context(), r.PathValue("project"))
	writeGit(w, v, err)
}

func (h *handler) projectInbox(w http.ResponseWriter, r *http.Request) {
	v, err := h.Repos.Inbox(r.Context(), r.PathValue("project"))
	writeGit(w, v, err)
}

func (h *handler) work(w http.ResponseWriter, r *http.Request) {
	v, err := h.Repos.Work(r.Context(), r.PathValue("repo"))
	writeGit(w, v, err)
}

func (h *handler) listRepos(w http.ResponseWriter, r *http.Request) {
	v, err := h.Repos.List(r.Context())
	writeGit(w, v, err)
}

func (h *handler) getRepo(w http.ResponseWriter, r *http.Request) {
	v, err := h.Repos.Get(r.Context(), r.PathValue("repo"))
	writeGit(w, v, err)
}

func (h *handler) repoGraph(w http.ResponseWriter, r *http.Request) {
	v, err := h.Repos.Graph(r.Context(), r.PathValue("repo"))
	writeGit(w, v, err)
}

func (h *handler) commitChanges(w http.ResponseWriter, r *http.Request) {
	v, err := h.Repos.CommitChanges(r.Context(), r.PathValue("repo"), r.PathValue("sha"))
	writeGit(w, v, err)
}

func (h *handler) commitTree(w http.ResponseWriter, r *http.Request) {
	v, err := h.Repos.Tree(r.Context(), r.PathValue("repo"), r.PathValue("sha"))
	writeGit(w, v, err)
}

func (h *handler) commitFile(w http.ResponseWriter, r *http.Request) {
	v, err := h.Repos.File(r.Context(), r.PathValue("repo"), r.PathValue("sha"), r.URL.Query().Get("path"))
	writeGit(w, v, err)
}

func (h *handler) checkoutGraph(w http.ResponseWriter, r *http.Request) {
	v, err := h.Repos.CheckoutGraph(r.Context(), r.PathValue("id"))
	writeGit(w, v, err)
}

func (h *handler) checkoutChanges(w http.ResponseWriter, r *http.Request) {
	v, err := h.Repos.CheckoutChanges(r.Context(), r.PathValue("id"))
	writeGit(w, v, err)
}

func (h *handler) checkoutTree(w http.ResponseWriter, r *http.Request) {
	v, err := h.Repos.CheckoutTree(r.Context(), r.PathValue("id"))
	writeGit(w, v, err)
}

func (h *handler) checkoutFile(w http.ResponseWriter, r *http.Request) {
	v, err := h.Repos.CheckoutFile(r.Context(), r.PathValue("id"), r.URL.Query().Get("path"))
	writeGit(w, v, err)
}

func (h *handler) repoTests(w http.ResponseWriter, r *http.Request) {
	v, err := h.Repos.Tests(r.Context(), r.PathValue("repo"))
	writeGit(w, v, err)
}

// writeGit writes a Repos result or maps its error.
func writeGit(w http.ResponseWriter, v any, err error) {
	switch {
	case errors.Is(err, repos.ErrNotFound):
		writeError(w, http.StatusNotFound, "not_found", err.Error())
	case errors.Is(err, repos.ErrInvalid):
		writeError(w, http.StatusBadRequest, "invalid_request", err.Error())
	case err != nil:
		writeError(w, http.StatusInternalServerError, "internal", err.Error())
	default:
		writeJSON(w, http.StatusOK, v)
	}
}
