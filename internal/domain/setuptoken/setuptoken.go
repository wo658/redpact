// Package setuptoken reads the output of `claude setup-token` run on a
// terminal: the sign-in URL it shows, whether it waits for the code from the
// browser, and the token it prints at the end (decision 0011). It never
// returns or quotes anything else from the output.
package setuptoken

import (
	"errors"
	"net/url"
	"regexp"
	"strings"
)

// Login is what the sign-in screen shows so far.
type Login struct {
	// URL is the Claude sign-in page, checked against the hosts, path and
	// callback the CLI is known to use.
	URL string
	// WantsCode: the CLI asks for the code the sign-in page shows.
	WantsCode bool
}

const (
	codePrompt   = "Paste code here if prompted"
	beforeToken  = "Your OAuth token (valid for 1 year):"
	afterToken   = "Store this token securely. You won't be able to see it again."
	tokenPrefix  = "sk-ant-oat01-"
	redirectURI  = "https://platform.claude.com/oauth/code/callback"
	maxURLLength = 2048
	maxCodeLen   = 2048
)

// signInPages are the sign-in pages CLI versions have shown, host and path.
var signInPages = []string{
	"https://claude.ai/oauth/authorize",
	"https://claude.com/cai/oauth/authorize",
}

var (
	hyperlink = regexp.MustCompile("\x1b\\]8;[^;\x1b\a]*;([^\x1b\a]*)(?:\x1b\\\\|\a)(?s:.*?)\x1b\\]8;[^;\x1b\a]*;(?:\x1b\\\\|\a)")
	oscAny    = regexp.MustCompile("\x1b\\][^\x1b\a]*(?:\x1b\\\\|\a)")
	csiMove   = regexp.MustCompile("\x1b\\[[0-9;]*[CG]")
	csiAny    = regexp.MustCompile("\x1b\\[[0-?]*[ -/]*[@-~]")
	urlChars  = regexp.MustCompile(`^[A-Za-z0-9\-._~:/?#\[\]@!$&'()*+,;=%]+$`)
	fragment  = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)
	tokenRe   = regexp.MustCompile(`^sk-ant-oat01-[A-Za-z0-9_-]+$`)
	shortID   = regexp.MustCompile(`^[A-Za-z0-9_-]{16,256}$`)
	codeChars = regexp.MustCompile(`^[A-Za-z0-9._~#-]+$`)
)

// lines turns terminal output into trimmed text lines: a hyperlink becomes
// its target, cursor moves become spaces and other escapes go.
func lines(out string) []string {
	out = hyperlink.ReplaceAllString(out, "$1")
	out = oscAny.ReplaceAllString(out, "")
	out = csiMove.ReplaceAllString(out, " ")
	out = csiAny.ReplaceAllString(out, "")
	out = strings.ReplaceAll(out, "\r", "")
	ls := strings.Split(out, "\n")
	for i, l := range ls {
		// The CLI places words with cursor moves; one space between words
		// keeps its fixed lines comparable.
		ls[i] = strings.Join(strings.Fields(l), " ")
	}
	return ls
}

// Prompt finds the sign-in URL in the output so far. A URL counts only once
// a line after it has begun, so a URL cut off mid-chunk is never shown.
func Prompt(out string) (Login, bool) {
	ls := lines(out)
	for i, l := range ls {
		if !startsSignIn(l) {
			continue
		}
		// A narrow terminal wraps the URL over several lines.
		u := l
		j := i + 1
		for ; j < len(ls) && ls[j] != "" && !strings.HasPrefix(ls[j], codePrompt) && urlChars.MatchString(ls[j]); j++ {
			u += ls[j]
		}
		if j >= len(ls) || !valid(u) {
			continue
		}
		login := Login{URL: u}
		for _, rest := range ls[j:] {
			if strings.HasPrefix(rest, codePrompt) {
				login.WantsCode = true
			}
		}
		return login, true
	}
	return Login{}, false
}

func startsSignIn(line string) bool {
	for _, page := range signInPages {
		if strings.HasPrefix(line, page+"?") {
			return true
		}
	}
	return false
}

// valid checks the URL's shape so that no other page is ever shown as the
// Claude sign-in page.
func valid(raw string) bool {
	if len(raw) > maxURLLength || !urlChars.MatchString(raw) || strings.Contains(strings.ToLower(raw), "sk-ant-") {
		return false
	}
	u, err := url.Parse(raw)
	if err != nil || u.User != nil || u.Port() != "" || u.Fragment != "" {
		return false
	}
	page := u.Scheme + "://" + u.Host + u.Path
	known := false
	for _, p := range signInPages {
		known = known || page == p
	}
	if !known {
		return false
	}
	// Newer CLIs link to a short sign-in id instead of the full request.
	if shortID.MatchString(u.RawQuery) {
		return true
	}
	q := u.Query()
	return len(q["redirect_uri"]) == 1 && q.Get("redirect_uri") == redirectURI &&
		q.Get("code_challenge") != "" && q.Get("state") != ""
}

// Token finds the token on the CLI's success screen: the lines between its
// two fixed lines, joined where the terminal wrapped them.
func Token(out string) (string, bool) {
	ls := lines(out)
	start := -1
	for i, l := range ls {
		if l == beforeToken {
			start = i
		}
	}
	if start < 0 {
		return "", false
	}
	var b strings.Builder
	for _, l := range ls[start+1:] {
		switch {
		case l == afterToken:
			t := b.String()
			if strings.HasPrefix(t, tokenPrefix) && tokenRe.MatchString(t) {
				return t, true
			}
			return "", false
		case l == "":
		case fragment.MatchString(l):
			b.WriteString(l)
		default:
			return "", false
		}
	}
	return "", false
}

// ErrCode is a code with the wrong shape. Its message never repeats it.
var ErrCode = errors.New("the code from the sign-in page has the wrong shape: paste only the code")

// CheckCode checks the shape of the code the sign-in page shows before it is
// typed into the CLI, so nothing else reaches its terminal.
func CheckCode(code string) error {
	if code == "" || len(code) > maxCodeLen || !codeChars.MatchString(code) {
		return ErrCode
	}
	return nil
}
