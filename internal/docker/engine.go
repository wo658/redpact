package docker

import (
	"archive/tar"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strings"
)

// IdleSpec is a container that waits for commands.
type IdleSpec struct {
	// Name names the container; empty picks a random one.
	Name    string
	Image   string
	Network string
	// Volumes maps a volume name to where it is mounted.
	Volumes map[string]string
	Labels  map[string]string
	// Docker mounts the engine's socket.
	Docker bool
}

// Engine runs a run's workspace container through the docker command.
type Engine struct{}

// idle keeps the container up until it is told to stop, and stops at once
// when it is.
const idle = `trap 'exit 0' TERM INT; while :; do sleep 3600 & wait $!; done`

// EnsureNetwork creates the network unless it exists.
func (Engine) EnsureNetwork(ctx context.Context, name string, labels map[string]string) error {
	if _, err := docker(ctx, nil, nil, "network", "inspect", "--format", "{{.Name}}", name); err == nil {
		return nil
	}
	args := append([]string{"network", "create"}, labelArgs(labels)...)
	_, err := docker(ctx, nil, nil, append(args, name)...)
	// Another run may have created it meanwhile.
	if err != nil && strings.Contains(err.Error(), "already exists") {
		return nil
	}
	return err
}

// EnsureVolume creates the volume unless it exists; creating an existing
// volume is no error to docker.
func (Engine) EnsureVolume(ctx context.Context, name string, labels map[string]string) error {
	args := append([]string{"volume", "create"}, labelArgs(labels)...)
	_, err := docker(ctx, nil, nil, append(args, name)...)
	return err
}

// RemoveVolume removes a volume; one that does not exist is no error.
func (Engine) RemoveVolume(ctx context.Context, name string) error {
	_, err := docker(ctx, nil, nil, "volume", "rm", "-f", name)
	return err
}

// StartIdle starts the container. When docker created it but could not
// start it, the returned ID still names it for removal.
func (Engine) StartIdle(ctx context.Context, spec IdleSpec) (string, error) {
	name := spec.Name
	if name == "" {
		name = randomName()
	}
	args := []string{"create", "--name", name, "--entrypoint", "sh"}
	if spec.Network != "" {
		args = append(args, "--network", spec.Network)
	}
	args = append(args, labelArgs(spec.Labels)...)
	for _, vol := range sorted(spec.Volumes) {
		args = append(args, "--mount", "type=volume,source="+vol+",target="+spec.Volumes[vol])
	}
	if spec.Docker {
		args = append(args, "--mount", "type=bind,source=/var/run/docker.sock,target=/var/run/docker.sock")
	}
	args = append(args, "--", spec.Image, "-c", idle)
	out, err := docker(ctx, nil, nil, args...)
	if err != nil {
		return "", err
	}
	id := strings.TrimSpace(string(out))
	if _, err := docker(ctx, nil, nil, "start", id); err != nil {
		return id, err
	}
	return id, nil
}

// Exec runs line with sh in dir and returns its exit code. env reaches
// the command as export lines on stdin, so it shows neither in the host's
// process list nor in the docker client's own environment, where a test's
// DOCKER_HOST or HOME would redirect the client. A missing dir, or a
// container that is no longer running, is an error rather than an exit
// code the test would be blamed for.
func (Engine) Exec(ctx context.Context, id, dir string, env []string, line string, out io.Writer) (int, error) {
	if _, err := docker(ctx, nil, nil, "exec", id, "sh", "-c", `test -d "$1"`, "sh", dir); err != nil {
		if running(ctx, id) {
			return -1, fmt.Errorf("folder %s is not in the workspace; a folder holding only ignored files is not copied", dir)
		}
		return -1, fmt.Errorf("the workspace container is not running: %w", err)
	}
	cmd := exec.CommandContext(ctx, "docker", "exec", "-i", "-w", dir, id, "sh", "-c", `eval "$(cat)"`, "sh", line)
	cmd.Stdin = strings.NewReader(launch(env))
	cmd.Stdout, cmd.Stderr = out, out
	err := cmd.Run()
	var exit *exec.ExitError
	if errors.As(err, &exit) && ctx.Err() == nil {
		// docker exits non-zero itself when the container went away.
		if !running(context.WithoutCancel(ctx), id) {
			return -1, fmt.Errorf("the workspace container stopped while the command ran (exit %d)", exit.ExitCode())
		}
		return exit.ExitCode(), nil
	}
	if err != nil {
		return -1, err
	}
	return 0, nil
}

// launch writes the sh line that starts the command, in $1, through env
// with every variable as an argument, so names sh cannot set, such as
// spring.profiles.active, still reach it.
func launch(env []string) string {
	var b strings.Builder
	b.WriteString("exec env")
	for _, kv := range env {
		if name, _, ok := strings.Cut(kv, "="); !ok || name == "" {
			continue
		}
		b.WriteString(" '" + strings.ReplaceAll(kv, "'", `'\''`) + "'")
	}
	b.WriteString(` sh -c "$1"`)
	return b.String()
}

func running(ctx context.Context, id string) bool {
	out, err := docker(ctx, nil, nil, "inspect", "-f", "{{.State.Running}}", id)
	return err == nil && strings.TrimSpace(string(out)) == "true"
}

