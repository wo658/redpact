package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"github.com/wo658/redpact/internal/checkout"
	"github.com/wo658/redpact/internal/config"
	"github.com/wo658/redpact/internal/evidence"
	"github.com/wo658/redpact/internal/git"
)

// Repos reads repositories and checkouts through Git (M4).
type Repos interface {
	List(ctx context.Context) ([]checkout.Repo, error)
	Graph(ctx context.Context, id string) (git.Graph, error)
	CommitChanges(ctx context.Context, id, sha string) (git.Changes, error)
	ResolutionChanges(ctx context.Context, id, sha string) (git.Changes, error)
	Tree(ctx context.Context, id, sha string) (git.Tree, error)
	File(ctx context.Context, id, sha, path string) (git.File, error)
	Image(ctx context.Context, id, blob string) ([]byte, error)
	CheckoutChanges(ctx context.Context, id string) (git.Changes, error)
	CheckoutTree(ctx context.Context, id string) (git.Tree, error)
	CheckoutFile(ctx context.Context, id, path string) (git.File, error)
	Tests(ctx context.Context, repoID string) (config.Listing, error)
	Projects(ctx context.Context) ([]checkout.Project, error)
	Stack(ctx context.Context, projectID string) (checkout.Stack, error)
	Inbox(ctx context.Context, projectID string) (checkout.Inbox, error)
	Work(ctx context.Context, repoID string) (checkout.Board, error)
	Base(ctx context.Context, repoID string) (checkout.BaseChoice, error)
	SetBase(ctx context.Context, repoID, branch string) (checkout.BaseChoice, error)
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
	scope := r.URL.Query().Get("scope")
	if scope != "" && scope != "all" && scope != "unmerged" {
		writeError(w, http.StatusBadRequest, "invalid_request", "unknown inbox scope")
		return
	}
	v, err := h.Repos.Inbox(r.Context(), r.PathValue("project"))
	if err == nil && scope == "unmerged" {
		v = v.Unmerged()
	}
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

// commitResolution is what a merge commit wrote over what Git merges alone.
func (h *handler) commitResolution(w http.ResponseWriter, r *http.Request) {
	v, err := h.Repos.ResolutionChanges(r.Context(), r.PathValue("repo"), r.PathValue("sha"))
	writeGit(w, v, err)
}

func (h *handler) commitTree(w http.ResponseWriter, r *http.Request) {
	v, err := h.Repos.Tree(r.Context(), r.PathValue("repo"), r.PathValue("sha"))
	writeGit(w, v, err)
}

func (h *handler) commitFile(w http.ResponseWriter, r *http.Request) {
	v, err := h.Repos.File(r.Context(), r.PathValue("repo"), r.PathValue("sha"), r.PathValue("path"))
	writeGit(w, v, err)
}

// repoImage serves a picture a branch may have brought in, which Redpact did
// not write: the CSP and nosniff keep its address from acting as a page.
func (h *handler) repoImage(w http.ResponseWriter, r *http.Request) {
	data, err := h.Repos.Image(r.Context(), r.PathValue("repo"), r.PathValue("blob"))
	if err != nil {
		writeGit(w, nil, err)
		return
	}
	head := w.Header()
	head.Set("Content-Type", git.ImageType(data))
	head.Set("X-Content-Type-Options", "nosniff")
	head.Set("Content-Security-Policy", "sandbox; default-src 'none'")
	head.Set("Cross-Origin-Resource-Policy", "same-origin")
	// A blob ID names its bytes, so they never change.
	head.Set("Cache-Control", "private, max-age=31536000, immutable")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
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
	v, err := h.Repos.CheckoutFile(r.Context(), r.PathValue("id"), r.PathValue("path"))
	writeGit(w, v, err)
}

func (h *handler) repoTests(w http.ResponseWriter, r *http.Request) {
	v, err := h.Repos.Tests(r.Context(), r.PathValue("repo"))
	writeGit(w, v, err)
}

func (h *handler) repoBase(w http.ResponseWriter, r *http.Request) {
	v, err := h.Repos.Base(r.Context(), r.PathValue("repo"))
	writeGit(w, v, err)
}

func (h *handler) setRepoBase(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Branch string `json:"branch"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&req); err != nil || req.Branch == "" {
		writeError(w, http.StatusBadRequest, "invalid_request", "the request must be a JSON object with branch")
		return
	}
	h.changeBase(w, r, req.Branch)
}

func (h *handler) clearRepoBase(w http.ResponseWriter, r *http.Request) {
	h.changeBase(w, r, "")
}

// changeBase picks or clears a repository's base. Every checkout of the
// repository now compares with another branch, so the change is told as a
// moved shared ref: caches drop it and the web reads again.
func (h *handler) changeBase(w http.ResponseWriter, r *http.Request, branch string) {
	v, err := h.Repos.SetBase(r.Context(), r.PathValue("repo"), branch)
	if err == nil && h.Events != nil {
		h.Events.Publish(evidence.Event{Type: evidence.CheckoutChanged, At: h.Now().UTC()})
	}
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
