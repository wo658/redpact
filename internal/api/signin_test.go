package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/wo658/redpact/internal/proc"
)

// setupToken stands for a token from `claude setup-token`.
const setupToken = "sk-ant-oat01-sample_token_for_tests_1"

// memSecrets is config.json's secrets and agent.cli in memory; err makes every call fail.
type memSecrets struct {
	values map[string]string
	cli    string
	err    error
}

func (m *memSecrets) Secret(name string) (string, error) {
	if m.err != nil {
		return "", m.err
	}
	return m.values[name], nil
}

func (m *memSecrets) SetSecret(name, value string) error {
	if m.err != nil {
		return m.err
	}
	if value == "" {
		delete(m.values, name)
		return nil
	}
	m.values[name] = value
	return nil
}

func (m *memSecrets) AgentCLI() (string, error) {
	if m.err != nil {
		return "", m.err
	}
	return m.cli, nil
}

func (m *memSecrets) SetAgentCLI(cli string) error {
	if m.err != nil {
		return m.err
	}
	m.cli = cli
	return nil
}

func TestSignInRoutes(t *testing.T) {
	tests := []struct {
		name       string
		stored     string
		storeErr   error
		method     string
		path       string
		body       string
		want       int
		wantBody   string
		wantCode   string
		wantStored string
	}{
		{name: "login", method: "GET", path: "/api/v1/agentSignIn", want: 200, wantBody: `{"harness":"claude","way":"login","tokenStored":false}`},
		{name: "token stored", stored: setupToken, method: "GET", path: "/api/v1/agentSignIn", want: 200, wantBody: `{"harness":"claude","way":"token","tokenStored":true}`, wantStored: setupToken},
		{name: "broken config.json", storeErr: errors.New("config.json: invalid character"), method: "GET", path: "/api/v1/agentSignIn", want: 500, wantCode: "config_error"},
		{name: "store", method: "PUT", path: "/api/v1/agentSignIn/token", body: `{"token": "` + setupToken + `"}`, want: 200, wantBody: `{"harness":"claude","way":"token","tokenStored":true}`, wantStored: setupToken},
		{name: "replace", stored: "sk-ant-old", method: "PUT", path: "/api/v1/agentSignIn/token", body: `{"token": "` + setupToken + `"}`, want: 200, wantBody: `{"harness":"claude","way":"token","tokenStored":true}`, wantStored: setupToken},
		{name: "store empty", method: "PUT", path: "/api/v1/agentSignIn/token", body: `{"token": ""}`, want: 400, wantCode: "invalid_token"},
		{name: "store with a newline", method: "PUT", path: "/api/v1/agentSignIn/token", body: `{"token": "` + setupToken + `\n"}`, want: 400, wantCode: "invalid_token"},
		{name: "store with a space", method: "PUT", path: "/api/v1/agentSignIn/token", body: `{"token": "sk-ant ` + setupToken + `"}`, want: 400, wantCode: "invalid_token"},
		{name: "store without JSON", method: "PUT", path: "/api/v1/agentSignIn/token", body: setupToken, want: 400, wantCode: "invalid_request"},
		{name: "store a number", method: "PUT", path: "/api/v1/agentSignIn/token", body: `{"token": 12}`, want: 400, wantCode: "invalid_request"},
		{name: "store into a broken config.json", storeErr: errors.New("config.json: invalid character"), method: "PUT", path: "/api/v1/agentSignIn/token", body: `{"token": "` + setupToken + `"}`, want: 500, wantCode: "config_error"},
		{name: "remove", stored: setupToken, method: "DELETE", path: "/api/v1/agentSignIn/token", want: 200, wantBody: `{"harness":"claude","way":"login","tokenStored":false}`},
		{name: "remove when none", method: "DELETE", path: "/api/v1/agentSignIn/token", want: 200, wantBody: `{"harness":"claude","way":"login","tokenStored":false}`},
		{name: "switch to codex", stored: setupToken, method: "PUT", path: "/api/v1/agentSignIn/harness", body: `{"harness": "codex"}`, want: 200, wantBody: `{"harness":"codex","way":"login","tokenStored":true}`, wantStored: setupToken},
		{name: "switch to agy", method: "PUT", path: "/api/v1/agentSignIn/harness", body: `{"harness": "agy"}`, want: 200, wantBody: `{"harness":"agy","way":"login","tokenStored":false}`},
		{name: "switch to unknown harness", method: "PUT", path: "/api/v1/agentSignIn/harness", body: `{"harness": "aider"}`, want: 400, wantCode: "invalid_request"},
		{name: "switch harness without JSON", method: "PUT", path: "/api/v1/agentSignIn/harness", body: `codex`, want: 400, wantCode: "invalid_request"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := newServer(t, nil)
			if tt.stored != "" {
				s.secrets.values["CLAUDE_CODE_OAUTH_TOKEN"] = tt.stored
			}
			s.secrets.err = tt.storeErr
			resp := s.do(t, tt.method, tt.path, tt.body, nil)
			body := readBody(t, resp)
			if resp.StatusCode != tt.want {
				t.Fatalf("status = %d, want %d: %s", resp.StatusCode, tt.want, body)
			}
			if tt.wantCode != "" {
				var out struct {
					Error struct{ Code, Message string }
				}
				if err := json.Unmarshal([]byte(body), &out); err != nil || out.Error.Code != tt.wantCode || out.Error.Message == "" {
					t.Fatalf("error body = %s, want code %s with a message", body, tt.wantCode)
				}
			}
			if tt.wantBody != "" && body != tt.wantBody+"\n" {
				t.Fatalf("body = %s, want %s", body, tt.wantBody)
			}
			if tt.storeErr == nil && s.secrets.values["CLAUDE_CODE_OAUTH_TOKEN"] != tt.wantStored {
				t.Fatalf("stored %q, want %q", s.secrets.values["CLAUDE_CODE_OAUTH_TOKEN"], tt.wantStored)
			}
		})
	}
}

