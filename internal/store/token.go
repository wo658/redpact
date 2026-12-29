package store

import (
	"encoding/hex"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// tokenBytes is the size of a kept secret, such as the runtime token, before
// hex encoding.
const tokenBytes = 32

// Token returns the runtime token kept in the data folder, making one from
// random when there is none or the file is not a token. Keeping it lets a
// browser stay signed in when the runtime restarts.
func (s Store) Token(random io.Reader) (string, error) {
	return keptSecret(filepath.Join(s.Dir, "token"), random)
}

// ConditionsKey returns the key of the digests in run records that cover
// local values, kept like the token so digests of different processes
// compare. Without the key, a record does not let anyone check a guess at a
// value. A key that cannot be kept still serves this process: its digests
// then only match no other's.
func (s Store) ConditionsKey(random io.Reader) []byte {
	kept, err := keptSecret(filepath.Join(s.Dir, "state", "conditions-key"), random)
	if err == nil {
		if key, err := hex.DecodeString(kept); err == nil {
			return key
		}
	}
	key := make([]byte, tokenBytes)
	_, _ = io.ReadFull(random, key) // crypto/rand never fails
	return key
}

// keptSecret reads the secret at path, or makes it. The lock makes callers
// that find none at the same moment, in any process, agree on one.
func keptSecret(path string, random io.Reader) (string, error) {
	unlock, err := FS{}.Lock(path + ".lock")
	if err != nil {
		return "", err
	}
	defer unlock()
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