// CopyOut copies the files under dir that match glob into into. It copies
// the folder named by the glob's leading part without wildcards, so a
// result folder comes out whole and the reader picks the files; a glob
// with a wildcard in its first part is expanded by sh, one level deep.
func (Engine) CopyOut(ctx context.Context, id, dir, glob, into string) error {
	prefix := staticPrefix(glob)
	script := `cd "$1" 2>/dev/null || exit 0; [ -e "$2" ] || exit 0; exec tar -c -f - -- "$2"`
	target := prefix
	switch {
	case prefix == "" && strings.Contains(glob, "**"):
		// find's -path lets * cross folders, so with each **/ made * it
		// takes every file the glob can match and some more; the reader
		// on the host applies the glob itself.
		script = `cd "$1" 2>/dev/null || exit 0; l=$(mktemp) || exit 1; find . -type f -path "$2" > "$l"; ` +
			`v=; tar --version 2>/dev/null | grep -q GNU && v=--verbatim-files-from; ` +
			`if [ -s "$l" ]; then tar -c -f - $v -T "$l"; s=$?; else s=0; fi; rm -f "$l"; exit $s`
		target = "./" + strings.ReplaceAll(strings.ReplaceAll(glob, "**/", "*"), "**", "*")
	case prefix == "":
		script = `cd "$1" 2>/dev/null || exit 0; set -- $2; [ -e "$1" ] || exit 0; exec tar -c -f - -- "$@"`
		target = glob
	}
	var stdout bytes.Buffer
	if _, err := docker(ctx, nil, &stdout, "exec", id, "sh", "-c", script, "sh", dir, target); err != nil {
		return err
	}
	if stdout.Len() == 0 {
		return nil
	}
	return extract(&stdout, into)
}

// Restart stops whatever still runs in the container.
func (Engine) Restart(ctx context.Context, id string) error {
	_, err := docker(ctx, nil, nil, "restart", "-t", "1", id)
	return err
}

// Found is a container looked up by name.
type Found struct {
	Labels  map[string]string
	ID      string
	Running bool
	// Spec is its redpact.spec label.
	Spec string
}

// Find looks a container up by its exact name.
func (Engine) Find(ctx context.Context, name string) (Found, bool, error) {
	out, err := docker(ctx, nil, nil, "container", "inspect", "-f",
		`{{.Id}} {{.State.Running}} {{json .Config.Labels}}`, name)
	if err != nil {
		if strings.Contains(err.Error(), "No such container") || strings.Contains(err.Error(), "No such object") {
			return Found{}, false, nil
		}
		return Found{}, false, err
	}
	f := strings.SplitN(strings.TrimSpace(string(out)), " ", 3)
	if len(f) != 3 {
		return Found{}, false, fmt.Errorf("docker inspect %s: unexpected output %q", name, out)
	}
	found := Found{ID: f[0], Running: f[1] == "true"}
	if err := json.Unmarshal([]byte(f[2]), &found.Labels); err != nil {
		return Found{}, false, fmt.Errorf("docker inspect %s labels: %w", name, err)
	}
	found.Spec = found.Labels["redpact.spec"]
	return found, true, nil
}

// Start starts a stopped container.
func (Engine) Start(ctx context.Context, id string) error {
	_, err := docker(ctx, nil, nil, "start", id)
	return err
}

// Remove removes the container and its anonymous volumes; named volumes
// stay.
func (Engine) Remove(ctx context.Context, id string) error {
	_, err := docker(ctx, nil, nil, "rm", "-f", "-v", id)
	return err
}

// Volume is the workspace volume as the container id mounts it.
// ContainerIDs lists the containers carrying every given label.
func (Engine) ContainerIDs(ctx context.Context, labels map[string]string) ([]string, error) {
	cs, err := (Docker{}).Containers(ctx, labels)
	if err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(cs))
	for _, c := range cs {
		ids = append(ids, c.ID)
	}
	return ids, nil
}

func (Engine) Volume(id, dir string) Workspace { return Workspace{ID: id, Dir: dir} }

// staticPrefix is the leading part of a glob without wildcards.
func staticPrefix(glob string) string {
	var parts []string
	for _, p := range strings.Split(glob, "/") {
		if strings.ContainsAny(p, `*?[{\`) {
			break
		}
		parts = append(parts, p)
	}
	return path.Join(parts...)
}

func labelArgs(labels map[string]string) []string {
	var args []string
	for _, k := range sorted(labels) {
		args = append(args, "--label", k+"="+labels[k])
	}
	return args
}

func docker(ctx context.Context, stdin io.Reader, stdout io.Writer, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, "docker", args...)
	cmd.Stdin = stdin
	var buf, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &buf, &stderr
	if stdout != nil {
		cmd.Stdout = stdout
	}
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		return nil, fmt.Errorf("docker %s: %s: %w", args[0], msg, err)
	}
	return buf.Bytes(), nil
}

// extract writes a tar stream's files into dir, keeping their times.
// Entries that would land outside dir are refused.
func extract(r io.Reader, dir string) error {
	tr := tar.NewReader(r)
	for {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		name := path.Clean(hdr.Name)
		if !filepath.IsLocal(name) {
			return fmt.Errorf("result file %q is outside its folder", hdr.Name)
		}
		target := filepath.Join(dir, filepath.FromSlash(name))
		switch hdr.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(target, 0o755); err != nil {
				return err
			}
		case tar.TypeReg:
			if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
				return err
			}
			f, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
			if err != nil {
				return err
			}
			_, err = io.Copy(f, tr)
			if cerr := f.Close(); err == nil {
				err = cerr
			}
			if err != nil {
				return err
			}
			if err := os.Chtimes(target, hdr.ModTime, hdr.ModTime); err != nil {
				return err
			}
		}
	}
}
