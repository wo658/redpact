package git

import (
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"time"
)

// fingerprint is the stat of everything in a repository's common git
// folder that changes when a branch, a HEAD or the list of worktrees does.
type fingerprint struct {
	stamps []stamp
	// latest is the newest modification time among them.
	latest time.Time
}

// stamp is one path's stat; a missing path has a zero stamp, so its
// appearing shows.
type stamp struct {
	path  string
	mod   int64
	size  int64
	inode uint64
}

func (f fingerprint) equal(o fingerprint) bool {
	return slices.Equal(f.stamps, o.stamps)
}

// fingerprintOf stats the folders git renames a lock file into whenever a
// ref, a HEAD or a worktree changes: the common folder itself (HEAD and
// packed-refs live there), every folder under refs/heads, refs/remotes and
// refs/tags (a branch with a slash lives in a subfolder, and only that
// folder changes), each worktree's folder and HEAD, and a reftable
// repository's tables, and the config that holds the chosen base branch. Files the folders already cover are stated too, so
// an in-place rewrite shows by size or inode.
func fingerprintOf(common string) (fingerprint, error) {
	var f fingerprint
	add := func(path string, info fs.FileInfo) {
		s := stamp{path: path}
		if info != nil {
			s.mod, s.size, s.inode = info.ModTime().UnixNano(), info.Size(), inodeOf(info)
			if info.ModTime().After(f.latest) {
				f.latest = info.ModTime()
			}
		}
		f.stamps = append(f.stamps, s)
	}
	stat := func(path string) {
		info, err := os.Lstat(path)
		if err != nil {
			info = nil
		}
		add(path, info)
	}
	info, err := os.Lstat(common)
	if err != nil {
		return fingerprint{}, err
	}
	add(common, info)
	for _, name := range []string{"HEAD", "config", "packed-refs", "refs", "reftable", "reftable/tables.list"} {
		stat(filepath.Join(common, name))
	}
	for _, name := range []string{"refs/heads", "refs/remotes", "refs/tags"} {
		root := filepath.Join(common, name)
		// A folder that is missing, or goes while it is read, is stated as
		// missing; the next fingerprint differs if it comes back.
		_ = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				add(path, nil)
				return nil
			}
			if !d.IsDir() {
				return nil
			}
			info, err := d.Info()
			if err != nil {
				info = nil
			}
			add(path, info)
			return nil
		})
	}
	worktrees := filepath.Join(common, "worktrees")
	stat(worktrees)
	entries, _ := os.ReadDir(worktrees)
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		dir := filepath.Join(worktrees, e.Name())
		stat(dir)
		stat(filepath.Join(dir, "HEAD"))
	}
	return f, nil
}
