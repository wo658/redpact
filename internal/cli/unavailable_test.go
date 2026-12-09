package cli

import (
	"context"
	"errors"
	"testing"

	"github.com/wo658/redpact/internal/api"
)

func TestUnavailable(t *testing.T) {
	why := errors.New("cannot find the data folder")
	u := Unavailable{Err: why}
	ctx := context.Background()
	var _ Tester = u
	tests := []struct {
		name string
		call func() error
	}{
		{name: "Test", call: func() error { _, err := u.Test(ctx, api.TestRequest{}, nil); return err }},
		{name: "Run", call: func() error { return u.Run(ctx) }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := tt.call(); !errors.Is(err, why) {
				t.Errorf("error = %v, want %v", err, why)
			}
		})
	}
}
