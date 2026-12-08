package docker

import (
	"context"
	"errors"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestContainers(t *testing.T) {
	f := &fake{reply: map[string]call{
		"ps": {stdout: "abc\ndef\n"},
		"inspect": {stdout: `[
 {"Id":"abc","Created":"2026-12-01T10:00:00.123456789Z","State":{"Status":"running","Running":true},"Config":{"Labels":{"redpact.home":"h","redpact.run":"r1"}}},
 {"Id":"def","Created":"2026-12-02T10:00:00Z","State":{"Status":"exited","Running":false},"Config":{"Labels":null}}
]`},
	}}
	got, err := (Docker{Run: f.run}).Containers(context.Background(), map[string]string{"redpact.kind": "service", "redpact.home": "h"})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"ps", "-a", "-q", "--no-trunc", "--filter", "label=redpact.home=h", "--filter", "label=redpact.kind=service"}
	if !slices.Equal(f.calls[0], want) {
		t.Fatalf("ps args = %v\nwant %v", f.calls[0], want)
	}
	if !slices.Equal(f.calls[1], []string{"inspect", "--type", "container", "abc", "def"}) {
		t.Fatalf("inspect args = %v", f.calls[1])
	}
	if len(got) != 2 {
		t.Fatalf("got %+v", got)
	}
	first := got[0]
	if first.ID != "abc" || first.State != "running" || !maps.Equal(first.Labels, map[string]string{"redpact.home": "h", "redpact.run": "r1"}) ||
		!first.CreatedAt.Equal(time.Date(2026, 12, 1, 10, 0, 0, 123456789, time.UTC)) {
		t.Fatalf("first = %+v", first)
	}
	if got[1].ID != "def" || got[1].State != "exited" || got[1].Labels == nil {
		t.Fatalf("second = %+v", got[1])
	}
}

func TestContainersListsNoneWithoutInspecting(t *testing.T) {
	f := &fake{reply: map[string]call{"ps": {stdout: "\n"}}}
	got, err := (Docker{Run: f.run}).Containers(context.Background(), map[string]string{"redpact.home": "h"})
	if err != nil || len(got) != 0 || len(f.calls) != 1 {
		t.Fatalf("got %v, %v after %v", got, err, f.calls)
	}
}

func TestVolumes(t *testing.T) {
	var calls [][]string
	run := func(_ context.Context, args ...string) ([]byte, []byte, error) {
		calls = append(calls, args)
		if args[1] == "inspect" {
			return []byte(`[{"Name":"redpact-h-c1-ws","CreatedAt":"2026-11-20T08:00:00+09:00","Labels":{"redpact.kind":"workspace"}}]`), nil, nil
		}
		return []byte("redpact-h-c1-ws\n"), nil, nil
	}
	got, err := (Docker{Run: run}).Volumes(context.Background(), map[string]string{"redpact.home": "h", "redpact.kind": "workspace"})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"volume", "ls", "-q", "--filter", "label=redpact.home=h", "--filter", "label=redpact.kind=workspace"}
	if !slices.Equal(calls[0], want) {
		t.Fatalf("ls args = %v\nwant %v", calls[0], want)
	}
	if !slices.Equal(calls[1], []string{"volume", "inspect", "redpact-h-c1-ws"}) {
		t.Fatalf("inspect args = %v", calls[1])
	}
	if len(got) != 1 || got[0].Name != "redpact-h-c1-ws" || got[0].Labels["redpact.kind"] != "workspace" ||
		!got[0].CreatedAt.Equal(time.Date(2026, 11, 19, 23, 0, 0, 0, time.UTC)) {
		t.Fatalf("got %+v", got)
	}
}

func TestListingNeedsTheHomeLabel(t *testing.T) {
	f := &fake{}
	d := Docker{Run: f.run}
	if _, err := d.Containers(context.Background(), map[string]string{"redpact.kind": "service"}); err == nil {
		t.Fatal("containers listed without redpact.home")
	}
	if _, err := d.Volumes(context.Background(), nil); err == nil {
		t.Fatal("volumes listed without redpact.home")
	}
	if len(f.calls) != 0 {
		t.Fatalf("calls = %v", f.calls)
	}
}

func TestRemoveVolume(t *testing.T) {
	f := &fake{reply: map[string]call{"volume": {err: errors.New("exit 1")}}}
	err := (Docker{Run: f.run}).RemoveVolume(context.Background(), "redpact-h-c1-ws")
	if err == nil {
		t.Fatal("no error")
	}
	if !slices.Equal(f.calls[0], []string{"volume", "rm", "-f", "redpact-h-c1-ws"}) {
		t.Fatalf("calls = %v", f.calls)
	}
}

// vanishing answers inspect for the names in found only, the way docker
// does once a resource is removed between list and inspect: what it found
// on stdout, an error for the rest.
func vanishing(list string, found map[string]string) func(context.Context, ...string) ([]byte, []byte, error) {
	return func(_ context.Context, args ...string) ([]byte, []byte, error) {
		if args[0] == "ps" || (args[0] == "volume" && args[1] == "ls") {
			return []byte(list), nil, nil
		}
		var names []string
		for _, a := range args {
			if _, ok := found[a]; ok || strings.HasPrefix(a, "gone") {
				names = append(names, a)
			}
		}
		var parts []string
		missing := false
		for _, n := range names {
			if j, ok := found[n]; ok {
				parts = append(parts, j)
			} else {
				missing = true
			}
		}
		out := []byte("[" + strings.Join(parts, ",") + "]")
		if missing {
			return out, []byte("Error: No such object"), errors.New("exit status 1")
		}
		return out, nil, nil
	}
}

func TestListingSkipsWhatVanishedBeforeInspect(t *testing.T) {
	ctx := context.Background()
	labels := map[string]string{"redpact.home": "h"}
	d := Docker{Run: vanishing("abc\ngone1\n", map[string]string{"abc": `{"Id":"abc","State":{"Status":"exited"},"Config":{"Labels":{}}}`})}
	got, err := d.Containers(ctx, labels)
	if err != nil || len(got) != 1 || got[0].ID != "abc" {
		t.Fatalf("containers %+v, %v", got, err)
	}
	d = Docker{Run: vanishing("v1\ngone2\n", map[string]string{"v1": `{"Name":"v1","Labels":{}}`})}
	vols, err := d.Volumes(ctx, labels)
	if err != nil || len(vols) != 1 || vols[0].Name != "v1" {
		t.Fatalf("volumes %+v, %v", vols, err)
	}
	// When nothing can be inspected, the engine is the problem.
	d = Docker{Run: func(_ context.Context, args ...string) ([]byte, []byte, error) {
		if args[0] == "ps" {
			return []byte("abc\n"), nil, nil
		}
		return nil, []byte("Cannot connect"), errors.New("exit status 1")
	}}
	if _, err := d.Containers(ctx, labels); err == nil {
		t.Fatal("no error when the engine went away")
	}
}