// The token goes in and never comes out: not in a response, its headers,
// an event or a log line, whatever the request.
func TestSignInNeverShowsTheToken(t *testing.T) {
	var logs bytes.Buffer
	log.SetOutput(&logs)
	defer log.SetOutput(os.Stderr)
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))

	s := newServer(t, nil)
	requests := []struct{ method, path, body string }{
		{"PUT", "/api/v1/agentSignIn/token", `{"token": "` + setupToken + `"}`},
		{"GET", "/api/v1/agentSignIn", ""},
		{"PUT", "/api/v1/agentSignIn/token", `{"token": "` + setupToken + `\n"}`},
		{"PUT", "/api/v1/agentSignIn/token", `{"token": " ` + setupToken + `"}`},
		{"PUT", "/api/v1/agentSignIn/token", `{"token": "` + setupToken + `"`},
		{"PUT", "/api/v1/agentSignIn/token", `{"token": ["` + setupToken + `"]}`},
		{"PUT", "/api/v1/agentSignIn/token", setupToken},
		{"PUT", "/api/v1/agentSignIn/token", `{"token": "` + setupToken + `", "token2": 1}`},
		{"GET", "/api/v1/agentLimits", ""},
		{"GET", "/api/v1/agentSignIn/token", ""},
		{"DELETE", "/api/v1/agentSignIn/token", ""},
		{"GET", "/api/v1/agentSignIn", ""},
	}
	var seen strings.Builder
	for _, r := range requests {
		resp := s.do(t, r.method, r.path, r.body, nil)
		for k, v := range resp.Header {
			seen.WriteString(k + ": " + strings.Join(v, ",") + "\n")
		}
		seen.WriteString(readBody(t, resp))
	}
	// A config.json that breaks after the token went in.
	s.secrets.values["CLAUDE_CODE_OAUTH_TOKEN"] = setupToken
	s.secrets.err = errors.New("config.json: invalid character")
	for _, method := range []string{"GET", "PUT", "DELETE"} {
		path := "/api/v1/agentSignIn"
		body := ""
		if method != "GET" {
			path += "/token"
			body = `{"token": "` + setupToken + `"}`
		}
		seen.WriteString(readBody(t, s.do(t, method, path, body, nil)))
	}
	backlog, _, cancel := s.bus.Subscribe(0, true, "")
	cancel()
	for _, e := range backlog {
		data, _ := json.Marshal(e.Event)
		seen.Write(data)
	}
	seen.WriteString(logs.String())
	for _, part := range []string{setupToken, "sample_token_data"} {
		if strings.Contains(seen.String(), part) {
			t.Fatalf("the token shows up in what the API gave out:\n%s", seen.String())
		}
	}
}

