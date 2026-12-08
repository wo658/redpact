package agent

import (
	"context"
	"errors"
	"fmt"
	"io"
	"time"
)

// Session is one run of `claude setup-token` on a pseudo-terminal: its
// output, its keyboard, and a way to stop it.
type Session interface {
	io.Reader
	io.Writer
	// Stop ends the CLI; calling it again does nothing.
	Stop()
	Wait() error
}

// Terminal starts `claude setup-token` on a pseudo-terminal; without one the
// CLI shows no sign-in screen.
type Terminal interface {
	Start(ctx context.Context) (Session, error)
}

// LoginStatus is where a sign-in from the browser stands.
type LoginStatus string

const (
	LoginNone      LoginStatus = "none"      // none was started
	LoginStarting  LoginStatus = "starting"  // the CLI runs; no sign-in URL yet
	LoginOpen      LoginStatus = "open"      // the sign-in page is open; waiting for its code
	LoginFinishing LoginStatus = "finishing" // the code went to the CLI; waiting for the token
	LoginDone      LoginStatus = "done"      // the token is stored
	LoginFailed    LoginStatus = "failed"
	LoginCanceled  LoginStatus = "canceled"
)

// LoginFlow is a sign-in from the browser as the web UI sees it. It never holds
// the token or the CLI's output.
type LoginFlow struct {
	Status LoginStatus `json:"status"`
	// URL is the Claude sign-in page while the login is open.
	URL       string `json:"url,omitempty"`
	WantsCode bool   `json:"wantsCode"`
	Error     string `json:"error,omitempty"`
}

// ErrNoLogin: a code came while no sign-in waits for one.
var ErrNoLogin = errors.New("no sign-in is waiting for a code; start one again")

const (
	// loginTimeout bounds a whole sign-in, browser included.
	loginTimeout = 10 * time.Minute
	// codeSettle lets the CLI take a pasted code before Return: Return in the
	// same write is read as part of the paste.
	codeSettle = 150 * time.Millisecond
	// maxOutput is how much of the CLI's output is kept to read; its screens
	// are far smaller.
	maxOutput = 64 << 10
)

// loginRun is one sign-in. The Service's lmu guards its fields.
type loginRun struct {
	LoginFlow
	sess   Session
	cancel context.CancelFunc
}

func (r *loginRun) active() bool {
	return r.Status == LoginStarting || r.Status == LoginOpen || r.Status == LoginFinishing
}

// view is r as the web UI sees it.
func (r *loginRun) view() LoginFlow {
	l := r.LoginFlow
	if !r.active() {
		l.URL = ""
		l.WantsCode = false
	}
	return l
}

// StartLogin runs `claude setup-token` and returns at once; Login follows it.
// A sign-in already under way is canceled first.
func (s *SignInService) StartLogin() (LoginFlow, error) {
	if s.Terminal == nil {
		return LoginFlow{}, errors.New("this runtime cannot run claude setup-token")
	}
	s.lmu.Lock()
	defer s.lmu.Unlock()
	if s.run != nil && s.run.active() {
		s.run.Status = LoginCanceled
		s.run.cancel()
	}
	ctx, cancel := context.WithTimeout(context.Background(), loginTimeout)
	sess, err := s.Terminal.Start(ctx)
	if err != nil {
		cancel()
		s.run = &loginRun{LoginFlow: LoginFlow{Status: LoginFailed, Error: fmt.Sprintf("cannot start claude setup-token: %v", err)}, cancel: cancel}
		return s.run.view(), nil
	}
	r := &loginRun{LoginFlow: LoginFlow{Status: LoginStarting}, sess: sess, cancel: cancel}
	s.run = r
	go func() {
		<-ctx.Done()
		sess.Stop()
	}()
	go s.watch(ctx, r)
	return r.view(), nil
}

// watch reads the CLI's screens until it prints the token or ends.
func (s *SignInService) watch(ctx context.Context, r *loginRun) {
	var out []byte
	chunk := make([]byte, 4096)
	for {
		n, err := r.sess.Read(chunk)
		out = append(out, chunk[:n]...)
		if len(out) > maxOutput {
			out = out[len(out)-maxOutput:]
		}
		if token, ok := Token(string(out)); ok {
			s.finish(r, token)
			return
		}
		if login, ok := Prompt(string(out)); ok {
			s.lmu.Lock()
			if r.Status == LoginStarting || r.Status == LoginOpen {
				r.Status, r.URL, r.WantsCode = LoginOpen, login.URL, login.WantsCode
			}
			s.lmu.Unlock()
		}
		if err != nil {
			break
		}
	}
	_ = r.sess.Wait()
	s.lmu.Lock()
	defer s.lmu.Unlock()
	if r.active() {
		r.Status = LoginFailed
		r.Error = "claude setup-token ended without a token. Start again: each code from the sign-in page works once."
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			r.Error = "the sign-in took longer than 10 minutes. Start again."
		}
	}
	r.cancel()
}

// finish stores the token the CLI printed and ends the CLI. A sign-in
// canceled meanwhile stores nothing.
func (s *SignInService) finish(r *loginRun, token string) {
	s.lmu.Lock()
	active := r.active()
	s.lmu.Unlock()
	var err error
	if active {
		err = s.StoreToken(token)
	}
	s.lmu.Lock()
	defer s.lmu.Unlock()
	if r.active() {
		r.Status = LoginDone
		if err != nil {
			r.Status, r.Error = LoginFailed, "the token could not be stored: "+err.Error()
		}
	}
	r.cancel()
}

// SubmitCode types the code from the sign-in page into the CLI.
func (s *SignInService) SubmitCode(code string) (LoginFlow, error) {
	if err := CheckCode(code); err != nil {
		if s.Login().Status != LoginOpen {
			return LoginFlow{}, ErrNoLogin
		}
		return LoginFlow{}, fmt.Errorf("%w: %v", ErrInvalid, err)
	}
	s.lmu.Lock()
	r := s.run
	if r == nil || r.Status != LoginOpen {
		s.lmu.Unlock()
		return LoginFlow{}, ErrNoLogin
	}
	r.Status = LoginFinishing
	s.lmu.Unlock()

	_, err := io.WriteString(r.sess, code)
	if err == nil {
		time.Sleep(codeSettle)
		_, err = io.WriteString(r.sess, "\r")
	}
	s.lmu.Lock()
	defer s.lmu.Unlock()
	if err != nil && r.active() {
		r.Status, r.Error = LoginFailed, "the code could not reach claude setup-token. Start again."
		r.cancel()
	}
	return r.view(), nil
}

// CancelLogin stops a sign-in under way.
func (s *SignInService) CancelLogin() LoginFlow {
	s.lmu.Lock()
	defer s.lmu.Unlock()
	if s.run == nil {
		return LoginFlow{Status: LoginNone}
	}
	if s.run.active() {
		s.run.Status = LoginCanceled
		s.run.cancel()
	}
	return s.run.view()
}

// LoginFlow is the last sign-in from the browser.
func (s *SignInService) Login() LoginFlow {
	s.lmu.Lock()
	defer s.lmu.Unlock()
	if s.run == nil {
		return LoginFlow{Status: LoginNone}
	}
	return s.run.view()
}
