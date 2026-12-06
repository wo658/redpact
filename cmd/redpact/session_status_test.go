package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestStatusListsKeptServicePort(t *testing.T) {
	dir := fixture(t, "go-basic")
	t.Chdir(dir)
	t.Setenv("REDPACT_HOME", t.TempDir())
	t.Setenv("DOCKER_HOST", "")
	err := os.WriteFile(filepath.Join(dir, ".redpact/settings.json"), []byte(`{"workspace":{"image":"alpine"},"tests":{"unit":{"mode":"in-process","command":"true"}}}`), 0o644)
	if err != nil {
		t.Fatal(err)
	}
	bin := t.TempDir()
	const docker = `#!/bin/sh
case "$1" in
ps) echo kept ;;
inspect) echo '[{"Id":"kept","State":{"Status":"running"},"Config":{"Labels":{"redpact.service":"redis"}},"NetworkSettings":{"Ports":{"6379/tcp":[{"HostIp":"127.0.0.1","HostPort":"49152"}]}}}]' ;;
*) exit 1 ;;
esac
`
	if err := os.WriteFile(filepath.Join(bin, "docker"), []byte(docker), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	var stdout, stderr bytes.Buffer
	if code := run([]string{"status"}, &stdout, &stderr); code != 0 {
		t.Fatalf("status returned %d: %s", code, stderr.String())
	}
	var result struct{ Services map[string]map[string]string }
	if err := json.Unmarshal(stdout.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if got := result.Services["redis"]["6379"]; got != "127.0.0.1:49152" {
		t.Fatalf("redis host address = %q, want 127.0.0.1:49152", got)
	}
}
