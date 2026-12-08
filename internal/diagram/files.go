package diagram

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/wo658/redpact/internal/store"
)

// DiagramFormat is the diagram.json layout this version writes.
const DiagramFormat = 1

type diagramRecord struct {
	Format  int     `json:"format"`
	Diagram Diagram `json:"diagram"`
}

// Files keeps architecture diagrams in a Redpact data folder.
type Files struct {
	// Dir is the data folder.
	Dir string
}

// SaveDiagram keeps a project's architecture page and its record under
// diagrams/<project>/. The page is written first, so a
// record never names a page that is not there yet.
func (s Files) SaveDiagram(d Diagram, page []byte) error {
	dir, err := s.diagramDir(d.ProjectID)
	if err != nil {
		return err
	}
	if err := store.WriteFileAtomic(filepath.Join(dir, "diagram.html"), page, 0o600); err != nil {
		return err
	}
	out, err := json.Marshal(diagramRecord{Format: DiagramFormat, Diagram: d})
	if err != nil {
		return err
	}
	return store.WriteFileAtomic(filepath.Join(dir, "diagram.json"), out, 0o600)
}

// LoadDiagram reads a project's diagram record; found is false when the
// project has none.
func (s Files) LoadDiagram(projectID string) (d Diagram, found bool, err error) {
	dir, err := s.diagramDir(projectID)
	if err != nil {
		return Diagram{}, false, err
	}
	data, err := os.ReadFile(filepath.Join(dir, "diagram.json"))
	if errors.Is(err, fs.ErrNotExist) {
		return Diagram{}, false, nil
	}
	if err != nil {
		return Diagram{}, false, err
	}
	var rec diagramRecord
	if err := json.Unmarshal(data, &rec); err != nil {
		return Diagram{}, false, fmt.Errorf("diagram of %s: %w", projectID, err)
	}
	switch {
	case rec.Format > DiagramFormat:
		return Diagram{}, false, fmt.Errorf("diagram of %s was written by a newer redpact (format %d)", projectID, rec.Format)
	case rec.Format < 1:
		return Diagram{}, false, fmt.Errorf("diagram of %s: unknown format %d", projectID, rec.Format)
	}
	return rec.Diagram, true, nil
}

// DiagramPage reads a project's page, or an error matching fs.ErrNotExist.
func (s Files) DiagramPage(projectID string) ([]byte, error) {
	dir, err := s.diagramDir(projectID)
	if err != nil {
		return nil, err
	}
	return os.ReadFile(filepath.Join(dir, "diagram.html"))
}

// diagramDir is the folder of a project's diagram. Project IDs are list
// names or repository IDs and come from requests, so they are escaped into
// one path element.
func (s Files) diagramDir(projectID string) (string, error) {
	if projectID == "" {
		return "", errors.New("a diagram needs a project")
	}
	return filepath.Join(s.Dir, "diagrams", store.PathElement(projectID)), nil
}
