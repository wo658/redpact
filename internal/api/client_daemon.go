package api

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/wo658/redpact/internal/config"
	"github.com/wo658/redpact/internal/evidence"
	"github.com/wo658/redpact/internal/store"
)

// ErrLocked means another runtime holds the lock.
var ErrLocked = errors.New("another runtime is running")

// Info is runtime.json.
type Info struct {
	Version   string    `json:"version"`
	PID       int       `json:"pid"`
	Addr      string    `json:"addr"`
	Token     string    `json:"token"`
	StartedAt time.Time `json:"startedAt"`
}

func infoPath(home string) string { return filepath.Join(home, "runtime.json") }

// Lock takes runtime.lock for as long as the runtime runs. The lock is
// released by the returned function or when the process exits.
func Lock(home string) (func(), error) {
	if err := os.MkdirAll(home, 0o700); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(filepath.Join(home, "runtime.lock"), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		f.Close()
		if errors.Is(err, syscall.EWOULDBLOCK) {
			return nil, ErrLocked
		}
		return nil, err
	}
	return func() {
		_ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
		f.Close()
	}, nil
}

// ReadInfo reads runtime.json. Without a runtime the error is
// fs.ErrNotExist.
func ReadInfo(home string) (Info, error) {
	data, err := os.ReadFile(infoPath(home))
	if err != nil {
		return Info{}, err
	}
	var info Info
	if err := json.Unmarshal(data, &info); err != nil {
		return Info{}, fmt.Errorf("runtime.json: %w", err)
	}
	return info, nil
}

// WriteInfo writes runtime.json, readable only by the user since it holds
// the token.
func WriteInfo(home string, info Info) error {
	data, err := json.Marshal(info)
	if err != nil {
		return err
	}
	return store.WriteFileAtomic(infoPath(home), data, 0o600)
}

// RemoveInfo removes runtime.json if it still names the runtime with pid.
func RemoveInfo(home string, pid int) {
	if info, err := ReadInfo(home); err == nil && info.PID == pid {
		os.Remove(infoPath(home))
	}
}

// Error is an error the runtime reported, or a problem reaching it.
type Error struct {
	Status  int
	Code    string
	Message string
}

func (e *Error) Error() string { return e.Message }

// ErrorCode returns the error code of the run model.
func (e *Error) ErrorCode() string { return e.Code }

// Client talks to one runtime.
type Client struct {
	Addr  string
	Token string
	// HTTP defaults to a client without a timeout, since event streams
	// stay open; calls are bounded by their context.
	HTTP *http.Client
	// Poll is how often Test checks the run in case the event stream
	// misses its end.
	Poll time.Duration
}

func clientFor(info Info) Client {
	return Client{Addr: info.Addr, Token: info.Token}
}

func (c Client) http() *http.Client {
	if c.HTTP != nil {
		return c.HTTP
	}
	return http.DefaultClient
}

// Link is the web page of a run.
func (c Client) Link(runID string) string {
	return "http://" + c.Addr + "/#/runs/" + url.PathEscape(runID)
}

// OpenURL signs the browser in and shows the web UI. It carries a one-time
// code rather than the token, so the token stays out of browser history and
// process lists.
func (c Client) OpenURL(ctx context.Context) (string, error) {
	var out struct {
		Code string `json:"code"`
	}
	if err := c.call(ctx, http.MethodPost, "/api/sign-in-codes", nil, &out); err != nil {
		return "", err
	}
	return "http://" + c.Addr + "/?code=" + url.QueryEscape(out.Code), nil
}

func (c Client) request(ctx context.Context, method, path string, body any) (*http.Request, error) {
	var r io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		r = bytes.NewReader(data)
	}
	req, err := http.NewRequestWithContext(ctx, method, "http://"+c.Addr+path, r)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+c.Token)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	return req, nil
}

