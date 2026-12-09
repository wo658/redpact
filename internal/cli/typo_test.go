package cli

import (
	"go/ast"
	"go/parser"
	"go/token"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// commandNames is what a mistyped command is matched against, so a command
// missing from it is never suggested. Every command Run dispatches on must
// be listed.
func TestCommandNamesListEveryCommand(t *testing.T) {
	file, err := parser.ParseFile(token.NewFileSet(), "cli.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	var dispatched []string
	ast.Inspect(file, func(n ast.Node) bool {
		clause, ok := n.(*ast.CaseClause)
		if !ok {
			return true
		}
		for _, e := range clause.List {
			lit, ok := e.(*ast.BasicLit)
			if !ok || lit.Kind != token.STRING {
				continue
			}
			name, _ := strconv.Unquote(lit.Value)
			if !strings.HasPrefix(name, "-") {
				dispatched = append(dispatched, name)
			}
		}
		return true
	})
	if len(dispatched) == 0 {
		t.Fatal("found no commands in cli.go")
	}
	for _, name := range dispatched {
		if !slices.Contains(commandNames, name) {
			t.Errorf("command %q is dispatched but missing from commandNames", name)
		}
	}
}