func TestSignInNeedsAuthorization(t *testing.T) {
	s := newServer(t, nil)
	routes := []struct{ method, path, body string }{
		{"GET", "/api/v1/agentSignIn", ""},
		{"PUT", "/api/v1/agentSignIn/token", `{"token": "` + setupToken + `"}`},
		{"DELETE", "/api/v1/agentSignIn/token", ""},
		{"GET", "/api/v1/agentLimits", ""},
	}
	callers := []struct {
		name   string
		header map[string]string
		want   int
	}{
		{name: "no token", header: map[string]string{"Authorization": ""}, want: http.StatusUnauthorized},
		{name: "wrong token", header: map[string]string{"Authorization": "Bearer nope"}, want: http.StatusUnauthorized},
		{name: "another site", header: map[string]string{"Origin": "https://evil.example"}, want: http.StatusForbidden},
		{name: "another site with the cookie", header: map[string]string{"Authorization": "", "Cookie": s.tokenCookie() + "=" + token, "Origin": "https://evil.example"}, want: http.StatusForbidden}}
	for _, r := range routes {
		for _, c := range callers {
			t.Run(r.method+" "+r.path+" "+c.name, func(t *testing.T) {
				if resp := s.do(t, r.method, r.path, r.body, c.header); resp.StatusCode != c.want {
					t.Fatalf("status %d, want %d", resp.StatusCode, c.want)
				}
			})
		}
	}
	if len(s.secrets.values) != 0 {
		t.Fatalf("an unauthorized request stored %v", s.secrets.values)
	}
}

func TestAgentLimits(t *testing.T) {
	s := newServer(t, nil)
	body := readBody(t, s.do(t, "GET", "/api/v1/agentLimits", "", nil))
	want := `{"harness":"claude","timeoutMinutes":30,"unreadable":["~/.ssh","~/.aws","~/.config/gh","~/.gnupg","~/.docker"],"dataFolderUnreadable":true,"roles":[` +
		`{"role":"merge","writes":"worktree","tools":["Read","Grep","Glob","Edit","Write","Bash(git diff:*)","Bash(git status:*)","Bash(git log:*)","Bash(git show:*)","Skill(redpact-merge:resolve-conflicts)","Skill(redpact-merge:repair-tests)"],"denied":["WebFetch","WebSearch"],"network":"none"},` +
		`{"role":"ask","writes":"nothing","tools":["Read","Grep","Glob","Bash(git diff:*)","Bash(git status:*)","Bash(git log:*)","Bash(git show:*)"],"denied":["WebFetch","WebSearch","Edit","Write","NotebookEdit"],"network":"none"},` +
		`{"role":"setup","writes":"nothing","tools":["Read","Grep","Glob","Bash(git diff:*)","Bash(git status:*)","Bash(git log:*)","Bash(git show:*)","Skill(redpact:redpact)","Bash(redpact context:*)","Bash(redpact setup scan:*)"],"denied":["WebFetch","WebSearch","Edit","Write","NotebookEdit"],"network":"none"}]}`
	if body != want+"\n" {
		t.Fatalf("limits =\n%s\nwant\n%s", body, want)
	}
	s.secrets.cli = "agy"
	agyBody := readBody(t, s.do(t, "GET", "/api/v1/agentLimits", "", nil))
	if !strings.Contains(agyBody, `"harness":"agy"`) || !strings.Contains(agyBody, `"write_file(*)"`) {
		t.Fatalf("agy limits = %s", agyBody)
	}
}

// The browser sign-in routes answer the login's state and refuse a code
// that cannot go to the CLI. TestLoginRoutesStoreTheToken runs a whole one.
func TestLoginRoutes(t *testing.T) {
	tests := []struct {
		name, method, path, body string
		want                     int
		wantBody, wantCode       string
	}{
		{name: "none yet", method: "GET", path: "/api/v1/agentSignIn/login", want: 200, wantBody: `{"status":"none","wantsCode":false}`},
		{name: "cancel none", method: "DELETE", path: "/api/v1/agentSignIn/login", want: 200, wantBody: `{"status":"none","wantsCode":false}`},
		{name: "code without a login", method: "POST", path: "/api/v1/agentSignIn/login:submitCode", body: `{"code": "Ab3#x9"}`, want: 409, wantCode: "no_login"},
		{name: "code without JSON", method: "POST", path: "/api/v1/agentSignIn/login:submitCode", body: `Ab3`, want: 400, wantCode: "invalid_request"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := newServer(t, nil)
			resp := s.do(t, tt.method, tt.path, tt.body, nil)
			body := readBody(t, resp)
			if resp.StatusCode != tt.want {
				t.Fatalf("status = %d, want %d: %s", resp.StatusCode, tt.want, body)
			}
			if tt.wantBody != "" && body != tt.wantBody+"\n" {
				t.Fatalf("body = %s, want %s", body, tt.wantBody)
			}
			if tt.wantCode != "" && !strings.Contains(body, `"code":"`+tt.wantCode+`"`) {
				t.Fatalf("body = %s, want code %s", body, tt.wantCode)
			}
		})
	}
}

