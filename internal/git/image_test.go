package git

import (
	"bytes"
	"strings"
	"testing"
)

const (
	pngHead = "\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR"
	gifHead = "GIF89a\x01\x01"
)

func TestImageType(t *testing.T) {
	tests := []struct {
		name, data, want string
	}{
		{"png", pngHead, "image/png"},
		{"jpeg", "\xff\xd8\xff\xe0\x00\x10JFIF", "image/jpeg"},
		{"gif", gifHead, "image/gif"},
		{"webp", "RIFF\x10\x00\x00\x00WEBPVP8 ", "image/webp"},
		{"avif", "\x00\x00\x00\x1cftypavif\x00\x00\x00\x00", "image/avif"},
		{"ico", "\x00\x00\x01\x00\x01\x00", "image/x-icon"},
		{"bmp", "BM\x10\x00\x00\x00", "image/bmp"},
		{"text that starts like a bmp", "BMW drives\n", ""},
		{"svg can carry scripts", `<svg xmlns="http://www.w3.org/2000/svg"></svg>`, ""},
		{"html", "<!doctype html>", ""},
		{"other binary", "x\x00y", ""},
		{"empty", "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := ImageType([]byte(tt.data)); got != tt.want {
				t.Fatalf("ImageType = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestImageChanges(t *testing.T) {
	repo := t.TempDir()
	gitRun(t, repo, "init", "-q", "-b", "main")
	// Past MaxFileBytes: the size and the bytes must still be whole.
	large := pngHead + strings.Repeat("p", MaxFileBytes+10)
	write(t, repo, "logo.png", pngHead)
	write(t, repo, "gone.gif", gifHead)
	write(t, repo, "swap", pngHead)
	commit(t, repo, "first")
	write(t, repo, "logo.png", large)
	write(t, repo, "new.png", pngHead)
	write(t, repo, "swap", "text now\n")
	write(t, repo, "huge.png", pngHead+strings.Repeat("p", MaxImageBytes))
	gitRun(t, repo, "rm", "-q", "gone.gif")
	commit(t, repo, "second")

	got, err := CLI{}.CommitChanges(t.Context(), repo, head(t, repo), 10)
	if err != nil {
		t.Fatal(err)
	}
	// Each side's size, or -1 when it is no picture to show.
	want := map[string][2]int64{
		"logo.png": {int64(len(pngHead)), int64(len(large))},
		"new.png":  {-1, int64(len(pngHead))},
		"gone.gif": {int64(len(gifHead)), -1},
		"swap":     {int64(len(pngHead)), -1},
		"huge.png": {-1, -1},
	}
	size := func(i *Image) int64 {
		if i == nil {
			return -1
		}
		return i.Size
	}
	if len(got.Files) != len(want) {
		t.Fatalf("files = %+v, want %d", got.Files, len(want))
	}
	for _, f := range got.Files {
		if sizes := [2]int64{size(f.OldImage), size(f.NewImage)}; sizes != want[f.Path] {
			t.Errorf("%s: image sizes = %v, want %v", f.Path, sizes, want[f.Path])
		}
		if (f.OldImage != nil && f.Old != nil) || (f.NewImage != nil && f.New != nil) {
			t.Errorf("%s: a picture also has lines", f.Path)
		}
		if f.Path != "logo.png" || f.NewImage == nil {
			continue
		}
		data, found, err := CLI{}.Image(t.Context(), repo, f.NewImage.Blob)
		if err != nil || !found || !bytes.Equal(data, []byte(large)) {
			t.Errorf("Image = %d bytes, %v, %v; want all %d", len(data), found, err, len(large))
		}
	}
}

func TestImageRefusesOtherObjects(t *testing.T) {
	repo, _, sha := historyRepo(t)
	write(t, repo, "huge.png", pngHead+strings.Repeat("p", MaxImageBytes))
	commit(t, repo, "huge")
	for name, blob := range map[string]string{
		"text":      strings.TrimSpace(gitOut(t, repo, "rev-parse", "HEAD:b.txt")),
		"binary":    strings.TrimSpace(gitOut(t, repo, "rev-parse", "HEAD:bin.dat")),
		"too large": strings.TrimSpace(gitOut(t, repo, "rev-parse", "HEAD:huge.png")),
		"commit":    sha["first"],
		"missing":   strings.Repeat("a", 40),
	} {
		t.Run(name, func(t *testing.T) {
			if data, found, err := (CLI{}).Image(t.Context(), repo, blob); err != nil || found {
				t.Fatalf("Image = %d bytes, %v, %v; want not found", len(data), found, err)
			}
		})
	}
	if _, _, err := (CLI{}).Image(t.Context(), repo, "HEAD:b.txt"); err == nil {
		t.Fatal("Image(HEAD:b.txt) succeeded, want an error")
	}
}
