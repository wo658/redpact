// Package ident builds the run and checkout IDs of decision 0002.
package ident

import (
	"crypto/sha256"
	"encoding/hex"
	"time"
)

// RandomBytes is how many random bytes a run ID uses.
const RandomBytes = 3

// Run returns a run ID for a run started at t, using the first RandomBytes
// random bytes for the suffix.
func Run(t time.Time, random []byte) string {
	if len(random) > RandomBytes {
		random = random[:RandomBytes]
	}
	return t.UTC().Format("20060102-150405") + "-" + hex.EncodeToString(random)
}

// ValidRun reports whether id has the run ID shape. Stores use it to keep
// paths built from requests inside the data folder.
func ValidRun(id string) bool {
	const shape = "dddddddd-dddddd-hhhhhh"
	if len(id) != len(shape) {
		return false
	}
	for i := range len(shape) {
		if !matches(shape[i], id[i]) {
			return false
		}
	}
	return true
}

// Checkout returns the checkout ID of a worktree's absolute,
// symlink-resolved path.
func Checkout(path string) string {
	sum := sha256.Sum256([]byte(path))
	return hex.EncodeToString(sum[:])[:checkoutLen]
}

const checkoutLen = 12

// Repo returns the repository ID for the main worktree's absolute,
// symlink-resolved path. It uses the same rule as Checkout.
func Repo(path string) string {
	return Checkout(path)
}

// ValidCheckout reports whether id has the checkout ID shape.
func ValidCheckout(id string) bool {
	if len(id) != checkoutLen {
		return false
	}
	for i := range len(id) {
		if !matches('h', id[i]) {
			return false
		}
	}
	return true
}

func matches(kind, c byte) bool {
	switch kind {
	case 'd':
		return c >= '0' && c <= '9'
	case 'h':
		return (c >= '0' && c <= '9') || (c >= 'a' && c <= 'f')
	default:
		return c == kind
	}
}