// setupTokenCLI plays `claude setup-token`: the sign-in screen, then the
// token once a code and Return arrive.
type setupTokenCLI struct {
	r *io.PipeReader
	w *io.PipeWriter

	mu    sync.Mutex
	typed string
}

const loginPage = "https://claude.com/cai/oauth/authorize?code=true&client_id=abc&response_type=code" +
	"&redirect_uri=https%3A%2F%2Fplatform.claude.com%2Foauth%2Fcode%2Fcallback&scope=user%3Ainference" +
	"&code_challenge=Xq2b8W1u5yQ0nH3kT7vR9sL4mE6cP2aZ1dF8gJ0hK3o&code_challenge_method=S256&state=Rk3m9Pq2Vx7Lw4Nz8Ty1Bc"

func (c *setupTokenCLI) Start(context.Context) (proc.Session, error) {
	c.r, c.w = io.Pipe()
	go func() {
		_, _ = io.WriteString(c.w, "Browser didn't open? Use the url below to sign in:\r\n\r\n"+loginPage+"\r\n\r\nPaste code here if prompted > ")
	}()
	return c, nil
}

func (c *setupTokenCLI) Read(p []byte) (int, error) { return c.r.Read(p) }

func (c *setupTokenCLI) Write(p []byte) (int, error) {
	c.mu.Lock()
	c.typed += string(p)
	entered := strings.HasSuffix(c.typed, "\r")
	c.mu.Unlock()
	if entered {
		go func() {
			_, _ = io.WriteString(c.w, "\r\n✓ Long-lived authentication token created successfully!\r\n\r\nYour OAuth token (valid for 1 year):\r\n\r\n"+
				setupToken+"\r\n\r\nStore this token securely. You won't be able to see it again.\r\n")
			_ = c.w.Close()
		}()
	}
	return len(p), nil
}

func (c *setupTokenCLI) Stop()       { _ = c.w.Close() }
func (c *setupTokenCLI) Wait() error { return nil }

// A browser sign-in through the routes: start, read the sign-in page, send
// its code, and the token is stored without ever coming back.
func TestLoginRoutesStoreTheToken(t *testing.T) {
	s := newServer(t, nil)
	cli := &setupTokenCLI{}
	s.signIns.Terminal = cli
	const code = "Ab3_x-Y9#Rk3m9Pq2"
	var seen strings.Builder
	call := func(method, path, body string, want int) map[string]any {
		t.Helper()
		resp := s.do(t, method, path, body, nil)
		text := readBody(t, resp)
		seen.WriteString(text)
		if resp.StatusCode != want {
			t.Fatalf("%s %s = %d, want %d: %s", method, path, resp.StatusCode, want, text)
		}
		var out map[string]any
		if err := json.Unmarshal([]byte(text), &out); err != nil {
			t.Fatalf("%s %s: %v: %s", method, path, err, text)
		}
		return out
	}
	// poll reads the login until it reaches status.
	poll := func(status string) map[string]any {
		t.Helper()
		deadline := time.Now().Add(2 * time.Second)
		for {
			l := call("GET", "/api/v1/agentSignIn/login", "", 200)
			if l["status"] == status {
				return l
			}
			if time.Now().After(deadline) {
				t.Fatalf("login = %v, want status %q", l, status)
			}
			time.Sleep(5 * time.Millisecond)
		}
	}

	if l := call("POST", "/api/v1/agentSignIn/login", "", 202); l["status"] != "starting" {
		t.Fatalf("start = %v", l)
	}
	if l := poll("open"); l["url"] != loginPage || l["wantsCode"] != true {
		t.Fatalf("open login = %v", l)
	}
	call("POST", "/api/v1/agentSignIn/login:submitCode", `{"code": "`+code+`"}`, 200)
	if l := poll("done"); l["url"] != nil || l["error"] != nil {
		t.Fatalf("done login = %v", l)
	}
	if l := call("GET", "/api/v1/agentSignIn", "", 200); l["way"] != "token" || l["tokenStored"] != true {
		t.Fatalf("sign-in state = %v", l)
	}
	if got := s.secrets.values["CLAUDE_CODE_OAUTH_TOKEN"]; got != setupToken {
		t.Fatalf("stored %q, want the CLI's token", got)
	}
	cli.mu.Lock()
	typed := cli.typed
	cli.mu.Unlock()
	if typed != code+"\r" {
		t.Fatalf("typed %q into the CLI, want the code then Return", typed)
	}
	for _, secret := range []string{setupToken, code} {
		if strings.Contains(seen.String(), secret) {
			t.Fatalf("a response repeats %q:\n%s", secret, seen.String())
		}
	}
}
