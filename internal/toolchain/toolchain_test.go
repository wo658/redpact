package toolchain

import (
	"reflect"
	"testing"
)

func folder(dir string, files ...string) Folder {
	return Folder{Dir: dir, Files: files}
}

func npm(dir, scripts string, files ...string) Folder {
	f := folder(dir, append(files, "package.json")...)
	f.PackageJSON = []byte(`{"scripts": ` + scripts + `}`)
	return f
}

func TestDetect(t *testing.T) {
	tests := []struct {
		name string
		snap Snapshot
		want []Test
	}{
		{
			name: "nothing known",
			snap: Snapshot{Folders: []Folder{folder("", "README.md")}},
			want: nil,
		},
		{
			name: "one tool is the unit test",
			snap: Snapshot{Folders: []Folder{folder("", "go.mod")}},
			want: []Test{{Name: "unit", Command: "go test ./..."}},
		},
		{
			name: "gradle wrapper wins over gradle",
			snap: Snapshot{Folders: []Folder{folder("", "gradlew", "build.gradle.kts", "settings.gradle.kts")}},
			want: []Test{{Name: "unit", Command: "./gradlew test"}},
		},
		{
			name: "gradle without wrapper",
			snap: Snapshot{Folders: []Folder{folder("", "build.gradle")}},
			want: []Test{{Name: "unit", Command: "gradle test"}},
		},
		{
			name: "maven wrapper and maven",
			snap: Snapshot{Folders: []Folder{folder("api", "pom.xml", "mvnw"), folder("batch", "pom.xml")}},
			want: []Test{
				{Name: "api", Dir: "api", Command: "./mvnw test"},
				{Name: "batch", Dir: "batch", Command: "mvn test"},
			},
		},
		{
			name: "package manager from the lockfile",
			snap: Snapshot{Folders: []Folder{npm("", `{"test": "vitest run"}`, "pnpm-lock.yaml")}},
			want: []Test{{Name: "unit", Command: "pnpm test"}},
		},
		{
			name: "yarn and npm",
			snap: Snapshot{Folders: []Folder{
				npm("app", `{"test": "jest"}`, "yarn.lock"),
				npm("site", `{"test": "vitest run"}`),
			}},
			want: []Test{
				{Name: "app", Dir: "app", Command: "yarn test"},
				{Name: "site", Dir: "site", Command: "npm test"},
			},
		},
		{
			name: "workspace lockfile at the root",
			snap: Snapshot{Folders: []Folder{folder("", "pnpm-lock.yaml"), npm("web", `{"test": "vitest run"}`)}},
			want: []Test{{Name: "unit", Dir: "web", Command: "pnpm test"}},
		},
		{
			name: "npm placeholder test script is not a test",
			snap: Snapshot{Folders: []Folder{npm("", `{"test": "echo \"Error: no test specified\" && exit 1"}`)}},
			want: nil,
		},
		{
			name: "package without a test script",
			snap: Snapshot{Folders: []Folder{npm("", `{"build": "tsc"}`)}},
			want: nil,
		},
		{
			name: "unreadable package.json is skipped",
			snap: Snapshot{Folders: []Folder{{Dir: "", Files: []string{"package.json"}, PackageJSON: []byte("{")}}},
			want: nil,
		},
		{
			name: "cargo and pytest",
			snap: Snapshot{Folders: []Folder{folder("core", "Cargo.toml"), folder("ml", "pyproject.toml", "uv.lock"), folder("tools", "pytest.ini")}},
			want: []Test{
				{Name: "core", Dir: "core", Command: "cargo test"},
				{Name: "ml", Dir: "ml", Command: "uv run pytest"},
				{Name: "tools", Dir: "tools", Command: "pytest"},
			},
		},
		{
			name: "a root tool covers the same tool below it",
			snap: Snapshot{Folders: []Folder{folder("", "go.mod"), folder("tools", "go.mod")}},
			want: []Test{{Name: "unit", Command: "go test ./..."}},
		},
		{
			name: "root tools are named by tool, folders by folder",
			snap: Snapshot{Folders: []Folder{folder("", "go.mod"), npm("web", `{"test": "vitest run"}`, "package-lock.json")}},
			want: []Test{
				{Name: "go", Command: "go test ./..."},
				{Name: "web", Dir: "web", Command: "npm test"},
			},
		},
		{
			name: "two tools in one folder get distinct names",
			snap: Snapshot{Folders: []Folder{folder("svc", "go.mod"), npm("svc", `{"test": "jest"}`)}},
			want: []Test{
				{Name: "svc", Dir: "svc", Command: "go test ./..."},
				{Name: "svc-npm", Dir: "svc", Command: "npm test"},
			},
		},
		{
			name: "folder names become valid test names",
			snap: Snapshot{Folders: []Folder{folder("My App", "go.mod"), folder("ops", "Cargo.toml")}},
			want: []Test{
				{Name: "my-app", Dir: "My App", Command: "go test ./..."},
				{Name: "ops", Dir: "ops", Command: "cargo test"},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := Detect(tt.snap)
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Detect() = %#v\nwant %#v", got, tt.want)
			}
		})
	}
}
