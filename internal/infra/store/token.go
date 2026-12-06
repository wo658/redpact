package store

import (
	"encoding/hex"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// tokenBytes is the size of the runtime token before hex encoding.
const tokenBytes = 32

// Token returns the runtime token kept in the data folder, making one from
// random when there is none or the file is not a token. Keeping it lets a
// browser stay signed in when the runtime restarts (decision 0003).
func (s Store) Token(random io.Reader) (string, error) {
	path := filepath.Join(s.Dir, "token")
	if data, err := os.ReadFile(path); err == nil {
		if t := strings.TrimSpace(string(data)); validToken(t) {
			return t, nil
		}
	}
	secret := make([]byte, tokenBytes)
	if _, err := io.ReadFull(random, secret); err != nil {
		return "", err
	}
	t := hex.EncodeToString(secret)
	if err := WriteFileAtomic(path, []byte(t+"\n"), 0o600); err != nil {
		return "", err
	}
	return t, nil
}

func validToken(t string) bool {
	if len(t) != 2*tokenBytes {
		return false
	}
	_, err := hex.DecodeString(t)
	return err == nil
}
