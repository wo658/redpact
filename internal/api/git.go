package api

import (
	"context"
	"errors"
	"net/http"

	"github.com/wo658/redpact/internal/checkout"
	"github.com/wo658/redpact/internal/config"
	"github.com/wo658/redpact/internal/git"
)

// Repos reads repositories and checkouts through Git (M4).
type Repos interface {
	List(ctx context.Context) ([]checkout.Repo, error)
	Graph(ctx context.Context, id string) (git.Graph, error)
	CommitChanges(ctx context.Context, id, sha string) (git.Changes, error)
	Tree(ctx context.Context, id, sha string) (git.Tree, error)
	File(ctx context.Context, id, sha, path string) (git.File, error)
	CheckoutChanges(ctx context.Context, id string) (git.Changes, error)
	CheckoutTree(ctx context.Context, id string) (git.Tree, error)
	CheckoutFile(ctx context.Context, id, path string) (git.File, error)
	Tests(ctx context.Context, repoID string) (config.Listing, error)
	Projects(ctx context.Context) ([]checkout.Project, error)
	Stack(ctx context.Context, projectID string) (checkout.Stack, error)
	Inbox(ctx context.Context, projectID string) (checkout.Inbox, error)
	Work(ctx context.Context, repoID string) (checkout.Board, error)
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
	case errors.Is(err, checkout.ErrNotFound):
		writeError(w, http.StatusNotFound, "not_found", err.Error())
	case errors.Is(err, checkout.ErrInvalid):
		writeError(w, http.StatusBadRequest, "invalid_request", err.Error())
	case err != nil:
		writeError(w, http.StatusInternalServerError, "internal", err.Error())
	default:
		writeJSON(w, http.StatusOK, v)
	}
}
