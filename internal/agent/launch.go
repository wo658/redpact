package agent

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/wo658/redpact/internal/evidence"
)

// DefaultTimeout bounds an agent when Launcher.Timeout is zero.
const DefaultTimeout = 30 * time.Minute

// tailBytes is how much of the end of an agent's output Judge reads.
const tailBytes = 64 << 10

// Executor runs an agent's CLI without a shell, in its own process group,
// stopping the group when ctx ends. started is false when the program could
// not be started at all.
type Executor interface {
	Exec(ctx context.Context, c Command, env []string, stdin io.Reader, out io.Writer) (code int, started bool, err error)
}

// Store keeps agent records and logs.
type Store interface {
	SaveAgent(r evidence.AgentRecord) error
	CreateAgentLog(id string) (io.WriteCloser, error)
}

// Code names why a start was refused.
type Code string

const (
	// Busy is a checkout that already has an agent running.
	Busy Code = "agent_running"
	// Invalid is a request Build or Start cannot use.
	Invalid Code = "invalid_request"
	// NotSupported is a role or CLI this build cannot start safely.
	NotSupported Code = "not_supported"
)

// Error is a refused start.
type Error struct {
	Code Code
	Err  error
}

func (e *Error) Error() string { return string(e.Code) + ": " + e.Err.Error() }

func (e *Error) Unwrap() error { return e.Err }

// Launcher starts agents. Use it through a pointer; the zero value of the
// unexported fields is ready.
type Launcher struct {
	Exec  Executor
	Store Store
	Clock evidence.Clock
	// Random supplies the random part of agent IDs.
	Random io.Reader
	// Env is the runtime's environment; Env filters it.
	Env []string
	// Token returns the stored setup token (secrets.CLAUDE_CODE_OAUTH_TOKEN
	// in config.json), read at each start so a change applies to the next
	// agent; nil or "" means the CLI's own login.
	Token func() string
	// Timeout bounds each agent; zero means DefaultTimeout.
	Timeout time.Duration
	// Events, when set, hears each agent start, speak and end.
	Events evidence.Publisher
	// Instructions returns the person's instructions for an agent of spec,
	// added to the first prompt of a conversation; nil or
	// "" adds nothing.
	Instructions func(spec Spec) string

	mu sync.Mutex
	// running maps a checkout to the agent working for it.
	running map[string]runningAgent
}

type runningAgent struct {
	id     string
	cancel context.CancelFunc
}

// Request asks for one agent start.
type Request struct {
	// Checkout is the checkout the agent works for; one agent runs per
	// checkout at a time.
	Checkout string
	Spec     Spec
	// Prompt goes to the CLI's standard input.
	Prompt string
	// Message is the person's question to an ask agent and ReportVersion
	// the report version it reviews, kept in its record.
	Message       string
	ReportVersion int
}

// Check reports whether Start would refuse req as it is now, with the same
// *Error, and starts nothing. A caller that starts the agent later, like
// the merge manager, can refuse a request while someone still waits for
// the answer.
func (s *Launcher) Check(req Request) error {
	if _, err := build(req); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.busy(req.Checkout)
}

// build checks a request and returns the command it asks for.
func build(req Request) (Command, error) {
	if req.Checkout == "" || strings.TrimSpace(req.Prompt) == "" {
		return Command{}, &Error{Code: Invalid, Err: errors.New("checkout and prompt are required")}
	}
	cmd, err := Build(req.Spec)
	if errors.Is(err, ErrUnsupported) {
		return Command{}, &Error{Code: NotSupported, Err: err}
	}
	if err != nil {
		return Command{}, &Error{Code: Invalid, Err: err}
	}
	return cmd, nil
}

// busy refuses a checkout that already has an agent. s.mu must be held.
func (s *Launcher) busy(checkout string) error {
	if _, running := s.running[checkout]; running {
		return &Error{Code: Busy, Err: fmt.Errorf("checkout %s already has an agent running", checkout)}
	}
	return nil
}

