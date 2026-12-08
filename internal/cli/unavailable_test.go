package cli

import (
	"context"
	"errors"
	"testing"
)

func TestUnavailable(t *testing.T) {
	why := errors.New("cannot find the data folder")
	u := Unavailable{Err: why}
	ctx := context.Background()
	var (
		_ Vault  = u
		_ Tester = u
	)
	tests := []struct {
		name string
		call func() error
	}{
		{name: "Set", call: func() error { _, err := u.Set(ctx, "/d", "N", "v"); return err }},
		{name: "Unset", call: func() error { _, _, err := u.Unset(ctx, "/d", "N"); return err }},
		{name: "Names", call: func() error { _, _, err := u.Names(ctx, "/d"); return err }},
		{name: "Test", call: func() error { _, err := u.Test(ctx, TestRequest{}); return err }},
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
