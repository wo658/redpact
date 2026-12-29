package evidence

import (
	"slices"
	"strings"
)

// allowed are variables every test command may need to find its tools.
var allowed = []string{
	"PATH", "HOME", "USER", "LOGNAME", "SHELL", "TERM", "TZ", "LANG", "TMPDIR",
	"XDG_CACHE_HOME", "XDG_CONFIG_HOME", "XDG_DATA_HOME",
	"JAVA_HOME", "GRADLE_USER_HOME", "MAVEN_HOME", "SDKMAN_DIR",
	"GOPATH", "GOROOT", "GOCACHE", "GOMODCACHE", "GOFLAGS", "GOPROXY", "GOPRIVATE", "GONOSUMDB", "GOTOOLCHAIN",
	"NVM_DIR", "NVM_BIN", "ASDF_DIR", "ASDF_DATA_DIR", "PYENV_ROOT", "VIRTUAL_ENV",
	"CARGO_HOME", "RUSTUP_HOME",
}

// allowedPrefixes are families of allowed variables.
var allowedPrefixes = []string{"LC_"}

// secretWords mark a name as a secret wherever they appear in it.
var secretWords = []string{"TOKEN", "SECRET", "PASSWORD", "PASSWD", "CREDENTIAL", "PRIVATE"}

// secretParts mark a name as a secret when they are a whole _-separated part.
var secretParts = []string{"KEY", "KEYS", "APIKEY", "AUTHKEY"}

// FilterEnv keeps the allowed variables of env plus the passthrough names, in
// env's order. Allowed names that look like secrets are dropped; a
// passthrough name is kept even then because the repository asked for it.
// The result is never nil, so a command never inherits the full environment.
func FilterEnv(env, passthrough []string) []string {
	out := []string{}
	for _, kv := range env {
		name, _, ok := strings.Cut(kv, "=")
		if !ok || name == "" {
			continue
		}
		if slices.Contains(passthrough, name) || (allow(name) && !SecretEnv(name)) {
			out = append(out, kv)
		}
	}
	return out
}

// incidental are allowed variables that differ from shell to shell without
// deciding a test's result.
var incidental = []string{"TERM", "SHELL", "TMPDIR", "USER", "LOGNAME"}

// DecidingEnv keeps the variables of FilterEnv that can decide a test's
// result, such as the PATH its tools are found on.
func DecidingEnv(env, passthrough []string) []string {
	return slices.DeleteFunc(FilterEnv(env, passthrough), func(kv string) bool {
		name, _, _ := strings.Cut(kv, "=")
		return slices.Contains(incidental, name) && !slices.Contains(passthrough, name)
	})
}

func allow(name string) bool {
	if slices.Contains(allowed, name) {
		return true
	}
	for _, p := range allowedPrefixes {
		if strings.HasPrefix(name, p) {
			return true
		}
	}
	return false
}

// SecretEnv reports whether a variable name looks like it holds a secret.
func SecretEnv(name string) bool {
	upper := strings.ToUpper(name)
	for _, w := range secretWords {
		if strings.Contains(upper, w) {
			return true
		}
	}
	for _, part := range strings.Split(upper, "_") {
		if slices.Contains(secretParts, part) {
			return true
		}
	}
	return false
}

// ApplyEnv sets fixed values over env: existing names are replaced in place and
// new ones are added in name order.
func ApplyEnv(env []string, set map[string]string) []string {
	out := slices.Clone(env)
	done := map[string]bool{}
	for i, kv := range out {
		name, _, _ := strings.Cut(kv, "=")
		if v, ok := set[name]; ok {
			out[i] = name + "=" + v
			done[name] = true
		}
	}
	var names []string
	for name := range set {
		if !done[name] {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	for _, name := range names {
		out = append(out, name+"="+set[name])
	}
	return out
}

// PickEnv keeps only the named variables of env, in env's order. A test that
// runs in a container gets this instead of FilterEnv: the host's PATH, HOME
// and tool folders mean nothing there. The result is never
// nil.
func PickEnv(env, names []string) []string {
	out := []string{}
	for _, kv := range env {
		name, _, ok := strings.Cut(kv, "=")
		if ok && slices.Contains(names, name) {
			out = append(out, kv)
		}
	}
	return out
}
