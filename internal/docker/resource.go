package docker

import (
	"crypto/sha256"
	"encoding/hex"
)

// Label keys. Every list, stop and removal filters on LabelHome, so two
// data folders on one engine never touch each other's resources.
const (
	LabelHome     = "redpact.home"
	LabelKind     = "redpact.kind"
	LabelProject  = "redpact.project"
	LabelService  = "redpact.service"
	LabelCheckout = "redpact.checkout"
	LabelWorktree = "redpact.worktree"
	LabelRepo     = "redpact.repo"
	// LabelRun marks what lives for one run: the run's containers.
	LabelRun = "redpact.run"
	// LabelKeep marks a worktree's session containers.
	LabelKeep = "redpact.keep"
	// LabelIdle records the workspace session idle timeout.
	LabelIdle = "redpact.idle"
	// LabelSpec is a hash of what a session container was made with; one
	// that differs is made anew.
	LabelSpec = "redpact.spec"
	// LabelBaseApp marks what a repository's base branch app runs with,
	// by the repository's ID, and LabelCommit the commit it runs.
	LabelBaseApp = "redpact.baseapp"
	LabelCommit  = "redpact.commit"
)

// Kinds, the values of LabelKind.
const (
	KindWorkspace       = "workspace"
	KindService         = "service"
	KindCache           = "cache"
	KindSnapshotBuilder = "snapshot-builder"
	KindNetwork         = "network"
	KindBaseApp         = "base-app"
	KindApp             = "app"
)

// Network is the network every container of a data folder joins; home is
// the data folder's ID.
func Network(home string) string { return "redpact-" + home }

// WorkspaceVolume holds a worktree's files and build output.
func WorkspaceVolume(home, checkout string) string {
	return "redpact-" + home + "-" + checkout + "-ws"
}

// WorkspaceContainer is a worktree's session workspace container.
// Containers and volumes have names of their own, so it
// shares the workspace volume's.
func WorkspaceContainer(home, checkout string) string {
	return "redpact-" + home + "-" + checkout + "-ws"
}

// BaseAppContainer runs a repository's app at one commit of its base
// branch; repo is the repository's ID.
func BaseAppContainer(home, repo, commit string) string {
	if len(commit) > 12 {
		commit = commit[:12]
	}
	return "redpact-" + home + "-" + repo + "-base-" + commit
}

// AppContainer runs a repository's app from one worktree's files.
func AppContainer(home, checkout string) string {
	return "redpact-" + home + "-" + checkout + "-app"
}

// CacheVolume holds one dependency cache path that a repository's
// worktrees share; repo is the repository's ID and path the folder in the
// container.
func CacheVolume(home, repo, path string) string {
	sum := sha256.Sum256([]byte(path))
	return "redpact-" + home + "-" + repo + "-cache-" + hex.EncodeToString(sum[:4])
}

// SnapshotBuilderLock names the cross-process lock held by a seed builder.
// The sweep can remove an abandoned builder only after it takes this lock.
func SnapshotBuilderLock(labels map[string]string) string {
	key := "snapshot-builder\x00" + labels[LabelCheckout] + "\x00" + labels[LabelProject] + "\x00" + labels[LabelService]
	sum := sha256.Sum256([]byte(key))
	return hex.EncodeToString(sum[:6])
}
