package channel

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func archive(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for name, body := range files {
		if err := tw.WriteHeader(&tar.Header{Name: name, Mode: 0o755, Size: int64(len(body)), Typeflag: tar.TypeReg}); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write([]byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func sum(data []byte) string {
	h := sha256.Sum256(data)
	return hex.EncodeToString(h[:])
}

func serve(t *testing.T, files map[string][]byte) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, ok := files[strings.TrimPrefix(r.URL.Path, "/")]
		if !ok {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write(body)
	}))
	t.Cleanup(srv.Close)
	return srv.URL
}

func TestLatest(t *testing.T) {
	base := serve(t, map[string][]byte{"version.txt": []byte("main-bbb2222\n")})
	got, err := Channel{BaseURL: base, OS: "linux", Arch: "amd64"}.Latest(context.Background())
	if err != nil || got != "main-bbb2222" {
		t.Fatalf("Latest = %q, %v", got, err)
	}
}

func TestLatestMissing(t *testing.T) {
	base := serve(t, map[string][]byte{})
	if _, err := (Channel{BaseURL: base}).Latest(context.Background()); err == nil {
		t.Fatal("Latest succeeded without version.txt")
	}
}

func TestFetch(t *testing.T) {
	good := archive(t, map[string]string{"LICENSE": "MIT", "redpact": "binary"})
	noBinary := archive(t, map[string]string{"LICENSE": "MIT"})
	tests := []struct {
		name    string
		archive []byte
		sums    string
		want    string
		wantErr string
	}{
		{name: "checked binary", archive: good, sums: sum(good) + "  redpact_linux_amd64.tar.gz\n", want: "binary"},
		{name: "checksum mismatch", archive: good, sums: sum([]byte("x")) + "  redpact_linux_amd64.tar.gz\n", wantErr: "checksum"},
		{name: "no checksum entry", archive: good, sums: sum(good) + "  redpact_darwin_arm64.tar.gz\n", wantErr: "no entry"},
		{name: "no binary in archive", archive: noBinary, sums: sum(noBinary) + "  redpact_linux_amd64.tar.gz\n", wantErr: "no redpact"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			base := serve(t, map[string][]byte{
				"redpact_linux_amd64.tar.gz": tt.archive,
				"checksums.txt":              []byte(tt.sums),
			})
			got, err := Channel{BaseURL: base, OS: "linux", Arch: "amd64"}.Fetch(context.Background())
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("err = %v, want one about %q", err, tt.wantErr)
				}
				return
			}
			if err != nil || string(got) != tt.want {
				t.Fatalf("Fetch = %q, %v", got, err)
			}
		})
	}
}

func TestReplaceFollowsLinks(t *testing.T) {
	dir := t.TempDir()
	real := filepath.Join(dir, "redpact")
	if err := os.WriteFile(real, []byte("old"), 0o755); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "link")
	if err := os.Symlink(real, link); err != nil {
		t.Fatal(err)
	}
	if err := (Executable{Path: link}).Replace([]byte("new")); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(real)
	if err != nil || string(got) != "new" {
		t.Fatalf("binary = %q, %v", got, err)
	}
	info, err := os.Stat(real)
	if err != nil || info.Mode().Perm() != 0o755 {
		t.Fatalf("mode = %v, %v", info.Mode(), err)
	}
	if fi, err := os.Lstat(link); err != nil || fi.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("the link was replaced instead of its target")
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 2 {
		t.Fatalf("left %d files, want only the binary and the link", len(entries))
	}
}
