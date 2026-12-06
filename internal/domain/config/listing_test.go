package config

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestList(t *testing.T) {
	tests := []struct {
		name string
		data string
		want string
	}{
		{
			name: "tests in name order with the default marked",
			data: `{"tests": {
				"unit": {"mode": "in-process", "command": "go test ./..."},
				"api": {"mode": "out-of-process", "command": "npm test", "dir": "web", "timeout": "10m"}
			}, "default": ["unit"]}`,
			want: `{"found":true,"valid":true,"tests":[` +
				`{"name":"api","mode":"out-of-process","dir":"web","command":"npm test","timeout":"10m0s","default":false},` +
				`{"name":"unit","mode":"in-process","command":"go test ./...","timeout":"30m0s","default":true}],"warnings":[]}`,
		},
		{
			name: "without a default list every in-process test is a default",
			data: `{"tests": {"lint": {"mode": "in-process", "command": "lint"}}}`,
			want: `{"found":true,"valid":true,"tests":[{"name":"lint","mode":"in-process","command":"lint","timeout":"30m0s","default":true}],"warnings":[]}`,
		},
		{
			name: "every setting a test and the repository declare",
			data: `{"tests": {
				"api": {"mode": "out-of-process", "command": "./gradlew apiTest", "changeCommand": "./gradlew apiTest --changed",
					"paths": ["src/**"], "uses": ["app", "llm=mock"],
					"results": {"format": "junit", "path": "build/test-results/*.xml"},
					"env": {"passthrough": ["JAVA_HOME"], "set": {"PROFILE": "test"}}}
			},
			"app": {"build": "./gradlew bootJar", "command": "java -jar app.jar", "dir": "api",
				"env": {"SERVER_PORT": "{port}"}, "ready": {"path": "/health", "timeout": "90s"}},
			"workspace": {"image": "eclipse-temurin:21-jdk", "cache": ["/root/.gradle"], "include": [".env.test"], "docker": true},
			"report": {"language": "ko", "style": ".redpact/report-style.md"},
			"delivery": {"how": "pr"}}`,
			want: `{"found":true,"valid":true,"tests":[` +
				`{"name":"api","mode":"out-of-process","command":"./gradlew apiTest","timeout":"30m0s","default":false,` +
				`"changeCommand":"./gradlew apiTest --changed","paths":["src/**"],"uses":["app","llm=mock"],` +
				`"results":{"format":"junit","path":"build/test-results/*.xml"},` +
				`"env":{"passthrough":["JAVA_HOME"],"set":{"PROFILE":"test"}}}],"warnings":[],` +
				`"app":{"build":"./gradlew bootJar","command":"java -jar app.jar","dir":"api","env":{"SERVER_PORT":"{port}"},"readyPath":"/health","readyTimeout":"1m30s"},` +
				`"workspace":{"image":"eclipse-temurin:21-jdk","cache":["/root/.gradle"],"include":[".env.test"],"docker":true},` +
				`"report":{"language":"ko","style":".redpact/report-style.md"},` +
				`"delivery":{"how":"pr"}}`,
		},
		{
			name: "unusable settings are found but not valid",
			data: `{"tests": {}}`,
			want: `{"found":true,"valid":false,"error":"tests: at least one test is required","tests":[],"warnings":[]}`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := json.Marshal(List([]byte(tt.data)))
			if err != nil || string(got) != tt.want {
				t.Fatalf("List = %s, %v\nwant   %s", got, err, tt.want)
			}
		})
	}
}

func TestMissing(t *testing.T) {
	got, _ := json.Marshal(Missing())
	if !strings.Contains(string(got), `"found":false`) || !strings.Contains(string(got), `"tests":[]`) {
		t.Fatalf("Missing = %s", got)
	}
}

func TestListMachine(t *testing.T) {
	tests := []struct {
		name  string
		local Local
		want  string
	}{
		{
			name:  "nothing set: the default port, which may give way",
			local: Local{},
			want:  `{"port":23357,"portFixed":false,"secrets":[]}`,
		},
		{
			name: "secrets by name only, never their values",
			local: Local{
				DockerHost:  "unix:///var/run/docker.sock",
				RuntimePort: 24000,
				Secrets:     map[string]string{"Z_TOKEN": "z-value", "CLAUDE_CODE_OAUTH_TOKEN": "secret-value"},
				Report:      Report{Format: "html"},
				Delivery:    Delivery{How: "merge"},
			},
			want: `{"port":24000,"portFixed":true,"dockerHost":"unix:///var/run/docker.sock",` +
				`"secrets":["CLAUDE_CODE_OAUTH_TOKEN","Z_TOKEN"],"report":{"format":"html"},"delivery":{"how":"merge"}}`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := json.Marshal(ListMachine(tt.local))
			if err != nil || string(got) != tt.want {
				t.Fatalf("ListMachine = %s, %v\nwant   %s", got, err, tt.want)
			}
			if strings.Contains(string(got), "value") {
				t.Fatalf("ListMachine shows a secret's value: %s", got)
			}
		})
	}
}
