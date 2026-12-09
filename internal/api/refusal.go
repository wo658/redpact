package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
)

// This file holds what every command routed through the runtime shares:
// its table of error codes, the way its client asks, and its paths.

// refusals are the error codes a command answers with: the HTTP status and
// next step of each. One table serves the runtime's answer and the
// client's own refusals, so both tell the agent the same.
type refusals struct {
	// other is the status of a code the table gives none.
	other int
	codes map[string]refusal
}

// refusal is how a command answers one error code; a zero status means the
// table's other.
type refusal struct {
	status int
	next   string
}

// answer is the status, problem and next step of a refusal with code.
func (t refusals) answer(code, message string) (int, *Problem, string) {
	return t.status(code), &Problem{Code: code, Message: message}, t.codes[code].next
}

// status is the HTTP status of a refusal with code; internal is always a
// server error.
func (t refusals) status(code string) int {
	if code == "internal" {
		return http.StatusInternalServerError
	}
	if s := t.codes[code].status; s != 0 {
		return s
	}
	return t.other
}

// next is the next step of a refusal; "" for none.
func (t refusals) next(p *Problem) string {
	if p == nil {
		return ""
	}
	return t.codes[p.Code].next
}

// coded answers err with t when it is the service's refusal E, whose code
// and cause code reads, and as internal otherwise. The type is matched
// exactly, so a refusal of another service wrapped inside stays internal.
func coded[E error](t refusals, err error, code func(E) (string, error)) (int, *Problem, string) {
	var refused E
	if !errors.As(err, &refused) {
		return t.answer("internal", err.Error())
	}
	c, cause := code(refused)
	return t.answer(c, cause.Error())
}

// reply is a command's output. A refusal is one too, so a body is an
// answer once it says ok or why not.
type reply interface {
	answered() bool
}

func (o SetupOutput) answered() bool   { return o.OK || o.Error != nil }
func (o StatusOutput) answered() bool  { return o.OK || o.Error != nil }
func (o ResultOutput) answered() bool  { return o.OK || o.Error != nil }
func (o EnvOutput) answered() bool     { return o.OK || o.Error != nil }
func (o ExploreOutput) answered() bool { return o.OK || o.Error != nil }
func (o ProjectOutput) answered() bool { return o.OK || o.Error != nil }
func (o ReleaseOutput) answered() bool { return o.OK || o.Error != nil }
func (p TestPlan) answered() bool      { return p.Refused != nil || p.Passthrough != nil }

// ask sends a JSON request whose answer is a command's output. A refusal
// carries its error in that same object, so the body is decoded whatever
// the status.
func ask[T reply](ctx context.Context, c Client, method, path string, body any) (T, error) {
	var out T
	req, err := c.request(ctx, method, path, body)
	if err != nil {
		return out, err
	}
	resp, err := c.http().Do(req)
	if err != nil {
		return out, &Error{Code: "internal", Message: fmt.Sprintf("cannot reach the runtime: %v", err)}
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return out, &Error{Status: resp.StatusCode, Code: "internal", Message: fmt.Sprintf("cannot read the runtime's answer: %v", err)}
	}
	if json.Unmarshal(data, &out) == nil && out.answered() {
		return out, nil
	}
	return out, &Error{Status: resp.StatusCode, Code: "internal", Message: "runtime answered " + resp.Status + " without an answer"}
}

// checkoutPath is a checkout's resource.
func checkoutPath(id string) string {
	return "/api/v1/checkouts/" + url.PathEscape(id)
}

// agentPath is a checkout's resource under the label of what the agent
// working in it asks.
func agentPath(id string) string {
	return "/api/v1/agent/checkouts/" + url.PathEscape(id)
}
