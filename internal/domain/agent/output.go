package agent

import (
	"bytes"
	"encoding/json"
	"strings"
)

// Kind is what an output item holds (decision 0018).
type Kind string

const (
	// KindText is the agent's own text.
	KindText Kind = "text"
	// KindTool is a tool the agent used.
	KindTool Kind = "tool"
	// KindError is a result that is an error, such as running out of turns.
	KindError Kind = "error"
	// KindNote is a line that is not the CLI's JSON, such as Redpact saying
	// the CLI is missing.
	KindNote Kind = "note"
)

// Item is one thing an agent said or did, read from its output.
type Item struct {
	Kind Kind `json:"kind"`
	// Tool names the tool of a KindTool item.
	Tool string `json:"tool,omitempty"`
	// Text is the text, or for a tool the file, pattern or command it used.
	Text string `json:"text,omitempty"`
}

type claudeLine struct {
	Type    string `json:"type"`
	Subtype string `json:"subtype"`
	IsError bool   `json:"is_error"`
	Result  string `json:"result"`
	Message struct {
		Content []struct {
			Type  string          `json:"type"`
			Text  string          `json:"text"`
			Name  string          `json:"name"`
			Input json.RawMessage `json:"input"`
		} `json:"content"`
	} `json:"message"`
}

// toolTargets are the input fields that say what a tool was used on, in
// the order they are looked for.
var toolTargets = []string{"file_path", "pattern", "path", "command", "url"}

// Items reads one line of Claude's stream-json output. Tool results, the
// start-up line and the final result, which repeats the last text, give
// nothing.
func Items(line []byte) []Item {
	line = bytes.TrimSpace(line)
	if len(line) == 0 {
		return nil
	}
	var l claudeLine
	if line[0] != '{' || json.Unmarshal(line, &l) != nil {
		return []Item{{Kind: KindNote, Text: string(line)}}
	}
	switch l.Type {
	case "assistant":
		return assistantItems(l)
	case "result":
		if !l.IsError {
			return nil
		}
		text := l.Result
		if text == "" {
			text = l.Subtype
		}
		return []Item{{Kind: KindError, Text: text}}
	}
	return nil
}

func assistantItems(l claudeLine) []Item {
	var items []Item
	for _, c := range l.Message.Content {
		switch c.Type {
		case "text":
			if strings.TrimSpace(c.Text) != "" {
				items = append(items, Item{Kind: KindText, Text: c.Text})
			}
		case "tool_use":
			items = append(items, Item{Kind: KindTool, Tool: c.Name, Text: toolTarget(c.Input)})
		}
	}
	return items
}

func toolTarget(input json.RawMessage) string {
	var fields map[string]json.RawMessage
	if json.Unmarshal(input, &fields) != nil {
		return ""
	}
	for _, key := range toolTargets {
		var v string
		if json.Unmarshal(fields[key], &v) == nil && v != "" {
			return v
		}
	}
	return ""
}
