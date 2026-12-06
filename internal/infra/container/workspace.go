package container

import (
	"archive/tar"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strings"

	"github.com/wo658/redpact/internal/domain/mirror"
)

// Workspace is a workspace volume, reached through a running container
// that mounts it at Dir (decision 0028). The container's image needs sh,
// cat, rm, xargs and tar, as every common base image has.
type Workspace struct {
	ID  string
	Dir string
}

func (w Workspace) marker() string { return path.Join(w.Dir, mirror.Marker) }

// Marker returns the tree the volume was last synced to, "" when none.
func (w Workspace) Marker(ctx context.Context) (string, error) {
	out, err := w.exec(ctx, nil, "sh", "-c", `cat -- "$1" 2>/dev/null || true`, "sh", w.marker())
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}

// Delete removes paths, relative to Dir. A path that is already gone is
// no error.
func (w Workspace) Delete(ctx context.Context, paths []string) error {
	var list bytes.Buffer
	for _, p := range paths {
		list.WriteString(p)
		list.WriteByte(0)
	}
	// Paths go through stdin, so no list is too long for one command.
	_, err := w.exec(ctx, &list, "sh", "-c", `cd -- "$1" && xargs -0 rm -rf --`, "sh", w.Dir)
	return err
}

// Copy copies paths from the folder root into Dir, keeping file modes and
// symlinks. A path that no longer exists is skipped: it was deleted after
// the tree was taken, and the next sync deletes it.
func (w Workspace) Copy(ctx context.Context, root string, paths []string) error {
	if err := w.clearFolders(ctx, root, paths); err != nil {
		return err
	}
	r, wr := io.Pipe()
	go func() { wr.CloseWithError(writeTar(wr, root, paths)) }()
	// -o leaves files to the user the command runs as, not the host's IDs.
	_, err := w.exec(ctx, r, "tar", "-x", "-o", "-f", "-", "-C", w.Dir)
	_ = r.Close()
	return err
}

// clearFolders makes way for the copy where the volume and the host
// disagree on what a path is. tar refuses to write a file over a folder or
// into a file where the host has a folder, and what is in the way (build
// output, a test's file) would stall the sync on every run. Folders are
// removed where the host has a file or link, and anything but a folder is
// removed where the host has a folder above a copied path.
func (w Workspace) clearFolders(ctx context.Context, root string, paths []string) error {
	// Each entry says what the host has there: d: a folder above a copied
	// path, f: a file or link. xargs may split the list over several shells.
	var list bytes.Buffer
	seen := map[string]bool{}
	for _, p := range paths {
		info, err := os.Lstat(filepath.Join(root, filepath.FromSlash(p)))
		if err != nil {
			continue
		}
		for d := path.Dir(p); d != "." && !seen[d]; d = path.Dir(d) {
			seen[d] = true
			list.WriteString("d:" + d + "\x00")
		}
		if !info.IsDir() {
			list.WriteString("f:" + p + "\x00")
		}
	}
	if list.Len() == 0 {
		return nil
	}
	script := `cd -- "$1" && xargs -0 sh -c '
for e; do
  p=${e#?:}
  case $e in
  d:*) if [ -L "$p" ] || { [ -e "$p" ] && [ ! -d "$p" ]; }; then rm -f -- "$p"; fi ;;
  f:*) if [ -d "$p" ] && [ ! -L "$p" ]; then rm -rf -- "$p"; fi ;;
  esac
done' sh`
	_, err := w.exec(ctx, &list, "sh", "-c", script, "sh", w.Dir)
	return err
}

// SetMarker records the tree the volume now holds.
func (w Workspace) SetMarker(ctx context.Context, tree string) error {
	_, err := w.exec(ctx, strings.NewReader(tree+"\n"), "sh", "-c", `cat > "$1"`, "sh", w.marker())
	return err
}

func (w Workspace) exec(ctx context.Context, stdin io.Reader, cmd ...string) ([]byte, error) {
	args := []string{"exec"}
	if stdin != nil {
		args = append(args, "-i")
	}
	c := exec.CommandContext(ctx, "docker", append(append(args, w.ID), cmd...)...)
	c.Stdin = stdin
	var stdout, stderr bytes.Buffer
	c.Stdout, c.Stderr = &stdout, &stderr
	if err := c.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		return nil, fmt.Errorf("docker exec %s: %s: %w", cmd[0], msg, err)
	}
	return stdout.Bytes(), nil
}

func writeTar(out io.Writer, root string, paths []string) error {
	tw := tar.NewWriter(out)
	for _, p := range paths {
		full := filepath.Join(root, filepath.FromSlash(p))
		info, err := os.Lstat(full)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		if !info.IsDir() {
			if err := addEntry(tw, full, p, info); err != nil {
				return err
			}
			continue
		}
		// A folder is a submodule: it goes whole.
		err = filepath.WalkDir(full, func(file string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			rel, err := filepath.Rel(root, file)
			if err != nil {
				return err
			}
			fi, err := d.Info()
			if err != nil {
				return err
			}
			return addEntry(tw, file, filepath.ToSlash(rel), fi)
		})
		if err != nil {
			return err
		}
	}
	return tw.Close()
}

func addEntry(tw *tar.Writer, file, name string, info fs.FileInfo) error {
	link := ""
	if info.Mode()&fs.ModeSymlink != 0 {
		var err error
		if link, err = os.Readlink(file); err != nil {
			return err
		}
	}
	hdr, err := tar.FileInfoHeader(info, link)
	if err != nil {
		return err
	}
	hdr.Name = name
	if info.IsDir() {
		hdr.Name += "/"
	}
	hdr.Uid, hdr.Gid, hdr.Uname, hdr.Gname = 0, 0, "", ""
	if err := tw.WriteHeader(hdr); err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return nil
	}
	f, err := os.Open(file)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = io.Copy(tw, f)
	return err
}
