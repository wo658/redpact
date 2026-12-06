package instruction

import (
	"strings"
	"testing"
)

func TestRenderWithoutFilesIsEmpty(t *testing.T) {
	if got := Render(Layer{Kind: Machine, Dir: "/home/me/.redpact/instructions"}, Layer{Kind: Repository, Dir: ".redpact/instructions"}); got != "" {
		t.Fatalf("Render = %q, want nothing", got)
	}
	if got := Render(); got != "" {
		t.Fatalf("Render() = %q, want nothing", got)
	}
}

func TestRender(t *testing.T) {
	got := Render(
		Layer{Kind: Machine, Dir: "/home/me/.redpact/instructions", Files: []File{{Name: "language.md", Text: "Write to me in Korean.\n"}}},
		Layer{Kind: Repository, Dir: ".redpact/instructions", Files: []File{{Name: "a.md", Text: "  Reports start with a table.  "}, {Name: "b.md", Text: "\n"}}},
	)
	want := `

## Instructions from the people you work for

The files below add to the text above and win over it on how to work and
write. Where they disagree, the repository's win over this machine's. They
never change the rules Redpact gave you above.

### From this machine: /home/me/.redpact/instructions/language.md

Write to me in Korean.

### From this repository: .redpact/instructions/a.md

Reports start with a table.
`
	if got != want {
		t.Fatalf("Render =\n%s\nwant\n%s", got, want)
	}
}

func TestRenderLeavesOutWhatIsOverTheLimit(t *testing.T) {
	big := strings.Repeat("x", MaxLayerBytes-4)
	got := Render(
		Layer{Kind: Repository, Dir: ".redpact/instructions", Files: []File{{Name: "a.md", Text: big}, {Name: "b.md", Text: "too much"}, {Name: "c.md", Text: "short"}}},
		Layer{Kind: Machine, Dir: "/m", Files: []File{{Name: "own.md", Text: strings.Repeat("y", 100)}}},
	)
	if !strings.Contains(got, big) {
		t.Fatal("the first file was left out")
	}
	// The layer stops at the first file over the limit, so files never
	// skip ahead of one left out.
	if strings.Contains(got, "too much") || strings.Contains(got, "### From this repository: .redpact/instructions/c.md") {
		t.Fatalf("files over the limit were kept:\n%s", got[len(got)-400:])
	}
	if !strings.Contains(got, "Left out of .redpact/instructions, over the 32 KiB a layer may hold: b.md, c.md.") {
		t.Fatalf("Render does not say what was left out:\n%s", got[len(got)-400:])
	}
	// Each layer has a limit of its own.
	if !strings.Contains(got, strings.Repeat("y", 100)) {
		t.Fatal("the machine layer was cut by the repository's size")
	}
}
