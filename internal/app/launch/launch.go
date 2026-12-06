// Package launch starts the agents Redpact runs itself (decisions 0007 and
// 0011) and records each start. It does not judge the agent's work: the
// caller checks the worktree once the agent has exited.
package launch

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"
	"time"

	"github.com/wo658/redpact/internal/domain/agent"
	"github.com/wo658/redpact/internal/domain/evidence"
	"github.com/wo658/redpact/internal/domain/ident"
)

// DefaultTimeout bounds an agent when Service.Timeout is zero.
const DefaultTimeout = 30 * time.Minute

// tailBytes is how much of the end of an agent's output Judge reads.
const tailBytes = 64 << 10

// Executor runs an agent's CLI without a shell, in its own process group,
// stopping the group when ctx ends. started is false when the program could
// not be started at all.
type Executor interface {
	Exec(ctx context.Context, c agent.Command, env []string, stdin io.Reader, out io.Writer) (code int, started bool, err error)
}

// Store keeps agent records and logs.
type Store interface {
	SaveAgent(r agent.Record) error
	CreateAgentLog(id string) (io.WriteCloser, error)
}

// Publisher announces runtime events.
type Publisher interface {
	Publish(e evidence.Event)
}

// Clock tells the time.
type Clock interface {
	Now() time.Time
}

// Code names why a start was refused.
type Code string

