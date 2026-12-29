package config

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
)

// TestsDigest identifies the parts of a settings file that decide what a run
// does: the tests, the default list, the workspace and the app. How reports
// are written and delivered is not among them. It reads the file's own values
// rather than Settings, so a Redpact that knows more keys computes the same.
func TestsDigest(data []byte) (string, error) {
	var parts struct {
		Tests     any `json:"tests"`
		Default   any `json:"default"`
		Workspace any `json:"workspace"`
		App       any `json:"app"`
	}
	if err := json.NewDecoder(bytes.NewReader(data)).Decode(&parts); err != nil {
		return "", err
	}
	// Decoded objects are written with their keys sorted.
	canonical, err := json.Marshal(parts)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(canonical)
	return hex.EncodeToString(sum[:]), nil
}
