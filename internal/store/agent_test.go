package store

import (
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/wo658/redpact/internal/evidence"
)

func TestSaveAgent(t *testing.T) {
	dir := t.TempDir()
	s := New(dir)
	code := 0
	end := time.Date(2026, 12, 3, 9, 5, 0, 0, time.UTC)
	rec := evidence.AgentRecord{
		ID: "20261203-090000-ababab", Checkout: "c1", Role: evidence.RoleMerge, Harness: evidence.HarnessClaude,
		SignIn: evidence.SignInToken, State: evidence.AgentStateExited, StartedAt: time.Date(2026, 12, 3, 9, 0, 0, 0, time.UTC),
		EndedAt: &end, ExitCode: &code,
	}
	if err := s.SaveAgent(rec); err != nil {
		t.Fatalf("SaveAgent: %v", err)
	}
	path := filepath.Join(dir, "agents", rec.ID, "agent.json")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read agent.json: %v", err)
	}
	want := `{"format":1,"agent":{"id":"20261203-090000-ababab","checkoutId":"c1","role":"merge","cli":"claude","signIn":"token","state":"exited",` +
		`"startedAt":"2026-12-03T09:00:00Z","endedAt":"2026-12-03T09:05:00Z","exitCode":0}}`
	if string(data) != want {
		t.Fatalf("agent.json =\n%s\nwant\n%s", data, want)
	}
	if info, _ := os.Stat(path); info.Mode().Perm() != 0o600 {
		t.Fatalf("agent.json mode = %v", info.Mode().Perm())
	}
	var check map[string]any
	if err := json.Unmarshal(data, &check); err != nil {
		t.Fatal(err)
	}
}

func TestCreateAgentLog(t *testing.T) {
	dir := t.TempDir()
	s := New(dir)
	w, err := s.CreateAgentLog("20261203-090000-ababab")
	if err != nil {
		t.Fatalf("CreateAgentLog: %v", err)
	}
	_, _ = io.WriteString(w, "hello\n")
	w.Close()
	data, err := os.ReadFile(filepath.Join(dir, "agents", "20261203-090000-ababab", "agent.log"))
	if err != nil || string(data) != "hello\n" {
		t.Fatalf("agent.log = %q, %v", data, err)
	}
}

func TestAgentRejectsBadID(t *testing.T) {
	s := New(t.TempDir())
	for _, id := range []string{"", "../x", "20261203-090000-ababab/../../x"} {
		if err := s.SaveAgent(evidence.AgentRecord{ID: id}); err == nil {
			t.Errorf("SaveAgent(%q) succeeded", id)
		}
		if _, err := s.CreateAgentLog(id); err == nil {
			t.Errorf("CreateAgentLog(%q) succeeded", id)
		}
	}
}

func TestLoadAndListAgents(t *testing.T) {
	dir := t.TempDir()
	s := New(dir)
	if list, err := s.ListAgents(); err != nil || len(list) != 0 {
		t.Fatalf("ListAgents before any = %v, %v", list, err)
	}
	older := evidence.AgentRecord{ID: "20261203-090000-000001", Checkout: "c1", Role: evidence.RoleAsk, State: evidence.AgentStateExited, Session: "s", Message: "why?"}
	newer := evidence.AgentRecord{ID: "20261203-091500-000002", Checkout: "c2", Role: evidence.RoleMerge, State: evidence.AgentStateRunning}
	for _, r := range []evidence.AgentRecord{older, newer} {
		if err := s.SaveAgent(r); err != nil {
			t.Fatal(err)
		}
	}
	// Folders that are not agents, or hold no record, are skipped.
	_ = os.MkdirAll(filepath.Join(dir, "agents", "notes"), 0o700)
	_ = os.MkdirAll(filepath.Join(dir, "agents", "20261203-100000-000003"), 0o700)

	got, err := s.LoadAgent(older.ID)
	if err != nil || got.Message != "why?" || got.Session != "s" || got.Role != evidence.RoleAsk {
		t.Fatalf("LoadAgent = %+v, %v", got, err)
	}
	if _, err := s.LoadAgent("../runs"); err == nil {
		t.Fatal("LoadAgent took a path")
	}
	if _, err := s.LoadAgent("20261203-100000-000009"); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("LoadAgent of a missing agent = %v, want not exist", err)
	}
	list, err := s.ListAgents()
	if err != nil || len(list) != 2 || list[0].ID != newer.ID || list[1].ID != older.ID {
		t.Fatalf("ListAgents = %+v, %v", list, err)
	}
}

func TestReadAgentLog(t *testing.T) {
	s := New(t.TempDir())
	w, err := s.CreateAgentLog("20261203-090000-ababab")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = io.WriteString(w, "a\nb\n")
	w.Close()
	if data, err := s.ReadAgentLog("20261203-090000-ababab"); err != nil || string(data) != "a\nb\n" {
		t.Fatalf("ReadAgentLog = %q, %v", data, err)
	}
	if _, err := s.ReadAgentLog("x/../.."); err == nil {
		t.Fatal("ReadAgentLog took a path")
	}
}
