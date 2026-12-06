package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/wo658/redpact/internal/domain/config"
)

// configPath is the machine's config.json in the data folder (decision
// 0002).
func (s Store) configPath() string { return filepath.Join(s.Dir, "config.json") }

// Secret returns the secret stored under name in config.json's secrets
// (decision 0011), or "" when there is none.
func (s Store) Secret(name string) (string, error) {
	local, err := s.Local()
	if err != nil {
		return "", err
	}
	return local.Secrets[name], nil
}

// SetSecret stores value under name in config.json's secrets, or removes it
// when value is empty. Every other key is kept, the file is left alone when
// it is not a valid config.json, and only the user may read it afterwards.
// Errors never contain the value.
func (s Store) SetSecret(name, value string) error {
	path := s.configPath()
	data, err := os.ReadFile(path)
	missing := errors.Is(err, fs.ErrNotExist)
	if err != nil && !missing {
		return err
	}
	if missing && value == "" {
		return nil
	}
	doc := map[string]json.RawMessage{}
	if !missing {
		if _, err := config.ParseLocal(data); err != nil {
			return fmt.Errorf("config.json: %w", err)
		}
		if err := json.Unmarshal(data, &doc); err != nil {
			return fmt.Errorf("config.json: %w", err)
		}
	}
	secrets := map[string]string{}
	if raw, ok := doc["secrets"]; ok {
		if err := json.Unmarshal(raw, &secrets); err != nil {
			return errors.New("config.json: secrets must be an object of strings")
		}
	}
	if value == "" {
		delete(secrets, name)
	} else {
		secrets[name] = value
	}
	if len(secrets) == 0 {
		delete(doc, "secrets")
	} else {
		raw, err := json.Marshal(secrets)
		if err != nil {
			return err
		}
		doc["secrets"] = raw
	}
	out, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return err
	}
	// Check the result too, which also checks name.
	if _, err := config.ParseLocal(out); err != nil {
		return fmt.Errorf("config.json: %w", err)
	}
	return WriteFileAtomic(path, append(out, '\n'), 0o600)
}

// Local returns the machine's config.json, validated; an empty one when
// there is none.
func (s Store) Local() (config.Local, error) {
	data, err := os.ReadFile(s.configPath())
	if errors.Is(err, fs.ErrNotExist) {
		return config.Local{}, nil
	}
	if err != nil {
		return config.Local{}, err
	}
	local, err := config.ParseLocal(data)
	if err != nil {
		return config.Local{}, fmt.Errorf("config.json: %w", err)
	}
	return local, nil
}
