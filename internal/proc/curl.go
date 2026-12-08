package proc

import (
	"context"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/wo658/redpact/internal/evidence"
)

// CurlArgError is an argument Curl does not take; no request was sent.
type CurlArgError string

func (e CurlArgError) Error() string { return string(e) }

// Curl sends one HTTP request with curl, as `redpact explore curl` takes it,
// and copies the response to out. The exchange keeps a preview of the
// bodies; its Method is empty when no request was sent. Only flags that
// cannot read or write local files are accepted.
func Curl(ctx context.Context, args []string, out io.Writer) (evidence.Exchange, error) {
	var entry evidence.Exchange
	method, rawURL, body := "", "", ""
	headers := false
	flags := []string{"--disable", "--silent", "--globoff", "--proto", "=http,https", "--max-time", "60"}
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch arg {
		case "-i", "--include":
			headers = true
		case "-X", "--request", "-H", "--header", "-d", "--data", "--data-raw", "--json":
			if i+1 == len(args) {
				return entry, CurlArgError("missing value for " + arg)
			}
			i++
			value := args[i]
			switch arg {
			case "-X", "--request":
				method = value
			case "-d", "--data", "--data-raw", "--json":
				if strings.HasPrefix(value, "@") && arg != "--data-raw" {
					return entry, CurlArgError("use literal request data")
				}
				if arg == "--json" {
					flags = append(flags, "-H", "Content-Type: application/json", "-H", "Accept: application/json")
				}
				arg = "--data-raw"
				body = value
			}
			flags = append(flags, arg, value)
		default:
			if strings.HasPrefix(arg, "-") || rawURL != "" {
				return entry, CurlArgError(fmt.Sprintf("unexpected curl argument %q", arg))
			}
			rawURL = arg
		}
	}
	u, err := url.Parse(rawURL)
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return entry, CurlArgError("expected one HTTP URL")
	}
	temp, err := os.MkdirTemp("", "redpact-explore")
	if err != nil {
		return entry, err
	}
	defer func() { _ = os.RemoveAll(temp) }()
	response := filepath.Join(temp, "body")
	head := filepath.Join(temp, "headers")
	flags = append(flags, "--output", response, "--dump-header", head, "--write-out", "%{response_code} %{method}", "--url", rawURL)
	start := time.Now()
	cmd := exec.CommandContext(ctx, "curl", flags...)
	metadata, requestErr := cmd.Output()
	if method == "" {
		method = "GET"
	}
	entry = evidence.Exchange{Method: method, Path: u.EscapedPath(), Request: evidence.Preview(body), DurationMS: time.Since(start).Milliseconds()}
	if entry.Path == "" {
		entry.Path = "/"
	}
	fields := strings.Fields(string(metadata))
	if len(fields) == 2 {
		entry.Status = fields[0]
		entry.Method = fields[1]
	}
	if headers {
		data, err := os.ReadFile(head)
		if err == nil {
			_, _ = out.Write(data)
		}
	}
	f, err := os.Open(response)
	if err == nil {
		defer f.Close()
		prefix, readErr := io.ReadAll(io.LimitReader(f, evidence.PreviewLimit+1))
		if readErr != nil {
			return entry, readErr
		}
		entry.Response = evidence.Preview(string(prefix))
		if _, err := out.Write(prefix); err != nil {
			return entry, err
		}
		if _, err := io.Copy(out, f); err != nil {
			return entry, err
		}
	} else if requestErr == nil {
		return entry, err
	}
	if requestErr != nil {
		entry.Error = requestErr.Error()
	}
	return entry, requestErr
}
