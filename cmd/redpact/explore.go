package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/wo658/redpact/internal/domain/evidence"
	"github.com/wo658/redpact/internal/domain/ident"
	"github.com/wo658/redpact/internal/infra/disk"
	"github.com/wo658/redpact/internal/infra/git"
	"github.com/wo658/redpact/internal/infra/store"
)

func explorationPath(home, id string) string { return filepath.Join(home, "explorations", id+".json") }

func explorations(home, id string) ([]evidence.Exploration, error) {
	sessions := []evidence.Exploration{}
	data, err := os.ReadFile(explorationPath(home, id))
	if errors.Is(err, os.ErrNotExist) {
		return sessions, nil
	}
	if err != nil {
		return nil, err
	}
	err = json.Unmarshal(data, &sessions)
	return sessions, err
}

func explore(home string) func(context.Context, string, []string, io.Writer) error {
	return func(ctx context.Context, dir string, args []string, out io.Writer) error {
		if len(args) == 0 {
			return errors.New("expected explore start, curl or finish")
		}
		root, err := (git.CLI{}).Root(ctx, dir)
		if err != nil {
			return err
		}
		id := ident.Checkout(root)
		path := explorationPath(home, id)
		unlock, err := (disk.FS{}).Lock(path + ".lock")
		if err != nil {
			return err
		}
		defer unlock()
		sessions, err := explorations(home, id)
		if err != nil {
			return err
		}
		active := len(sessions) > 0 && sessions[0].Result == "active"
		var requestErr error
		switch args[0] {
		case "start":
			if active {
				return errors.New("finish the active exploration first")
			}
			if len(args) != 2 || strings.TrimSpace(args[1]) == "" {
				return errors.New("expected explore start <title>")
			}
			commit := exec.CommandContext(ctx, "git", "rev-parse", "HEAD")
			commit.Dir = root
			sha, err := commit.Output()
			if err != nil {
				return err
			}
			session := evidence.Exploration{Title: args[1], Commit: strings.TrimSpace(string(sha)), Started: time.Now().UTC().Format(time.RFC3339Nano), Result: "active", Requests: []evidence.Exchange{}}
			sessions = append([]evidence.Exploration{session}, sessions...)
		case "curl":
			if !active {
				return errors.New("start an exploration first")
			}
			entry, err := curlExchange(ctx, args[1:], out)
			if entry.Method == "" {
				return err
			}
			sessions[0].Requests = append(sessions[0].Requests, entry)
			requestErr = err
		case "finish":
			if !active {
				return errors.New("start an exploration first")
			}
			result, note := "observed", ""
			for i := 1; i < len(args); i += 2 {
				if i+1 == len(args) {
					return errors.New("expected a value after " + args[i])
				}
				switch args[i] {
				case "--result":
					result = args[i+1]
				case "--note":
					note = args[i+1]
				default:
					return errors.New("unknown option " + args[i])
				}
			}
			if result != "pass" && result != "fail" && result != "observed" {
				return errors.New("result must be pass, fail or observed")
			}
			sessions[0].Result = result
			sessions[0].Note = note
		default:
			return errors.New("expected explore start, curl or finish")
		}
		data, err := json.Marshal(sessions)
		if err != nil {
			return err
		}
		if err := store.WriteFileAtomic(path, data, 0600); err != nil {
			return err
		}
		return requestErr
	}
}

func preview(text string) string {
	const limit = 16 * 1024
	if len(text) > limit {
		return text[:limit] + "\n[truncated]"
	}
	return text
}

func curlExchange(ctx context.Context, args []string, out io.Writer) (evidence.Exchange, error) {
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
				return entry, fmt.Errorf("missing value for %s", arg)
			}
			i++
			value := args[i]
			switch arg {
			case "-X", "--request":
				method = value
			case "-d", "--data", "--data-raw", "--json":
				if strings.HasPrefix(value, "@") && arg != "--data-raw" {
					return entry, errors.New("use literal request data")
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
				return entry, fmt.Errorf("unexpected curl argument %q", arg)
			}
			rawURL = arg
		}
	}
	u, err := url.Parse(rawURL)
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return entry, errors.New("expected one HTTP URL")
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
	entry = evidence.Exchange{Method: method, Path: u.EscapedPath(), Request: preview(body), DurationMS: time.Since(start).Milliseconds()}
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
		prefix, readErr := io.ReadAll(io.LimitReader(f, 16*1024+1))
		if readErr != nil {
			return entry, readErr
		}
		entry.Response = preview(string(prefix))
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
