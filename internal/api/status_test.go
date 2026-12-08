package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/wo658/redpact/internal/evidence"
	"github.com/wo658/redpact/internal/report"
)

type fakeSessionServices struct {
	got      []string
	services map[string]map[int]string
	err      error
}

func (f *fakeSessionServices) List(_ context.Context, root string) (map[string]map[int]string, error) {
	f.got = append(f.got, root)
	return f.services, f.err
}

func TestStatus(t *testing.T) {
	at := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	code := evidence.SourceState{Commit: "c1", Tree: "t1"}
	conflict := "Merging this branch into main conflicts in: a.txt."
	stored := report.Report{
		Version: 1, Summary: &report.Summary{Text: "s", At: at, Source: code}, SubmittedAt: at, UpdatedAt: at,
		Delivery: &evidence.Delivery{State: evidence.DeliveryPROpen, How: evidence.HowPR, Into: "main", Head: "c1", Version: 1, At: at, URL: "https://example.com/pr/1"},
		ChangeRequests: []report.ChangeRequest{
			{ID: 1, Body: "rename it", At: at, Open: true},
			{ID: 2, Body: conflict, At: at, Open: true, By: report.ByRedpact},
			{ID: 3, Body: "closed", At: at},
		},
	}
	const root = "/wt/a"
	tests := []struct {
		name      string
		body      string
		stored    map[string]report.Report
		storedErr error
		services  fakeSessionServices
		want      string
		wantList  []string
	}{
		{
			name: "no report stored",
			body: `{"dir":"/wt/a"}`,
			want: `{"ok":true}`,
		},
		{
			name:   "a stored report, with the requests the merge manager added named apart",
			body:   `{"dir":"/wt/a"}`,
			stored: map[string]report.Report{evidence.CheckoutID(root): stored},
			want: `{"ok":true,"report":{"state":"pr_open","version":1,"changeRequests":["rename it","` + conflict + `"],
				"delivery":{"state":"pr_open","how":"pr","into":"main","head":"c1","commit":"","runId":"","reason":"","detail":"","conflicts":[],"agentId":"","url":"https://example.com/pr/1","version":1,"at":"2026-12-01T10:00:00Z"}},
				"askedByRedpact":["` + conflict + `"]}`,
		},
		{
			name:      "a report that cannot be read is left out",
			body:      `{"dir":"/wt/a"}`,
			storedErr: errors.New("disk on fire"),
			want:      `{"ok":true}`,
		},
		{
			name:     "the session's services when asked",
			body:     `{"dir":"/wt/a","services":true}`,
			services: fakeSessionServices{services: map[string]map[int]string{"db": {5432: "127.0.0.1:49153"}}},
			want:     `{"ok":true,"services":{"db":{"5432":"127.0.0.1:49153"}}}`,
			wantList: []string{root},
		},
		{
			name:     "services that cannot be listed say why",
			body:     `{"dir":"/wt/a","services":true}`,
			services: fakeSessionServices{err: errors.New("engine hung")},
			want:     `{"ok":true,"servicesError":"engine hung"}`,
			wantList: []string{root},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := newServer(t, nil)
			s.reports.stored, s.reports.storedErr = tt.stored, tt.storedErr
			*s.services = tt.services
			resp := s.do(t, http.MethodPost, "/api/status", tt.body, nil)
			body := readBody(t, resp)
			if resp.StatusCode != http.StatusOK {
				t.Fatalf("status %d: %s", resp.StatusCode, body)
			}
			sameJSON(t, json.RawMessage(body), tt.want)
			if !reflect.DeepEqual(s.services.got, tt.wantList) {
				t.Fatalf("services listed for %v, want %v", s.services.got, tt.wantList)
			}
		})
	}
}

func TestStatusNeedsAnAbsoluteFolder(t *testing.T) {
	s := newServer(t, nil)
	resp := s.do(t, http.MethodPost, "/api/status", `{"dir":"wt","services":true}`, nil)
	if body := readBody(t, resp); resp.StatusCode != http.StatusBadRequest || !strings.Contains(body, "invalid_request") {
		t.Fatalf("status %d: %s", resp.StatusCode, body)
	}
	if len(s.services.got) != 0 {
		t.Fatalf("services listed for %v", s.services.got)
	}
}

