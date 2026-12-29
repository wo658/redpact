package config

import "testing"

func TestTestsDigest(t *testing.T) {
	const base = `{"tests": {"unit": {"command": "go test", "env": {"set": {"A": "1", "B": "2"}}}}, "default": ["unit"]}`
	want, err := TestsDigest([]byte(base))
	if err != nil || len(want) != 64 {
		t.Fatalf("TestsDigest = %q, %v; want a SHA-256 in hex", want, err)
	}
	tests := []struct {
		name string
		data string
		same bool
	}{
		{name: "spacing and key order", data: `{"default":["unit"],"tests":{"unit":{"env":{"set":{"B":"2","A":"1"}},"command":"go test"}}}`, same: true},
		{name: "how reports are written", data: base[:len(base)-1] + `, "report": {"language": "ko"}, "delivery": {"how": "pr"}, "$schema": "x"}`, same: true},
		{name: "an explicit null workspace is the host too", data: base[:len(base)-1] + `, "workspace": null}`, same: true},
		{name: "a test's environment", data: `{"tests": {"unit": {"command": "go test", "env": {"set": {"A": "1", "B": "3"}}}}, "default": ["unit"]}`},
		{name: "another test", data: `{"tests": {"unit": {"command": "go test", "env": {"set": {"A": "1", "B": "2"}}}, "lint": {"command": "lint"}}, "default": ["unit"]}`},
		{name: "the default list", data: `{"tests": {"unit": {"command": "go test", "env": {"set": {"A": "1", "B": "2"}}}}}`},
		{name: "a workspace", data: base[:len(base)-1] + `, "workspace": {"image": "node"}}`},
		{name: "the app", data: base[:len(base)-1] + `, "app": {"command": "serve"}}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := TestsDigest([]byte(tt.data))
			if err != nil {
				t.Fatal(err)
			}
			if (got == want) != tt.same {
				t.Fatalf("digest equals the original's: %v, want %v", got == want, tt.same)
			}
		})
	}
	if _, err := TestsDigest([]byte(`{`)); err == nil {
		t.Fatal("want an error for a file that is not JSON")
	}
}
