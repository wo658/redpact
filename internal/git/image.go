package git

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"strings"
)

// ImageType returns the media type of a picture browsers show, told from its
// first bytes, or "" for anything else. SVG is not one: it is text, whose
// lines say more about a change.
func ImageType(data []byte) string {
	if len(data) >= 12 && string(data[4:12]) == "ftypavif" {
		return "image/avif"
	}
	kind := http.DetectContentType(data)
	if !strings.HasPrefix(kind, "image/") {
		return ""
	}
	// "BM" alone names a bitmap, and text may start with it too.
	if kind == "image/bmp" && bytes.IndexByte(data[:min(len(data), binarySniff)], 0) < 0 {
		return ""
	}
	return kind
}

// Image returns a picture's bytes, and false when oid names no picture in
// repo or one larger than MaxImageBytes.
func (CLI) Image(ctx context.Context, repo, oid string) ([]byte, bool, error) {
	if !ValidSHA(oid) {
		return nil, false, fmt.Errorf("not a full object ID: %q", oid)
	}
	blobs, err := readBlobs(ctx, repo, nil, []string{oid}, MaxImageBytes)
	if err != nil {
		return nil, false, err
	}
	b, ok := blobs[oid]
	if !ok || b.size > MaxImageBytes || ImageType(b.data) == "" {
		return nil, false, nil
	}
	return b.data, true, nil
}
