package config

import (
	"strings"
	"testing"
)

func TestSnapshotSetting(t *testing.T) {
	for _, tt := range []struct {
		name, source, volume, prepare string
		valid                         bool
	}{
		{"database", `"provider":"container","image":"redis"`, "/data", "seeds/redis.sh", true},
		{"compose service", `"from":"app/compose.yaml"`, "/data", "seeds/redis.sh", true},
		{"relative data", `"provider":"container","image":"redis"`, "data", "seed.sh", false},
		{"container root", `"provider":"container","image":"redis"`, "/", "seed.sh", false},
		{"outside repository", `"provider":"container","image":"redis"`, "/data", "../seed.sh", false},
		{"external", `"provider":"external"`, "/data", "seed.sh", false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			data := `{"name":"demo","repos":{"app":"/app"},"services":{"db":{` + tt.source + `,"snapshot":{"volume":"` + tt.volume + `","prepare":"` + tt.prepare + `"}}}}`
			_, err := ParseServiceList([]byte(data))
			if (err == nil) != tt.valid || (!tt.valid && !strings.Contains(err.Error(), "snapshot")) {
				t.Fatalf("Parse = %v, want valid %v", err, tt.valid)
			}
		})
	}
}
