package term

import (
	"bytes"
	"os"
	"testing"
)

func TestReadSecretFromPipe(t *testing.T) {
	tests := []struct {
		name, in, want string
	}{
		{"trailing newline", "s3cret\n", "s3cret"},
		{"windows newline", "s3cret\r\n", "s3cret"},
		{"no newline", "s3cret", "s3cret"},
		{"several lines kept", "a\nb\n", "a\nb"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r, w, err := os.Pipe()
			if err != nil {
				t.Fatal(err)
			}
			if _, err := w.WriteString(tt.in); err != nil {
				t.Fatal(err)
			}
			w.Close()
			var prompt bytes.Buffer
			got, err := ReadSecret(r, &prompt, "Value: ")
			if err != nil || got != tt.want {
				t.Fatalf("ReadSecret = %q, %v; want %q", got, err, tt.want)
			}
			if prompt.Len() != 0 {
				t.Errorf("prompted %q when reading a pipe", prompt.String())
			}
		})
	}
}
