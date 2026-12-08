package store

import (
	"errors"
	"testing"
)

func TestUnavailable(t *testing.T) {
	why := errors.New("cannot find the data folder")
	u := Unavailable{Err: why}
	tests := []struct {
		name string
		call func() error
		want error
	}{
		{name: "SaveList", call: func() error { return u.SaveList("x", nil) }, want: why},
		{name: "LoadList", call: func() error { _, err := u.LoadList("x"); return err }, want: why},
		{name: "SaveListCheck", call: func() error { return u.SaveListCheck("x", nil) }, want: why},
		{name: "LoadListCheck", call: func() error { _, err := u.LoadListCheck("x"); return err }, want: why},
		{name: "SaveCheck", call: func() error { return u.SaveCheck("/r", nil) }, want: why},
		{name: "LoadCheck", call: func() error { _, err := u.LoadCheck("/r"); return err }, want: why},
		// Listing names nothing rather than failing, so scan still works.
		{name: "ListNames", call: func() error { _, err := u.ListNames(); return err }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := tt.call(); !errors.Is(err, tt.want) || (tt.want == nil && err != nil) {
				t.Errorf("error = %v, want %v", err, tt.want)
			}
		})
	}
	if names, _ := u.ListNames(); names != nil {
		t.Errorf("ListNames = %v, want none", names)
	}
	if p := u.ListPath("x"); p != "" {
		t.Errorf("ListPath = %q, want none", p)
	}
}
