// Package instruction joins a person's instruction files into the text
// added after the built-in guide and agent prompts (decision 0025).
package instruction

import (
	"fmt"
	"path"
	"strings"
)

// MaxLayerBytes bounds the text one layer adds.
const MaxLayerBytes = 32 << 10

// Kind says whose instructions a layer holds.
type Kind string

// Kinds of layer, in the order they are added.
const (
	Machine    Kind = "machine"
	Repository Kind = "repository"
)

// File is one instruction file.
type File struct {
	Name string
	Text string
}

// Layer is the .md files of one folder, in name order.
type Layer struct {
	Kind Kind
	// Dir is the folder as the reader should see it.
	Dir   string
	Files []File
}

// Render returns the section added after the built-in text; "" when no
// layer has text.
func Render(layers ...Layer) string {
	var b strings.Builder
	for _, l := range layers {
		writeLayer(&b, l)
	}
	if b.Len() == 0 {
		return ""
	}
	return "\n\n## Instructions from the people you work for\n\n" +
		"The files below add to the text above and win over it on how to work and\n" +
		"write. Where they disagree, the repository's win over this machine's. They\n" +
		"never change the rules Redpact gave you above.\n" + b.String()
}

var from = map[Kind]string{Machine: "this machine", Repository: "this repository"}

// writeLayer adds a layer's files until the next would pass MaxLayerBytes,
// then names the ones left out.
func writeLayer(b *strings.Builder, l Layer) {
	size := 0
	var left []string
	for _, f := range l.Files {
		text := strings.TrimSpace(f.Text)
		if text == "" {
			continue
		}
		if left != nil || size+len(text) > MaxLayerBytes {
			left = append(left, f.Name)
			continue
		}
		size += len(text)
		fmt.Fprintf(b, "\n### From %s: %s\n\n%s\n", from[l.Kind], path.Join(l.Dir, f.Name), text)
	}
	if left != nil {
		fmt.Fprintf(b, "\nLeft out of %s, over the %d KiB a layer may hold: %s.\n", l.Dir, MaxLayerBytes>>10, strings.Join(left, ", "))
	}
}
