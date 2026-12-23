package setup

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

type fakeMemory struct {
	latest string
	at     time.Time
	saves  int
}

func (m *fakeMemory) Load() (string, time.Time, error) { return m.latest, m.at, nil }

func (m *fakeMemory) Save(latest string, at time.Time) error {
	m.latest, m.at = latest, at
	m.saves++
	return nil
}

type countingSource struct {
	fakeSource
	asked *int
}

func (c countingSource) Latest(ctx context.Context) (string, error) {
	*c.asked++
	return c.fakeSource.Latest(ctx)
}

func TestWatchTick(t *testing.T) {
	seoul := time.FixedZone("KST", 9*60*60)
	at := func(day, hour, minute int) time.Time { return time.Date(2026, 12, day, hour, minute, 0, 0, seoul) }
	tests := []struct {
		name       string
		lastAt     time.Time
		now        time.Time
		fromSource bool
		wantAsked  int
	}{
		{name: "never checked", now: at(7, 9, 0), wantAsked: 1},
		{name: "checked earlier today", lastAt: at(7, 0, 5), now: at(7, 23, 50), wantAsked: 0},
		// 23:30 and 00:10 in Seoul are the same UTC day: the day is the
		// clock's local one.
		{name: "a new local day", lastAt: at(7, 23, 30), now: at(8, 0, 10), wantAsked: 1},
		{name: "built from source", now: at(7, 9, 0), fromSource: true, wantAsked: 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			asked := 0
			mem := &fakeMemory{latest: "v0.1.0", at: tt.lastAt}
			w := &Watch{
				Service: UpdateService{
					Current:    "v0.1.0",
					FromSource: tt.fromSource,
					Source:     countingSource{fakeSource: fakeSource{latest: "v0.2.0"}, asked: &asked},
				},
				Memory: mem,
				Now:    func() time.Time { return tt.now },
			}
			if err := w.Tick(context.Background()); err != nil {
				t.Fatal(err)
			}
			if asked != tt.wantAsked {
				t.Fatalf("asked %d times, want %d", asked, tt.wantAsked)
			}
			if tt.wantAsked == 0 {
				return
			}
			v := w.View()
			if !v.Available || v.Latest != "v0.2.0" || v.CheckedAt == nil || !v.CheckedAt.Equal(tt.now) {
				t.Fatalf("view %+v, want v0.2.0 available, checked at %v", v, tt.now)
			}
			if mem.latest != "v0.2.0" || !mem.at.Equal(tt.now) {
				t.Fatalf("remembered %q at %v", mem.latest, mem.at)
			}
		})
	}
}

func TestWatchViewRemembersTheLastCheck(t *testing.T) {
	checked := time.Date(2026, 12, 7, 9, 0, 0, 0, time.UTC)
	w := &Watch{
		Service: UpdateService{Current: "v0.1.0", Source: fakeSource{}},
		Memory:  &fakeMemory{latest: "v0.2.0", at: checked},
		Now:     time.Now,
	}
	v := w.View()
	if !v.Available || v.Latest != "v0.2.0" || v.CheckedAt == nil || !v.CheckedAt.Equal(checked) {
		t.Fatalf("view %+v", v)
	}
	// After an update the remembered build is the running one.
	w.Service.Current = "v0.2.0"
	if w.View().Available {
		t.Fatal("the running build is not newer than itself")
	}
}

func TestWatchForgetsTheOtherChannelsCheck(t *testing.T) {
	now := time.Date(2026, 12, 24, 9, 0, 0, 0, time.UTC)
	tests := []struct {
		name, current, remembered string
		wantAsked                 int
	}{
		{name: "stable after edge", current: "v0.2.0", remembered: "v0.3.0-edge.4", wantAsked: 1},
		{name: "edge after stable", current: "v0.3.0-edge.4", remembered: "v0.2.0", wantAsked: 1},
		{name: "the same channel", current: "v0.3.0-edge.4", remembered: "v0.3.0-edge.4", wantAsked: 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			asked := 0
			w := &Watch{
				Service: UpdateService{
					Current: tt.current,
					Source:  countingSource{fakeSource: fakeSource{latest: tt.current}, asked: &asked},
				},
				Memory: &fakeMemory{latest: tt.remembered, at: now},
				Now:    func() time.Time { return now },
			}
			if v := w.View(); v.Available {
				t.Fatalf("view %+v offers the other channel's build", v)
			}
			if err := w.Tick(context.Background()); err != nil {
				t.Fatal(err)
			}
			if asked != tt.wantAsked {
				t.Fatalf("asked %d times, want %d", asked, tt.wantAsked)
			}
		})
	}
}

