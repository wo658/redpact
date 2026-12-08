package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"

	"github.com/wo658/redpact/internal/evidence"
)

type agentRecord struct {
	Format int                  `json:"format"`
	Agent  evidence.AgentRecord `json:"agent"`
}

// SaveAgent writes agents/<id>/agent.json.
func (s Store) SaveAgent(r evidence.AgentRecord) error {
	dir, err := s.agentDir(r.ID)
	if err != nil {
		return err
	}
	data, err := json.Marshal(agentRecord{Format: Format, Agent: r})
	if err != nil {
		return err
	}
	return WriteFileAtomic(filepath.Join(dir, "agent.json"), data, 0o600)
}

// CreateAgentLog creates agents/<id>/agent.log, replacing an earlier one.
func (s Store) CreateAgentLog(id string) (io.WriteCloser, error) {
	dir, err := s.agentDir(id)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	return os.OpenFile(filepath.Join(dir, "agent.log"), os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
}

// agentDir keeps paths built from IDs inside the data folder; an agent ID
// has the run ID shape.
func (s Store) agentDir(id string) (string, error) {
	if !evidence.ValidRunID(id) {
		return "", fmt.Errorf("invalid agent id %q", id)
	}
	return filepath.Join(s.Dir, "agents", id), nil
}

// LoadAgent reads agents/<id>/agent.json.
func (s Store) LoadAgent(id string) (evidence.AgentRecord, error) {
	dir, err := s.agentDir(id)
	if err != nil {
		return evidence.AgentRecord{}, err
	}
	data, err := os.ReadFile(filepath.Join(dir, "agent.json"))
	if err != nil {
		return evidence.AgentRecord{}, err
	}
	var r agentRecord
	if err := json.Unmarshal(data, &r); err != nil {
		return evidence.AgentRecord{}, fmt.Errorf("agent %s: %w", id, err)
	}
	if r.Format != Format {
		return evidence.AgentRecord{}, fmt.Errorf("agent %s: format %d is not %d", id, r.Format, Format)
	}
	return r.Agent, nil
}

// ListAgents returns every readable agent record, newest first. Folders
// that are not agents and records that cannot be read are skipped.
func (s Store) ListAgents() ([]evidence.AgentRecord, error) {
	entries, err := os.ReadDir(filepath.Join(s.Dir, "agents"))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var ids []string
	for _, e := range entries {
		if e.IsDir() && evidence.ValidRunID(e.Name()) {
			ids = append(ids, e.Name())
		}
	}
	// IDs sort by start time.
	slices.Sort(ids)
	slices.Reverse(ids)
	var list []evidence.AgentRecord
	for _, id := range ids {
		if r, err := s.LoadAgent(id); err == nil {
			list = append(list, r)
		}
	}
	return list, nil
}

// ReadAgentLog reads agents/<id>/agent.log.
func (s Store) ReadAgentLog(id string) ([]byte, error) {
	dir, err := s.agentDir(id)
	if err != nil {
		return nil, err
	}
	return os.ReadFile(filepath.Join(dir, "agent.log"))
}
