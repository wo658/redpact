package agent

import (
	"errors"
	"strings"
	"testing"
)

func TestCheckToken(t *testing.T) {
	tests := []struct {
		name  string
		token string
		ok    bool
	}{
		{name: "setup token", token: "sk-ant-oat01-abc_DEF-123", ok: true},
		{name: "empty", token: ""},
		{name: "space inside", token: "sk-ant abc"},
		{name: "trailing newline", token: "sk-ant-abc\n"},
		{name: "leading tab", token: "\tsk-ant-abc"},
		{name: "carriage return", token: "sk-ant\rabc"},
		{name: "control character", token: "sk-ant\x00abc"},
		{name: "non-breaking space", token: "sk-ant abc"},
		{name: "too long", token: strings.Repeat("a", MaxTokenLen+1)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := CheckToken(tt.token)
			if tt.ok {
				if err != nil {
					t.Fatalf("CheckToken = %v, want nil", err)
				}
				return
			}
			if !errors.Is(err, ErrInvalid) {
				t.Fatalf("CheckToken = %v, want ErrInvalid", err)
			}
			if tt.token != "" && strings.Contains(err.Error(), strings.TrimSpace(tt.token)) {
				t.Fatalf("error %q repeats the token", err)
			}
		})
	}
}
