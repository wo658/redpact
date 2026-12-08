package store

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/wo658/redpact/internal/evidence"
)

func TestExplorations(t *testing.T) {
	const id = "0123456789ab"
	saved := []evidence.Exploration{{Title: "wait twice", Result: "active", Requests: []evidence.Exchange{}}}
	tests := []struct {
		name    string
		id      string
		file    string // written to explorations/<id>.json first; "" writes none
		save    []evidence.Exploration
		want    []evidence.Exploration
		wantErr bool
	}{
		{name: "none yet is an empty list", id: id, want: []evidence.Exploration{}},
		{name: "what was saved", id: id, save: saved, want: saved},
		{name: "a broken file", id: id, file: "{", wantErr: true},
		{name: "an ID that is not a checkout's", id: "../x", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := New(t.TempDir())
			path := filepath.Join(s.Dir, "explorations", tt.id+".json")
			if tt.file != "" {
				if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte(tt.file), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			if tt.save != nil {
				if err := s.SaveExplorations(tt.id, tt.save); err != nil {
					t.Fatal(err)
				}
				if _, err := os.Stat(path); err != nil {
					t.Fatalf("not saved at %s: %v", path, err)
				}
			}
			got, err := s.Explorations(tt.id)
			if (err != nil) != tt.wantErr {
				t.Fatalf("Explorations error = %v, want error %v", err, tt.wantErr)
			}
			if !tt.wantErr && !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Explorations = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestLockExplorations(t *testing.T) {
	s := New(t.TempDir())
	const id = "0123456789ab"
	unlock, err := s.LockExplorations(id)
	if err != nil {
		t.Fatal(err)
	}
	defer unlock()
	path := filepath.Join(s.Dir, "explorations", id+".json.lock")
	if _, held, err := (FS{}).TryLock(path); held || err != nil {
		t.Fatalf("the lock is not at %s: held %v, err %v", path, held, err)
	}
	if _, err := s.LockExplorations("../x"); err == nil {
		t.Fatal("locked for an ID that is not a checkout's")
	}
	if err := s.SaveExplorations("../x", nil); err == nil {
		t.Fatal("saved for an ID that is not a checkout's")
	}
}
