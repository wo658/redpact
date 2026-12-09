package agent

import (
	"bytes"
	"encoding/json"
	"strings"

	"github.com/wo658/redpact/internal/evidence"
)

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
func Items(line []byte) []evidence.AgentItem {
	line = bytes.TrimSpace(line)
	if len(line) == 0 {
		return nil
	}
	var l claudeLine
	if line[0] != '{' || json.Unmarshal(line, &l) != nil {
		return []evidence.AgentItem{{Kind: evidence.ItemKindNote, Text: string(line)}}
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
		return []evidence.AgentItem{{Kind: evidence.ItemKindError, Text: text}}
	}
	return nil
}

func assistantItems(l claudeLine) []evidence.AgentItem {
	var items []evidence.AgentItem
	for _, c := range l.Message.Content {
		switch c.Type {
		case "text":
			if strings.TrimSpace(c.Text) != "" {
				items = append(items, evidence.AgentItem{Kind: evidence.ItemKindText, Text: c.Text})
			}
		case "tool_use":
			items = append(items, evidence.AgentItem{Kind: evidence.ItemKindTool, Tool: c.Name, Text: toolTarget(c.Input)})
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