func TestWatchApply(t *testing.T) {
	boom := errors.New("boom")
	tests := []struct {
		name        string
		source      fakeSource
		fromSource  bool
		wantErr     error
		wantRestart bool
		wantView    View
	}{
		{
			name:        "installs and restarts",
			source:      fakeSource{latest: "v0.2.0", binary: []byte("new")},
			wantRestart: true,
			wantView:    View{Current: "v0.1.0", Latest: "v0.2.0", Available: true, Updating: true},
		},
		{
			name:     "nothing newer",
			source:   fakeSource{latest: "v0.1.0"},
			wantView: View{Current: "v0.1.0", Latest: "v0.1.0"},
		},
		{
			name:     "download fails",
			source:   fakeSource{latest: "v0.2.0", fetchErr: boom},
			wantErr:  boom,
			wantView: View{Current: "v0.1.0", Latest: "v0.2.0", Available: true},
		},
		{
			name:       "built from source",
			fromSource: true,
			wantErr:    ErrFromSource,
			wantView:   View{Current: "v0.1.0", FromSource: true},
		},
	}
	now := time.Date(2026, 12, 7, 9, 0, 0, 0, time.UTC)
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var written []byte
			restarted := false
			w := &Watch{
				Service: UpdateService{
					Current:    "v0.1.0",
					FromSource: tt.fromSource,
					Source:     tt.source,
					Binary:     fakeBinary{written: &written},
				},
				Memory:  &fakeMemory{},
				Now:     func() time.Time { return now },
				Restart: func() { restarted = true },
			}
			_, err := w.Apply(context.Background())
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("err %v, want %v", err, tt.wantErr)
			}
			if restarted != tt.wantRestart {
				t.Fatalf("restarted %v, want %v", restarted, tt.wantRestart)
			}
			v := w.View()
			v.CheckedAt = nil
			if v != tt.wantView {
				t.Fatalf("view %+v, want %+v", v, tt.wantView)
			}
		})
	}
}

func TestWatchRun(t *testing.T) {
	asked := 0
	w := &Watch{
		Service: UpdateService{Current: "v0.1.0", Source: countingSource{fakeSource: fakeSource{err: errors.New("offline")}, asked: &asked}},
		Memory:  &fakeMemory{},
		Now:     time.Now,
	}
	ctx, cancel := context.WithCancel(context.Background())
	every := make(chan time.Time)
	var log bytes.Buffer
	done := make(chan struct{})
	go func() {
		w.Run(ctx, every, &log)
		close(done)
	}()
	// The loop takes a tick only once it has checked at the start.
	every <- time.Time{}
	cancel()
	<-done
	if asked < 1 {
		t.Fatalf("asked %d times, want a check at the start", asked)
	}
	if !strings.HasPrefix(log.String(), "redpact: update check: offline\n") {
		t.Fatalf("log = %q, want the failed check", log.String())
	}

	// A check cut short by the end of the runtime is not worth a line.
	log.Reset()
	w.Run(ctx, nil, &log)
	if log.Len() != 0 {
		t.Fatalf("log after the end = %q, want nothing", log.String())
	}
}

// Check asks even when today's check is done: a release published later
// in the day is otherwise missed until tomorrow.
func TestWatchCheck(t *testing.T) {
	boom := errors.New("boom")
	morning := time.Date(2026, 12, 9, 0, 8, 0, 0, time.UTC)
	later := morning.Add(4 * time.Hour)
	tests := []struct {
		name       string
		fromSource bool
		sourceErr  error
		wantErr    error
		wantAsked  int
		wantView   View
	}{
		{
			name:      "asks again the same day",
			wantAsked: 1,
			wantView:  View{Current: "v0.1.0", Latest: "v0.1.1", Available: true, CheckedAt: &later},
		},
		{
			name:       "built from source",
			fromSource: true,
			wantErr:    ErrFromSource,
			wantView:   View{Current: "v0.1.0", FromSource: true},
		},
		{
			name:      "the check fails",
			sourceErr: boom,
			wantErr:   boom,
			wantAsked: 1,
			wantView:  View{Current: "v0.1.0", Latest: "v0.1.0", CheckedAt: &morning},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			asked := 0
			w := &Watch{
				Service: UpdateService{
					Current:    "v0.1.0",
					FromSource: tt.fromSource,
					Source:     countingSource{fakeSource: fakeSource{latest: "v0.1.1", err: tt.sourceErr}, asked: &asked},
				},
				Memory: &fakeMemory{latest: "v0.1.0", at: morning},
				Now:    func() time.Time { return later },
			}
			v, err := w.Check(context.Background())
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("err %v, want %v", err, tt.wantErr)
			}
			if asked != tt.wantAsked {
				t.Fatalf("asked %d times, want %d", asked, tt.wantAsked)
			}
			if !sameView(v, tt.wantView) {
				t.Fatalf("view %+v, want %+v", v, tt.wantView)
			}
		})
	}
}

func sameView(a, b View) bool {
	if (a.CheckedAt == nil) != (b.CheckedAt == nil) {
		return false
	}
	if a.CheckedAt != nil && !a.CheckedAt.Equal(*b.CheckedAt) {
		return false
	}
	a.CheckedAt, b.CheckedAt = nil, nil
	return a == b
}
