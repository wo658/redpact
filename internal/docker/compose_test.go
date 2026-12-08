package docker

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/wo658/redpact/internal/config"
)

const composeConfig = `{
  "services": {
    "api": {
      "build": {"context": "/repo", "dockerfile": "Dockerfile"},
      "command": ["java", "-jar", "app.jar"],
      "entrypoint": null,
      "environment": {"SECRET": ""},
      "networks": {"back": null}
    },
    "mysql": {
      "command": null,
      "entrypoint": null,
      "environment": {"MYSQL_DATABASE": "channel", "MYSQL_ROOT_PASSWORD": "root"},
      "healthcheck": {"test": ["CMD", "mysqladmin", "ping"], "interval": "5s"},
      "image": "mysql:8.4",
      "networks": {"default": null},
      "ports": [{"mode": "ingress", "target": 3306, "published": "3306", "protocol": "tcp"}],
      "volumes": [
        {"type": "bind", "source": "/repo/db/init", "target": "/docker-entrypoint-initdb.d", "read_only": true, "bind": {}},
        {"type": "bind", "source": "/repo/db/conf", "target": "/etc/mysql/conf.d", "bind": {}},
        {"type": "volume", "source": "data", "target": "/var/lib/mysql", "volume": {}}
      ],
      "depends_on": {"redis": {"condition": "service_started"}}
    },
    "redis": {
      "image": "redis:7",
      "healthcheck": {"test": ["CMD-SHELL", "redis-cli ping"]},
      "volumes": [{"type": "bind", "source": "/home/me/redis.conf", "target": "/etc/redis.conf"}],
      "privileged": true
    }
  }
}`

func TestDecode(t *testing.T) {
	got, err := decode([]byte(composeConfig), "/repo")
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]config.ComposeService{
		"api": {
			Env:         map[string]string{"SECRET": ""},
			Command:     []string{"java", "-jar", "app.jar"},
			Build:       true,
			Unsupported: []string{"networks: back"},
		},
		"mysql": {
			Image: "mysql:8.4",
			Env:   map[string]string{"MYSQL_DATABASE": "channel", "MYSQL_ROOT_PASSWORD": "root"},
			Ports: []int{3306},
			Ready: []string{"mysqladmin", "ping"},
			Mounts: []config.Mount{
				{Source: "/repo/db/init", Target: "/docker-entrypoint-initdb.d", ReadOnly: true},
				{Source: "/repo/db/conf", Target: "/etc/mysql/conf.d"},
			},
		},
		"redis": {
			Image: "redis:7",
			Ready: []string{"sh", "-c", "redis-cli ping"},
			Unsupported: []string{
				"privileged: not supported",
				"volumes[0]: bind mount /home/me/redis.conf is outside the repository",
			},
		},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got  %+v\nwant %+v", got, want)
	}
}

func TestReadReportsUnsetVariables(t *testing.T) {
	r := Reader{Run: func(_ context.Context, dir string, args ...string) ([]byte, []byte, error) {
		if dir != "/repo" || !reflect.DeepEqual(args, []string{"compose", "-f", "/repo/docker-compose.yml", "config", "--format", "json"}) {
			t.Fatalf("ran %v in %s", args, dir)
		}
		stderr := `time="x" level=warning msg="The \"MISSING_SECRET\" variable is not set. Defaulting to a blank string."` + "\n"
		return []byte(composeConfig), []byte(stderr), nil
	}}
	file, err := r.Read(context.Background(), "/repo/docker-compose.yml", "/repo")
	if err != nil {
		t.Fatal(err)
	}
	if len(file.Services) != 3 || len(file.Warnings) != 1 || !strings.Contains(file.Warnings[0], "MISSING_SECRET") {
		t.Fatalf("file = %+v", file)
	}
}

func TestReadFails(t *testing.T) {
	r := Reader{Run: func(context.Context, string, ...string) ([]byte, []byte, error) {
		return nil, []byte("no such file\n"), errors.New("exit status 1")
	}}
	_, err := r.Read(context.Background(), "/repo/compose.yml", "/repo")
	if err == nil || !strings.Contains(err.Error(), "no such file") {
		t.Fatalf("err = %v", err)
	}
}
