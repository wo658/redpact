// Package diagram holds the rules for a project's architecture diagram: one
// self-contained HTML page an agent draws (decision 0022). Redpact keeps and
// serves the page; it never reads, renders or checks what the page says.
package diagram

import (
	"bytes"
	"errors"
	"fmt"
	"time"
)

// MaxBytes is the largest page Redpact keeps: 1 MiB holds any diagram
// drawn as inline SVG and CSS, and keeps a page that embeds large images
// out of the data folder.
const MaxBytes = 1 << 20

var (
	// ErrEmpty is a page with nothing in it.
	ErrEmpty = errors.New("the page is empty")
	// ErrTooLarge is a page over MaxBytes.
	ErrTooLarge = fmt.Errorf("the page is larger than %d bytes", MaxBytes)
)

// Diagram is what Redpact knows about a kept page.
type Diagram struct {
	ProjectID string    `json:"projectId"`
	UpdatedAt time.Time `json:"updatedAt"`
	// Bytes is the page's size.
	Bytes int `json:"bytes"`
}

// New returns the record of page as the diagram of a project, kept at at.
// Only the page's size is checked.
func New(projectID string, page []byte, at time.Time) (Diagram, error) {
	if len(bytes.TrimSpace(page)) == 0 {
		return Diagram{}, ErrEmpty
	}
	if len(page) > MaxBytes {
		return Diagram{}, ErrTooLarge
	}
	return Diagram{ProjectID: projectID, UpdatedAt: at.UTC(), Bytes: len(page)}, nil
}
