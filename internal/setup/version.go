package setup

import (
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"os"
	"runtime"
	"time"
)

// DevVersion is the version of builds without a release version.
const DevVersion = "dev"

// Version returns what the CLI and the runtime compare to decide whether
// a running runtime is the same build. A release version is returned as
// it is. A dev build gets a short hash of its binary, so every rebuild with
// changed code is a new version and replaces an older dev runtime; an
// unchanged rebuild keeps the same hash because Go builds are reproducible.
func (e Executable) Version(release string) string {
	if release != DevVersion {
		return release
	}
	f, err := os.Open(e.Path)
	if err != nil {
		return release
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return release
	}
	return release + "+" + hex.EncodeToString(h.Sum(nil))[:12]
}

// NewUpdateService follows the published builds for this system and
// replaces the binary at exe. release is the version the binary was built
// with, where DevVersion marks a build from source; current is the one it
// reports. An edge build follows EdgeURL and every other build LatestURL, so
// the build a person installed is their choice of channel. A mirror, such as
// REDPACT_DOWNLOAD_URL, replaces both.
func NewUpdateService(release, current, exe, mirror string) UpdateService {
	if mirror == "" {
		mirror = LatestURL
		if isEdge(release) {
			mirror = EdgeURL
		}
	}
	return UpdateService{
		Current:    current,
		FromSource: release == DevVersion,
		Source: Channel{
			BaseURL: mirror,
			OS:      runtime.GOOS,
			Arch:    runtime.GOARCH,
			Client:  &http.Client{Timeout: 5 * time.Minute},
		},
		Binary: Executable{Path: exe},
	}
}
