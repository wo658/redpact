package evidence

import (
	"encoding/json"
	"testing"
	"time"
)

func TestCheckoutJSONHasNullsForLaterFields(t *testing.T) {
	got, err := json.Marshal(Checkout{ID: "816fc349d3fa", ProjectID: "aaaaaaaaaaaa", RepoID: "aaaaaaaaaaaa", Repo: "/repo", Path: "/wt", Branch: "feature", UpdatedAt: time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)})
	if err != nil {
		t.Fatal(err)
	}
	want := `{"id":"816fc349d3fa","projectId":"aaaaaaaaaaaa","repoId":"aaaaaaaaaaaa","repo":"/repo","path":"/wt","branch":"feature","base":null,"ahead":null,"behind":null,` +
		`"lastRunId":null,"lastFullRunId":null,"verdict":null,"report":null,"queuePosition":null,"updatedAt":"2026-12-01T00:00:00Z"}`
	if string(got) != want {
		t.Fatalf("json =\n%s\nwant\n%s", got, want)
	}
}

func TestEventJSON(t *testing.T) {
	got, err := json.Marshal(Event{Type: TestLog, At: time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC), RunID: "r", CheckoutID: "c", Test: "unit", Text: "ok\n"})
	if err != nil {
		t.Fatal(err)
	}
	want := `{"type":"test.log","at":"2026-12-01T00:00:00Z","runId":"r","checkoutId":"c","test":"unit","text":"ok\n"}`
	if string(got) != want {
		t.Fatalf("json = %s, want %s", got, want)
	}
}