// call sends a JSON request and decodes a JSON answer into out.
func (c Client) call(ctx context.Context, method, path string, body, out any) error {
	req, err := c.request(ctx, method, path, body)
	if err != nil {
		return err
	}
	resp, err := c.http().Do(req)
	if err != nil {
		return &Error{Code: "internal", Message: fmt.Sprintf("cannot reach the runtime: %v", err)}
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return apiError(resp)
	}
	if out == nil {
		return nil
	}
	return json.NewDecoder(resp.Body).Decode(out)
}

// answer sends a JSON request whose answer is a command's output. A
// refusal carries its error in that same object, so the body is decoded
// into out whatever the status; answered says whether out then holds an
// answer.
func (c Client) answer(ctx context.Context, method, path string, body, out any, answered func() bool) error {
	req, err := c.request(ctx, method, path, body)
	if err != nil {
		return err
	}
	resp, err := c.http().Do(req)
	if err != nil {
		return &Error{Code: "internal", Message: fmt.Sprintf("cannot reach the runtime: %v", err)}
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return &Error{Status: resp.StatusCode, Code: "internal", Message: fmt.Sprintf("cannot read the runtime's answer: %v", err)}
	}
	if json.Unmarshal(data, out) == nil && answered() {
		return nil
	}
	return &Error{Status: resp.StatusCode, Code: "internal", Message: "runtime answered " + resp.Status + " without an answer"}
}

func apiError(resp *http.Response) error {
	var body struct {
		Error struct{ Code, Message string }
	}
	_ = json.NewDecoder(resp.Body).Decode(&body)
	if body.Error.Code == "" {
		body.Error.Code = "internal"
		body.Error.Message = "runtime answered " + resp.Status
	}
	return &Error{Status: resp.StatusCode, Code: body.Error.Code, Message: body.Error.Message}
}

// Health returns the runtime's version.
func (c Client) Health(ctx context.Context) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	var out struct{ Version string }
	err := c.call(ctx, http.MethodGet, "/api/health", nil, &out)
	return out.Version, err
}

// Shutdown asks the runtime to stop after its current runs.
func (c Client) Shutdown(ctx context.Context) error {
	return c.call(ctx, http.MethodPost, "/api/shutdown", nil, nil)
}

// Run returns one run.
func (c Client) Run(ctx context.Context, id string) (evidence.Run, error) {
	var run evidence.Run
	err := c.call(ctx, http.MethodGet, "/api/runs/"+url.PathEscape(id), nil, &run)
	return run, err
}

// Test starts a run, passes its events to progress until it finishes and
// returns the finished run. Canceling ctx stops waiting; the run goes on in
// the runtime.
func (c Client) Test(ctx context.Context, dir string, names []string, sc config.Scope, env []string, progress func(evidence.Event)) (evidence.Run, error) {
	if progress == nil {
		progress = func(evidence.Event) {}
	}
	var run evidence.Run
	body := map[string]any{"dir": dir, "names": names, "env": env}
	if sc != "" {
		body["scope"] = sc
	}
	if err := c.call(ctx, http.MethodPost, "/api/runs", body, &run); err != nil {
		return run, err
	}

	wctx, cancel := context.WithCancel(ctx)
	defer cancel()
	watched := make(chan error, 1)
	go func() { watched <- c.watch(wctx, run.ID, progress) }()

	poll := c.Poll
	if poll <= 0 {
		poll = 2 * time.Second
	}
	ticker := time.NewTicker(poll)
	defer ticker.Stop()
	doneOnce := false
	for {
		select {
		case err := <-watched:
			got, gerr := c.Run(ctx, run.ID)
			if gerr != nil {
				return run, gerr
			}
			if err != nil && !ended(got) {
				return got, &Error{Code: "internal", Message: err.Error()}
			}
			return got, nil
		case <-ticker.C:
			got, err := c.Run(ctx, run.ID)
			if err != nil || !ended(got) {
				continue
			}
			// Give the stream one more period to deliver the last logs.
			if doneOnce {
				cancel()
				<-watched //nolint:errcheck // cancelled above; the error is expected
				return got, nil
			}
			doneOnce = true
		case <-ctx.Done():
			cancel()
			<-watched //nolint:errcheck // cancelled above; the error is expected
			return run, ctx.Err()
		}
	}
}

