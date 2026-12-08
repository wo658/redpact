package report

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/wo658/redpact/internal/config"
	"github.com/wo658/redpact/internal/runner"
)

// settingsOf stands in for the repository's settings.json.
func settingsOf(s config.Settings, err error) func(context.Context, string) (runner.Loaded, error) {
	return func(context.Context, string) (runner.Loaded, error) { return runner.Loaded{Settings: s}, err }
}

// machineHome is a data folder whose config.json holds text; empty text
// leaves the file out.
func machineHome(t *testing.T, text string) string {
	t.Helper()
	home := t.TempDir()
	if text == "" {
		return home
	}
	if err := os.WriteFile(filepath.Join(home, "config.json"), []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	return home
}

func TestPreferencesStyle(t *testing.T) {
	home := machineHome(t, `{"report": {"language": "ko", "format": "markdown"}}`)
	var asked string
	repo := func(_ context.Context, dir string) (runner.Loaded, error) {
		asked = dir
		return runner.Loaded{Settings: config.Settings{Report: config.Report{Format: config.FormatAny}}}, nil
	}
	got := Preferences{Home: home, Settings: repo}.Style(context.Background(), "/repo")
	if asked != "/repo" {
		t.Fatalf("settings read for %q, want /repo", asked)
	}
	if want := (config.Report{Language: "ko", Format: config.FormatAny}); got != want {
		t.Fatalf("style = %+v, want %+v", got, want)
	}

	none := settingsOf(config.Settings{}, nil)
	if got := (Preferences{Settings: none}).Style(context.Background(), "/repo"); got != (config.Report{Format: config.FormatHTML}) {
		t.Fatalf("style without a data folder = %+v, want the html default", got)
	}
	broken := machineHome(t, `{`)
	if got := (Preferences{Home: broken, Settings: none}).Style(context.Background(), "/repo"); got != (config.Report{Format: config.FormatHTML}) {
		t.Fatalf("style with a broken config.json = %+v, want the html default", got)
	}
	unreadable := settingsOf(config.Settings{Report: config.Report{Language: "en"}}, errors.New("broken settings.json"))
	if got := (Preferences{Home: home, Settings: unreadable}).Style(context.Background(), "/repo"); got.Language != "ko" {
		t.Fatalf("style with unreadable settings = %+v, want the machine's language", got)
	}
}

func TestPreferencesDeliveryHow(t *testing.T) {
	for _, tc := range []struct {
		name    string
		machine string
		repo    config.Delivery
		repoErr error
		want    string
	}{
		{"nothing set", "", config.Delivery{}, nil, config.DeliverMerge},
		{"the machine's", `{"delivery": {"how": "pr"}}`, config.Delivery{}, nil, config.DeliverPR},
		{"the repository wins", `{"delivery": {"how": "pr"}}`, config.Delivery{How: config.DeliverMerge}, nil, config.DeliverMerge},
		{"the repository alone", "", config.Delivery{How: config.DeliverPR}, nil, config.DeliverPR},
		{"a broken config.json counts as unset", `{`, config.Delivery{}, nil, config.DeliverMerge},
		{"unreadable settings count as unset", `{"delivery": {"how": "pr"}}`, config.Delivery{How: config.DeliverMerge}, errors.New("broken settings.json"), config.DeliverPR},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := Preferences{Home: machineHome(t, tc.machine), Settings: settingsOf(config.Settings{Delivery: tc.repo}, tc.repoErr)}
			if got := p.DeliveryHow(context.Background(), "/repo"); got != tc.want {
				t.Fatalf("how = %q, want %q", got, tc.want)
			}
		})
	}
}
