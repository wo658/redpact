package diagram

import (
	"bytes"
	"errors"
	"testing"
	"time"
)

func TestNew(t *testing.T) {
	at := time.Date(2026, 12, 4, 9, 0, 0, 0, time.FixedZone("KST", 9*3600))
	tests := []struct {
		name    string
		page    []byte
		wantErr error
	}{
		{"a page", []byte("<!doctype html><svg></svg>"), nil},
		{"exactly the limit", bytes.Repeat([]byte("a"), MaxBytes), nil},
		{"empty", nil, ErrEmpty},
		{"only blanks", []byte(" \n\t"), ErrEmpty},
		{"over the limit", bytes.Repeat([]byte("a"), MaxBytes+1), ErrTooLarge},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d, err := New("community", tt.page, at)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("New error = %v, want %v", err, tt.wantErr)
			}
			if err != nil {
				return
			}
			if d.ProjectID != "community" || d.Bytes != len(tt.page) || !d.UpdatedAt.Equal(at) || d.UpdatedAt.Location() != time.UTC {
				t.Fatalf("New = %+v", d)
			}
		})
	}
}