func ended(run evidence.Run) bool {
	return run.Status == evidence.Finished || run.Status == evidence.Canceled
}

// watch streams a run's events from the first one kept until run.finished.
func (c Client) watch(ctx context.Context, runID string, progress func(evidence.Event)) error {
	req, err := c.request(ctx, http.MethodGet, "/api/events?run="+url.QueryEscape(runID), nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "text/event-stream")
	req.Header.Set("Last-Event-ID", "0")
	resp, err := c.http().Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return apiError(resp)
	}
	r := bufio.NewReaderSize(resp.Body, 64*1024)
	var data strings.Builder
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			return fmt.Errorf("the runtime's event stream ended: %w", err)
		}
		line = strings.TrimRight(line, "\r\n")
		switch {
		case strings.HasPrefix(line, "data:"):
			data.WriteString(strings.TrimPrefix(strings.TrimPrefix(line, "data:"), " "))
		case line == "" && data.Len() > 0:
			var e evidence.Event
			if err := json.Unmarshal([]byte(data.String()), &e); err == nil {
				progress(e)
				if e.Type == evidence.RunFinished {
					return nil
				}
			}
			data.Reset()
		}
	}
}

// Connector finds the runtime, starting or replacing it when needed.
type Connector struct {
	Home    string
	Version string
	// Spawn starts `redpact serve` in the background.
	Spawn func() error
	// StartTimeout and StopTimeout bound waiting for a runtime to come up
	// and an old one to go away.
	StartTimeout time.Duration
	StopTimeout  time.Duration
}

// Connect returns a client for a runtime of this version: the running one,
// a new one when none answers, or a new one after asking a runtime of
// another version to stop.
func (c Connector) Connect(ctx context.Context) (Client, error) {
	info, err := ReadInfo(c.Home)
	if err == nil {
		client := clientFor(info)
		version, herr := client.Health(ctx)
		switch {
		case herr == nil && version == c.Version:
			return client, nil
		case herr == nil:
			if err := c.replace(ctx, client, info); err != nil {
				return Client{}, err
			}
		}
		// A runtime that does not answer left a stale file behind.
	}
	if c.Spawn == nil {
		return Client{}, &Error{Code: "internal", Message: "no runtime is running"}
	}
	if err := c.Spawn(); err != nil {
		return Client{}, &Error{Code: "internal", Message: fmt.Sprintf("cannot start the runtime: %v", err)}
	}
	return c.awaitStart(ctx)
}

// replace asks a runtime of another version to stop and waits until it has
// given up runtime.json.
func (c Connector) replace(ctx context.Context, client Client, old Info) error {
	if err := client.Shutdown(ctx); err != nil {
		return &Error{Code: "runtime_mismatch", Message: fmt.Sprintf("runtime %s is running and did not stop: %v", old.Version, err)}
	}
	timeout := c.StopTimeout
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		info, err := ReadInfo(c.Home)
		if err != nil || info.PID != old.PID || info.Addr != old.Addr {
			return nil
		}
		if err := sleep(ctx, 25*time.Millisecond); err != nil {
			return err
		}
	}
	return &Error{Code: "runtime_mismatch", Message: fmt.Sprintf("runtime %s is still finishing its runs; try again later", old.Version)}
}

func (c Connector) awaitStart(ctx context.Context) (Client, error) {
	timeout := c.StartTimeout
	if timeout <= 0 {
		timeout = 15 * time.Second
	}
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if info, err := ReadInfo(c.Home); err == nil {
			client := clientFor(info)
			if version, err := client.Health(ctx); err == nil {
				if version != c.Version {
					return Client{}, &Error{Code: "runtime_mismatch", Message: fmt.Sprintf("runtime %s started instead of %s", version, c.Version)}
				}
				return client, nil
			}
		}
		if err := sleep(ctx, 25*time.Millisecond); err != nil {
			return Client{}, err
		}
	}
	return Client{}, &Error{Code: "internal", Message: fmt.Sprintf("the runtime did not start; see %s", filepath.Join(c.Home, "runtime.log"))}
}

func sleep(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
