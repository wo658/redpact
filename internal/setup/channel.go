package setup

import (
	"archive/tar"
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

// LatestURL is the folder of the newest release; GitHub leaves prereleases
// out of it. .github/workflows/release.yml publishes each release with the file
// names install.sh reads, version.txt among them.
const LatestURL = "https://github.com/wo658/redpact/releases/latest/download"

// EdgeURL is the folder of the rolling edge prerelease, the newest build of
// main, which .github/workflows/ci.yml replaces on every push that needs one.
const EdgeURL = "https://github.com/wo658/redpact/releases/download/edge"

// maxDownload bounds what is read from the network; a build is about 30 MB.
const maxDownload = 256 << 20

// Channel is a folder of published files: version.txt, checksums.txt and
// one redpact_<os>_<arch>.tar.gz per system.
type Channel struct {
	BaseURL string
	OS      string
	Arch    string
	Client  *http.Client
}

// Latest returns the version of the build the folder holds.
func (c Channel) Latest(ctx context.Context) (string, error) {
	data, err := c.get(ctx, "version.txt")
	if err != nil {
		return "", err
	}
	v := strings.TrimSpace(string(data))
	if v == "" {
		return "", errors.New("version.txt is empty")
	}
	return v, nil
}

// Fetch downloads this system's archive, checks it against checksums.txt
// and returns the redpact binary inside.
func (c Channel) Fetch(ctx context.Context) ([]byte, error) {
	name := fmt.Sprintf("redpact_%s_%s.tar.gz", c.OS, c.Arch)
	sums, err := c.get(ctx, "checksums.txt")
	if err != nil {
		return nil, err
	}
	want, err := checksum(sums, name)
	if err != nil {
		return nil, err
	}
	data, err := c.get(ctx, name)
	if err != nil {
		return nil, err
	}
	got := sha256.Sum256(data)
	if hex.EncodeToString(got[:]) != want {
		// The build may have been republished between the two downloads.
		return nil, fmt.Errorf("checksum mismatch for %s; try again", name)
	}
	return binary(data)
}

func (c Channel) get(ctx context.Context, name string) ([]byte, error) {
	url := strings.TrimSuffix(c.BaseURL, "/") + "/" + name
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	client := c.Client
	if client == nil {
		client = http.DefaultClient
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("download %s: %w", url, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("download %s: %s", url, resp.Status)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxDownload))
	if err != nil {
		return nil, fmt.Errorf("download %s: %w", url, err)
	}
	return data, nil
}

// checksum finds name's line in a sha256sum listing.
func checksum(sums []byte, name string) (string, error) {
	sc := bufio.NewScanner(bytes.NewReader(sums))
	for sc.Scan() {
		fields := strings.Fields(sc.Text())
		if len(fields) == 2 && fields[1] == name {
			return fields[0], nil
		}
	}
	return "", fmt.Errorf("checksums.txt has no entry for %s", name)
}

func binary(archive []byte) ([]byte, error) {
	gz, err := gzip.NewReader(bytes.NewReader(archive))
	if err != nil {
		return nil, err
	}
	tr := tar.NewReader(gz)
	for {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return nil, errors.New("the archive has no redpact binary")
		}
		if err != nil {
			return nil, err
		}
		if hdr.Typeflag == tar.TypeReg && hdr.Name == "redpact" {
			return io.ReadAll(io.LimitReader(tr, maxDownload))
		}
	}
}

// Executable is the redpact binary at Path, usually os.Executable.
type Executable struct {
	Path string
}

// Replace writes data next to the binary and renames it over the binary,
// so a running redpact keeps its old file and nothing sees half a binary.
func (e Executable) Replace(data []byte) error {
	path, err := filepath.EvalSymlinks(e.Path)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".redpact-update-*")
	if err != nil {
		return fmt.Errorf("cannot write next to %s: %w", path, err)
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Chmod(0o755); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}