const (
	// Busy is a checkout that already has an agent running.
	Busy Code = "agent_running"
	// Invalid is a request agent.Build or Start cannot use.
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

// Service starts agents. Use it through a pointer; the zero value of the
// unexported fields is ready.
type Service struct {
	Exec  Executor
	Store Store
	Clock Clock
	// Random supplies the random part of agent IDs.
	Random io.Reader
	// Env is the runtime's environment; agent.Env filters it.
	Env []string
	// Token returns the stored setup token (secrets.CLAUDE_CODE_OAUTH_TOKEN
	// in config.json), read at each start so a change applies to the next
	// agent; nil or "" means the CLI's own login.
	Token func() string
	// Timeout bounds each agent; zero means DefaultTimeout.
	Timeout time.Duration
	// Events, when set, hears each agent start, speak and end (decision
	// 0018).
	Events Publisher
	// Instructions returns the person's instructions for an agent of spec,
	// added to the first prompt of a conversation (decision 0025); nil or
	// "" adds nothing.
	Instructions func(spec agent.Spec) string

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
	Spec     agent.Spec
	// Prompt goes to the CLI's standard input.
	Prompt string
	// Message is the person's question to an ask agent and ReportVersion
	// the report version it reviews, kept in its record (decision 0018).
	Message       string
	ReportVersion int
}

// Check reports whether Start would refuse req as it is now, with the same
// *Error, and starts nothing. A caller that starts the agent later, like
// the merge manager, can refuse a request while someone still waits for
// the answer.
func (s *Service) Check(req Request) error {
	if _, err := build(req); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.busy(req.Checkout)
}

// build checks a request and returns the command it asks for.
func build(req Request) (agent.Command, error) {
	if req.Checkout == "" || strings.TrimSpace(req.Prompt) == "" {
		return agent.Command{}, &Error{Code: Invalid, Err: errors.New("checkout and prompt are required")}
	}
	cmd, err := agent.Build(req.Spec)
	if errors.Is(err, agent.ErrUnsupported) {
		return agent.Command{}, &Error{Code: NotSupported, Err: err}
	}
	if err != nil {
		return agent.Command{}, &Error{Code: Invalid, Err: err}
	}
	return cmd, nil
}

// busy refuses a checkout that already has an agent. s.mu must be held.
func (s *Service) busy(checkout string) error {
	if _, running := s.running[checkout]; running {
		return &Error{Code: Busy, Err: fmt.Errorf("checkout %s already has an agent running", checkout)}
	}
	return nil
}

// Start records and starts an agent and returns its first record at once.
// The final record arrives on the channel when the agent ends; ctx bounds
// the agent's whole life, so pass the runtime's, not a request's.
func (s *Service) Start(ctx context.Context, req Request) (agent.Record, <-chan agent.Record, error) {
	cmd, err := build(req)
	if err != nil {
		return agent.Record{}, nil, err
	}
	random := make([]byte, ident.RandomBytes)
	if _, err := io.ReadFull(s.Random, random); err != nil {
		return agent.Record{}, nil, err
	}
	timeout := s.Timeout
	if timeout == 0 {
		timeout = DefaultTimeout
	}
	// A resumed conversation was given the instructions when it started.
	prompt := req.Prompt
	if !req.Spec.Resume && s.Instructions != nil {
		prompt += s.Instructions(req.Spec)
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.busy(req.Checkout); err != nil {
		return agent.Record{}, nil, err
	}
	// One read, so the record and the environment agree.
	token := ""
	if s.Token != nil {
		token = s.Token()
	}
	now := s.Clock.Now()
	rec := agent.Record{
		ID:        ident.Run(now, random),
		Checkout:  req.Checkout,
		Role:      req.Spec.Role,
		Harness:   req.Spec.Harness,
		SignIn:    agent.SignInOf(req.Spec.Harness, token),
		State:     agent.Running,
		StartedAt: now,
		Session:   req.Spec.Session,
		Message:   req.Message,
		// The record is the agent's, so the version goes with it.
		ReportVersion: req.ReportVersion,
	}
	log, err := s.Store.CreateAgentLog(rec.ID)
	if err != nil {
		return agent.Record{}, nil, err
	}
	if err := s.Store.SaveAgent(rec); err != nil {
		log.Close()
		return agent.Record{}, nil, err
	}
	runCtx, cancel := context.WithTimeout(ctx, timeout)
	if s.running == nil {
		s.running = map[string]runningAgent{}
	}
	s.running[req.Checkout] = runningAgent{id: rec.ID, cancel: cancel}
	s.publish(evidence.AgentStarted, rec, nil)
	env := agent.Env(s.Env, req.Spec.Harness, token)
	done := make(chan agent.Record, 1)
	go func() {
		defer close(done)
		done <- s.run(runCtx, rec, cmd, env, prompt, log)
	}()
	return rec, done, nil
}

func (s *Service) run(ctx context.Context, rec agent.Record, cmd agent.Command, env []string, prompt string, log io.WriteCloser) agent.Record {
	tail := &tailWriter{max: tailBytes}
	lines := &lineWriter{each: func(line []byte) {
		if items := agent.Items(line); len(items) > 0 {
			s.publish(evidence.AgentOutput, rec, items)
		}
	}}
	code, started, _ := s.Exec.Exec(ctx, cmd, env, strings.NewReader(prompt), io.MultiWriter(log, tail, lines))
	lines.flush()
	// The error only repeats what started and code say; the log has the rest.
	stopped := ctx.Err() != nil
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
	rec.State = agent.Judge(agent.Exit{Started: started, Code: code, Stopped: stopped, Tail: tail.buf})
	// A record that cannot be saved still reaches the caller, which has the
	// worktree to check either way.
	_ = s.Store.SaveAgent(rec)
	s.publish(evidence.AgentFinished, rec, nil)
	return rec
}

// publish announces an agent event; the record goes with a start or an
// end, the items with output.
func (s *Service) publish(t evidence.EventType, rec agent.Record, items []agent.Item) {
	if s.Events == nil {
		return
	}
	e := evidence.Event{Type: t, At: s.Clock.Now(), CheckoutID: rec.Checkout, AgentID: rec.ID, Items: items}
	if t != evidence.AgentOutput {
		e.Agent = &rec
	}
	s.Events.Publish(e)
}

// Cancel stops the agent running for checkout and reports whether there was
// one.
func (s *Service) Cancel(checkout string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	a, ok := s.running[checkout]
	if ok {
		a.cancel()
	}
	return ok
}

// Stop stops the running agent with the ID id and reports whether there was
// one; it then ends as failed.
func (s *Service) Stop(id string) bool {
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
func (s *Service) Running(checkout string) string {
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
