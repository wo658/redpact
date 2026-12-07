package update

import (
	"context"
	"errors"
	"testing"
)

type fakeSource struct {
	latest   string
	err      error
	binary   []byte
	fetchErr error
}

func (f fakeSource) Latest(context.Context) (string, error) { return f.latest, f.err }

func (f fakeSource) Fetch(context.Context) ([]byte, error) { return f.binary, f.fetchErr }

type fakeBinary struct {
	written *[]byte
	err     error
}

func (f fakeBinary) Replace(data []byte) error {
	if f.err != nil {
		return f.err
	}
	*f.written = data
	return nil
}

func TestService(t *testing.T) {
	boom := errors.New("boom")
	tests := []struct {
		name       string
		current    string
		fromSource bool
		source     fakeSource
		binErr     error
		apply      bool
		want       Status
		wantErr    error
		wantWrite  string
	}{
		{
			name:    "check finds a newer build",
			current: "main-aaa1111",
			source:  fakeSource{latest: "main-bbb2222"},
			want:    Status{Current: "main-aaa1111", Latest: "main-bbb2222", Available: true},
		},
		{
			name:    "check is up to date",
			current: "main-aaa1111",
			source:  fakeSource{latest: "main-aaa1111"},
			want:    Status{Current: "main-aaa1111", Latest: "main-aaa1111"},
		},
		{
			name:      "apply replaces the binary",
			current:   "main-aaa1111",
			source:    fakeSource{latest: "main-bbb2222", binary: []byte("new")},
			apply:     true,
			want:      Status{Current: "main-aaa1111", Latest: "main-bbb2222", Available: true, Updated: true},
			wantWrite: "new",
		},
		{
			name:    "apply when up to date writes nothing",
			current: "main-aaa1111",
			source:  fakeSource{latest: "main-aaa1111", binary: []byte("new")},
			apply:   true,
			want:    Status{Current: "main-aaa1111", Latest: "main-aaa1111"},
		},
		{
			name:       "a build from source is not replaced",
			current:    "dev+0123456789ab",
			fromSource: true,
			source:     fakeSource{latest: "main-bbb2222", binary: []byte("new")},
			apply:      true,
			wantErr:    ErrFromSource,
		},
		{
			name:    "latest cannot be read",
			current: "main-aaa1111",
			source:  fakeSource{err: boom},
			wantErr: boom,
		},
		{
			name:    "download fails",
			current: "main-aaa1111",
			source:  fakeSource{latest: "main-bbb2222", fetchErr: boom},
			apply:   true,
			wantErr: boom,
		},
		{
			name:    "binary cannot be replaced",
			current: "main-aaa1111",
			source:  fakeSource{latest: "main-bbb2222", binary: []byte("new")},
			binErr:  boom,
			apply:   true,
			wantErr: boom,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var written []byte
			svc := Service{
				Current:    tt.current,
				FromSource: tt.fromSource,
				Source:     tt.source,
				Binary:     fakeBinary{written: &written, err: tt.binErr},
			}
			var got Status
			var err error
			if tt.apply {
				got, err = svc.Apply(context.Background())
			} else {
				got, err = svc.Check(context.Background())
			}
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("err = %v, want %v", err, tt.wantErr)
			}
			if tt.wantErr != nil {
				return
			}
			if got != tt.want {
				t.Fatalf("status = %+v, want %+v", got, tt.want)
			}
			if string(written) != tt.wantWrite {
				t.Fatalf("written = %q, want %q", written, tt.wantWrite)
			}
		})
	}
}
