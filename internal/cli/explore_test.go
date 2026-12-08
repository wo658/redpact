package cli

import (
	"bytes"
	"context"
	"strings"
	"testing"
)

func TestHelpListsExplore(t *testing.T) {
	var output bytes.Buffer
	Run(context.Background(), []string{"help"}, Env{Stdout: &output})
	if !strings.Contains(output.String(), "explore start") {
		t.Fatal("help must explain how to start recording exploratory HTTP requests")
	}
}
