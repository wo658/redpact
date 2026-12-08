package cli

import (
	"context"
	"fmt"
	"io"
)

// RuntimeOpener signs the browser in to the runtime's web UI.
type RuntimeOpener struct {
	Connect Connect
	// Browse opens a link in the person's browser.
	Browse func(ctx context.Context, link string) error
	Log    io.Writer
}

// Open fits Env.Open.
func (o RuntimeOpener) Open(ctx context.Context) error {
	client, err := o.Connect(ctx)
	if err != nil {
		return err
	}
	link, err := client.OpenURL(ctx)
	if err != nil {
		return err
	}
	fmt.Fprintf(o.Log, "redpact: opening http://%s/\n", client.Addr)
	return o.Browse(ctx, link)
}