// Start records and starts an agent and returns its first record at once.
// The final record arrives on the channel when the agent ends; ctx bounds
// the agent's whole life, so pass the runtime's, not a request's.
func (s *Launcher) Start(ctx context.Context, req Request) (evidence.AgentRecord, <-chan evidence.AgentRecord, error) {
	cmd, err := build(req)
	if err != nil {
		return evidence.AgentRecord{}, nil, err
	}
	random := make([]byte, evidence.RandomBytes)
	if _, err := io.ReadFull(s.Random, random); err != nil {
		return evidence.AgentRecord{}, nil, err
	}
	timeout := s.Timeout
	if timeout == 0 {
		timeout = DefaultTimeout
	}
	// A resumed conversation was given its skills and instructions when it started.
	prompt := req.Prompt
	if !req.Spec.Resume {
		if req.Spec.Harness != evidence.HarnessClaude && req.Spec.Plugin != "" {
			prompt += pluginSkills(req.Spec.Role, req.Spec.Plugin)
		}
		if s.Instructions != nil {
			prompt += s.Instructions(req.Spec)
		}
	}
	stdin, err := FormatPrompt(req.Spec.Harness, prompt)
	if err != nil {
		return evidence.AgentRecord{}, nil, err
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.busy(req.Checkout); err != nil {
		return evidence.AgentRecord{}, nil, err
	}
	// One read, so the record and the environment agree.
	token := ""
	if s.Token != nil {
		token = s.Token()
	}
	now := s.Clock.Now()
	rec := evidence.AgentRecord{
		ID:        evidence.RunID(now, random),
		Checkout:  req.Checkout,
		Role:      req.Spec.Role,
		Harness:   req.Spec.Harness,
		SignIn:    SignInOf(req.Spec.Harness, token),
		State:     evidence.AgentStateRunning,
		StartedAt: now,
		Session:   req.Spec.Session,
		Message:   req.Message,
		// The record is the agent's, so the version goes with it.
		ReportVersion: req.ReportVersion,
	}
	log, err := s.Store.CreateAgentLog(rec.ID)
	if err != nil {
		return evidence.AgentRecord{}, nil, err
	}
	if err := s.Store.SaveAgent(rec); err != nil {
		log.Close()
		return evidence.AgentRecord{}, nil, err
	}
	runCtx, cancel := context.WithTimeout(ctx, timeout)
	if s.running == nil {
		s.running = map[string]runningAgent{}
	}
	s.running[req.Checkout] = runningAgent{id: rec.ID, cancel: cancel}
	s.publish(evidence.AgentStarted, rec)
	env := Env(s.Env, req.Spec.Harness, token)
	done := make(chan evidence.AgentRecord, 1)
	go func() {
		defer close(done)
		done <- s.run(runCtx, rec, cmd, env, stdin, log)
	}()
	return rec, done, nil
}

func (s *Launcher) run(ctx context.Context, rec evidence.AgentRecord, cmd Command, env []string, prompt string, log io.WriteCloser) evidence.AgentRecord {
	var fold thinkingFold
	tail := &tailWriter{max: tailBytes}
	lines := &lineWriter{each: func(line []byte) {
		if rec.Session == "" {
			if sid := SessionID(line); sid != "" {
				rec.Session = sid
			}
		}
		if len(fold.next(Items(line))) > 0 {
			s.publish(evidence.AgentOutput, rec)
		}
	}}
	code, started, _ := s.Exec.Exec(ctx, cmd, env, strings.NewReader(prompt), io.MultiWriter(log, tail, lines))
	lines.flush()
	// The error only repeats what started and code say; the log has the rest.
	stopped := ctx.Err() != nil
	rec.State = Judge(Exit{Started: started, Code: code, Stopped: stopped, Tail: tail.buf})
	log.Close()

	s.mu.Lock()
	s.running[rec.Checkout].cancel()
	delete(s.running, rec.Checkout)
	s.mu.Unlock()

	end := s.Clock.Now()
	rec.EndedAt = &end
	if started {
		rec.ExitCode = &code
	}

	// A record that cannot be saved still reaches the caller, which has the
	// worktree to check either way.
	_ = s.Store.SaveAgent(rec)
	s.publish(evidence.AgentFinished, rec)
	return rec
}

// publish announces an agent event; readers fetch what the agent said.
func (s *Launcher) publish(t evidence.EventType, rec evidence.AgentRecord) {
	if s.Events == nil {
		return
	}
	s.Events.Publish(evidence.Event{Type: t, At: s.Clock.Now(), CheckoutID: rec.Checkout, AgentID: rec.ID})
}

// Stop stops the running agent with the ID id and reports whether there was
// one; it then ends as failed.
func (s *Launcher) Stop(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, a := range s.running {
		if a.id == id {
			a.cancel()
			return true
		}
	}
	return false
}

// Running returns the ID of the agent working for checkout, or "".
func (s *Launcher) Running(checkout string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.running[checkout].id
}

// lineWriter hands each whole line written to it to each; flush hands on
// a last line without a newline.
type lineWriter struct {
	each func(line []byte)
	buf  []byte
}

func (w *lineWriter) Write(p []byte) (int, error) {
	w.buf = append(w.buf, p...)
	for {
		i := bytes.IndexByte(w.buf, '\n')
		if i < 0 {
			return len(p), nil
		}
		w.each(w.buf[:i])
		w.buf = w.buf[i+1:]
	}
}

func (w *lineWriter) flush() {
	if len(w.buf) > 0 {
		w.each(w.buf)
		w.buf = nil
	}
}

// tailWriter keeps the last max bytes written to it.
type tailWriter struct {
	max int
	buf []byte
}

func (w *tailWriter) Write(p []byte) (int, error) {
	w.buf = append(w.buf, p...)
	if over := len(w.buf) - w.max; over > 0 {
		w.buf = append(w.buf[:0], w.buf[over:]...)
	}
	return len(p), nil
}

// pluginSkills loads the unpacked plugin's skill text for CLIs that have no
// --plugin-dir flag, keeping plugin/ and merge-plugin/ as the single source.
func pluginSkills(role evidence.Role, pluginDir string) string {
	var paths []string
	switch role {
	case evidence.RoleMerge:
		paths = []string{
			filepath.Join(pluginDir, "skills", "resolve-conflicts", "SKILL.md"),
			filepath.Join(pluginDir, "skills", "repair-tests", "SKILL.md"),
		}
	case evidence.RoleSetup:
		paths = []string{
			filepath.Join(pluginDir, "skills", "redpact", "SKILL.md"),
			filepath.Join(pluginDir, "skills", "redpact", "references", "setup.md"),
		}
	default:
		return ""
	}
	var b strings.Builder
	for _, p := range paths {
		data, err := os.ReadFile(p)
		if err != nil || len(bytes.TrimSpace(data)) == 0 {
			continue
		}
		b.WriteString("\n\n---\n\n")
		b.Write(bytes.TrimSpace(data))
		b.WriteByte('\n')
	}
	return b.String()
}
