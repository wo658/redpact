package daemon

import (
	"context"
	"net/http"

	"github.com/wo658/redpact/internal/domain/diagram"
)

// Diagram is a kept architecture diagram and the address of its page.
type Diagram struct {
	diagram.Diagram
	// Link opens the page itself.
	Link string
}

// SubmitDiagram keeps page as the architecture diagram of the project of
// the repository that holds dir (decision 0022).
func (c Client) SubmitDiagram(ctx context.Context, dir string, page []byte) (Diagram, error) {
	var out struct {
		diagram.Diagram
		URL string `json:"url"`
	}
	err := c.call(ctx, http.MethodPost, "/api/diagrams", map[string]string{"dir": dir, "html": string(page)}, &out)
	if err != nil {
		return Diagram{}, err
	}
	return Diagram{Diagram: out.Diagram, Link: "http://" + c.Addr + out.URL}, nil
}
