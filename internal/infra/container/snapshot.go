package container

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/wo658/redpact/internal/domain/resource"
	"github.com/wo658/redpact/internal/infra/disk"
)

// Snapshot seeds one anonymous volume of a newly created service.
type Snapshot struct {
	Run     string `json:"-"`
	Volume  string
	Script  []byte
	Ready   []string
	Cache   string
	Private bool
}

func (d Docker) snapshotImage(ctx context.Context, image string) (string, error) {
	id, err := d.run(ctx, "image", "inspect", "-f", "{{.Id}}", image)
	if err != nil {
		if _, pullErr := d.run(ctx, "pull", image); pullErr != nil {
			return "", pullErr
		}
		id, err = d.run(ctx, "image", "inspect", "-f", "{{.Id}}", image)
	}
	return strings.TrimSpace(string(id)), err
}

func (d Docker) restore(ctx context.Context, target string, s Spec) error {
	seed := s.Snapshot
	dir := filepath.Join(d.SnapshotDir, seed.Cache)
	unlock, err := (disk.FS{}).Lock(dir + ".lock")
	if err != nil {
		return err
	}
	defer unlock()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	// The lock excludes all other readers and writers of this service.
	if err := clearArchives(dir, ".building-*", ""); err != nil {
		return err
	}
	if seed.Private {
		return d.privateSnapshot(ctx, target, s, dir)
	}
	// The checkout, published ports and run ID do not describe the data.
	data, err := json.Marshal(struct {
		Image   string
		Command []string
		Env     map[string]string
		Seed    *Snapshot
	}{s.Image, s.Command, s.Env, seed})
	if err != nil {
		return err
	}
	key := fmt.Sprintf("%x.tar", sha256.Sum256(data))
	path := filepath.Join(dir, key)
	file, err := os.Open(path)
	building := errors.Is(err, os.ErrNotExist)
	if building {
		file, err = d.prepareArchive(ctx, s, dir)
		if err != nil {
			return err
		}
		defer func() { _ = file.Close() }()
		defer func() { _ = os.Remove(file.Name()) }()
	} else if err != nil {
		return err
	} else {
		defer func() { _ = file.Close() }()
	}
	if err := d.unpack(ctx, target, s, file); err != nil {
		return err
	}
	if building {
		if err := file.Sync(); err != nil {
			return err
		}
		if err := os.Rename(file.Name(), path); err != nil {
			return err
		}
	}
	// One successful fingerprint per service is enough. All readers use the lock.
	return clearArchives(dir, "*.tar", path)
}

func clearArchives(dir, pattern, keep string) error {
	names, err := filepath.Glob(filepath.Join(dir, pattern))
	if err != nil {
		return err
	}
	for _, name := range names {
		if name != keep {
			if err := os.Remove(name); err != nil {
				return err
			}
		}
	}
	return nil
}

func (d Docker) privateSnapshot(ctx context.Context, target string, s Spec, dir string) error {
	f, err := d.prepareArchive(ctx, s, dir)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close(); _ = os.Remove(f.Name()) }()
	return d.unpack(ctx, target, s, f)
}

// prepareArchive captures a cleanly stopped database. Tests never connect to
// the builder, and a failed preparation cannot publish a partial archive.
func (d Docker) prepareArchive(ctx context.Context, s Spec, dir string) (*os.File, error) {
	seed := s.Snapshot
	if d.LockBuilder != nil {
		unlock, err := d.LockBuilder(resource.SnapshotBuilderLock(s.Labels))
		if err != nil {
			return nil, err
		}
		defer unlock()
	}
	args := []string{"create", "--network", "none", "--volume", seed.Volume, "--label", resource.LabelKind + "=" + resource.KindSnapshotBuilder}
	if seed.Run != "" {
		args = append(args, "--label", resource.LabelRun+"="+seed.Run)
	}
	for _, key := range []string{resource.LabelHome, resource.LabelProject, resource.LabelService, resource.LabelCheckout, resource.LabelWorktree} {
		if v := s.Labels[key]; v != "" {
			args = append(args, "--label", key+"="+v)
		}
	}
	for _, key := range sorted(s.Env) {
		args = append(args, "-e", key+"="+s.Env[key])
	}
	args = append(args, "--", s.Image)
	out, err := d.run(ctx, append(args, s.Command...)...)
	if err != nil {
		return nil, err
	}
	id := strings.TrimSpace(string(out))
	defer func() { _ = d.Remove(context.WithoutCancel(ctx), id) }()
	if _, err = d.run(ctx, "start", id); err != nil {
		return nil, err
	}
	if err := d.seedReady(ctx, id, seed.Ready); err != nil {
		return nil, err
	}
	prepareCtx, cancel := context.WithTimeout(ctx, 30*time.Minute)
	defer cancel()
	if _, err := docker(prepareCtx, bytes.NewReader(seed.Script), io.Discard, "exec", "-i", id, "sh", "-eu"); err != nil {
		return nil, fmt.Errorf("prepare service data: %w", err)
	}
	if err := d.StopContainer(ctx, id); err != nil {
		return nil, err
	}
	code, err := d.run(ctx, "inspect", "-f", "{{.State.ExitCode}}", id)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(string(code)) != "0" {
		return nil, fmt.Errorf("snapshot service exited %s during shutdown", strings.TrimSpace(string(code)))
	}
	f, err := os.CreateTemp(dir, ".building-*")
	if err != nil {
		return nil, err
	}
	_, err = docker(ctx, nil, f, "run", "--rm", "--network", "none", "--user", "0", "--volumes-from", id+":ro", "--entrypoint", "tar", s.Image, "-cpf", "-", "-C", seed.Volume, ".")
	if err == nil {
		_, err = f.Seek(0, io.SeekStart)
	}
	if err != nil {
		_ = f.Close()
		_ = os.Remove(f.Name())
		return nil, err
	}
	return f, nil
}

func (d Docker) seedReady(ctx context.Context, id string, ready []string) error {
	if len(ready) == 0 {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	tick := time.NewTicker(200 * time.Millisecond)
	defer tick.Stop()
	for {
		code, err := d.Exec(ctx, id, ready)
		if err == nil && code == 0 {
			return nil
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("snapshot readiness: %w", ctx.Err())
		case <-tick.C:
		}
	}
}

func (d Docker) unpack(ctx context.Context, id string, s Spec, archive io.Reader) error {
	_, err := docker(ctx, archive, io.Discard, "run", "--rm", "-i", "--network", "none", "--user", "0", "--volumes-from", id, "--entrypoint", "tar", s.Image, "-xpf", "-", "-C", s.Snapshot.Volume)
	return err
}
