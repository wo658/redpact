package proc

import (
	"context"
	"os/exec"
)

// Browser opens links in the system's web browser.
type Browser struct {
	// OS is runtime.GOOS.
	OS string
	// App names the browser on macOS, such as REDPACT_BROWSER; empty
	// means the default one.
	App string
}

// Open opens link and waits until the opener exits.
func (b Browser) Open(ctx context.Context, link string) error {
	argv := b.command(link)
	return exec.CommandContext(ctx, argv[0], argv[1:]...).Run()
}

func (b Browser) command(link string) []string {
	if b.OS != "darwin" {
		return []string{"xdg-open", link}
	}
	if b.App != "" {
		return []string{"open", "-a", b.App, link}
	}
	return []string{"open", link}
}