func TestStatusOf(t *testing.T) {
	if got := StatusOf(report.Report{}, evidence.SourceState{}); !got.OK || got.Report != nil || got.AskedByRedpact != nil {
		t.Fatalf("a report nobody wrote to = %+v, want none", got)
	}
	at := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	code := evidence.SourceState{Commit: "c1", Tree: "t1"}
	moved := evidence.SourceState{Commit: "c2", Tree: "t2"}
	stored := report.Report{
		Version: 1, Summary: &report.Summary{Text: "s", At: at, Source: code},
		Delivery: &evidence.Delivery{State: evidence.DeliveryConflict, How: evidence.HowMerge, Into: "main", Head: "c1", Version: 1},
	}
	if got := StatusOf(stored, moved); got.Report == nil || got.Report.Delivery != nil || got.Report.State != report.Review || got.Report.ChangeRequests == nil {
		t.Fatalf("once the code moved: %+v, want review without the delivery", got.Report)
	}
}

// The report status prints is the one schema/status-output.schema.json
// declares, delivery and all.
func TestStatusReportFollowsItsSchema(t *testing.T) {
	at := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	code := evidence.SourceState{Commit: "c1", Tree: "t1"}
	stored := report.Report{
		Version: 1, Summary: &report.Summary{Text: "s", At: at, Source: code}, SubmittedAt: at, UpdatedAt: at,
		Delivery: &evidence.Delivery{State: evidence.DeliveryPROpen, How: evidence.HowPR, Into: "main", Head: "c1", Version: 1, At: at, URL: "https://example.com/pr/1"},
	}
	s, got := schemaAndOutput(t, "status-output.schema.json", StatusOf(stored, code).Report)
	declares(t, "status report", s["properties"].(map[string]any)["report"].(map[string]any), got)
	declares(t, "status delivery", s["$defs"].(map[string]any)["delivery"].(map[string]any), got["delivery"].(map[string]any))
}

// declares checks that a schema declares every key of an output object and
// that the output has every key the schema requires.
func declares(t *testing.T, where string, schema, output map[string]any) {
	t.Helper()
	props := schema["properties"].(map[string]any)
	for key := range output {
		if _, ok := props[key]; !ok {
			t.Errorf("%s: the output has %q, which the schema does not declare", where, key)
		}
	}
	for _, key := range schema["required"].([]any) {
		if _, ok := output[key.(string)]; !ok {
			t.Errorf("%s: the schema requires %q, which the output lacks", where, key)
		}
	}
}

func TestClientStatus(t *testing.T) {
	tests := []struct {
		name    string
		status  int
		body    string
		wantErr string
		callErr bool
	}{
		{name: "an answer", status: 200, body: `{"ok":true,"report":{"state":"review","version":1,"changeRequests":[]}}`},
		{name: "a refusal is an answer too", status: 400, body: `{"error":{"code":"invalid_request","message":"dir must be an absolute path"}}`, wantErr: "invalid_request"},
		{name: "no JSON is an error", status: 502, body: `bad gateway`, callErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got StatusRequest
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				_ = json.NewDecoder(r.Body).Decode(&got)
				if r.Method != http.MethodPost || r.URL.Path != "/api/status" {
					t.Errorf("%s %s", r.Method, r.URL.Path)
				}
				w.WriteHeader(tt.status)
				_, _ = w.Write([]byte(tt.body))
			}))
			defer srv.Close()
			c := Client{Addr: strings.TrimPrefix(srv.URL, "http://"), Token: token}
			out, err := c.Status(context.Background(), StatusRequest{Dir: "/wt", Services: true})
			if tt.callErr {
				if err == nil {
					t.Fatalf("no error: %+v", out)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if got != (StatusRequest{Dir: "/wt", Services: true}) {
				t.Fatalf("request %+v", got)
			}
			if tt.wantErr != "" && (out.Error == nil || out.Error.Code != tt.wantErr) {
				t.Fatalf("output %+v, want error %s", out, tt.wantErr)
			}
			if tt.wantErr == "" && (!out.OK || out.Report == nil || out.Report.State != report.Review) {
				t.Fatalf("output %+v", out)
			}
		})
	}
}
