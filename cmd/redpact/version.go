package main

import (
	"crypto/sha256"
	"encoding/hex"
	"io"
	"os"
	"sync"
)

// devVersion is the version of builds without a release version.
const devVersion = "dev"

// currentVersion is what the CLI and the runtime compare to decide whether a
// running runtime is the same build (decision 0003).
var currentVersion = sync.OnceValue(func() string {
	exe, err := os.Executable()
	if err != nil {
		return version
	}
	return buildVersion(version, exe)
})

// buildVersion returns a release version as it is. A dev build gets a short
// hash of its binary, so every rebuild with changed code is a new version and
// replaces an older dev runtime; an unchanged rebuild keeps the same hash
// because Go builds are reproducible.
func buildVersion(base, exe string) string {
	if base != devVersion {
		return base
	}
	f, err := os.Open(exe)
	if err != nil {
		return base
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return base
	}
	return base + "+" + hex.EncodeToString(h.Sum(nil))[:12]
}
