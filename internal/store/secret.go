package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/wo658/redpact/internal/config"
)

// configPath is the machine's config.json in the data folder.
func (s Store) configPath() string { return filepath.Join(s.Dir, "config.json") }

// Secret returns the secret stored under name in config.json's secrets,
// or "" when there is none.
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
	return s.updateConfig(value == "", func(doc map[string]json.RawMessage) error {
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
			return nil
		}
		raw, err := json.Marshal(secrets)
		if err != nil {
			return err
		}
		doc["secrets"] = raw
		return nil
	})
}

// AgentCLI returns agent.cli from config.json, or "" when unset.
func (s Store) AgentCLI() (string, error) {
	local, err := s.Local()
	if err != nil {
		return "", err
	}
	return local.Agent.CLI, nil
}

// SetAgentCLI stores cli under agent.cli in config.json, or removes it when
// cli is empty. Every other key is kept and the result is validated before
// writing.
func (s Store) SetAgentCLI(cli string) error {
	return s.updateConfig(cli == "", func(doc map[string]json.RawMessage) error {
		if cli == "" {
			delete(doc, "agent")
			return nil
		}
		raw, err := json.Marshal(map[string]string{"cli": cli})
		if err != nil {
			return err
		}
		doc["agent"] = raw
		return nil
	})
}

// updateConfig reads, edits, validates and atomically writes config.json.
// When skipMissing is true and config.json does not exist, nothing is written.
func (s Store) updateConfig(skipMissing bool, edit func(doc map[string]json.RawMessage) error) error {
	path := s.configPath()
	data, err := os.ReadFile(path)
	missing := errors.Is(err, fs.ErrNotExist)
	if err != nil && !missing {
		return err
	}
	if missing && skipMissing {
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
	if err := edit(doc); err != nil {
		return err
	}
	out, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return err
	}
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
