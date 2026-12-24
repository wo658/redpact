package agent

import (
	"bytes"
	"encoding/json"
	"strings"

	"github.com/wo658/redpact/internal/evidence"
)

type reviewDecision struct {
	Reply          string `json:"reply"`
	RequestChanges *bool  `json:"requestChanges"`
}

// Only the terminal result can carry a decision. Text and tool inputs are untrusted.
func reviewResult(l claudeLine) *reviewDecision {
	d := l.Review
	if l.Type != "result" || l.Subtype != "success" || l.IsError || d == nil ||
		d.RequestChanges == nil || strings.TrimSpace(d.Reply) == "" {
		return nil
	}
	return d
}

type claudeLine struct {
	Review  *reviewDecision `json:"structured_output"`
	Type    string          `json:"type"`
	Subtype string          `json:"subtype"`
	IsError bool            `json:"is_error"`
	Result  string          `json:"result"`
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

// structuredOutput is the tool Claude hands a --json-schema reply in with. The
// result line carries the reply, so the call itself is no work to show.
const structuredOutput = "StructuredOutput"

// Items reads one line of Claude's stream-json output. Tool results, the
// start-up line and an unstructured result repeating the last text, give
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
	case "system":
		if l.Subtype == "thinking_tokens" {
			return []evidence.AgentItem{{Kind: evidence.ItemKindThinking}}
		}
	case "assistant":
		return assistantItems(l)
	case "result":
		if d := reviewResult(l); d != nil {
			return []evidence.AgentItem{{Kind: evidence.ItemKindText, Text: d.Reply}}
		}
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
		case "thinking", "redacted_thinking":
			items = append(items, evidence.AgentItem{Kind: evidence.ItemKindThinking})
		case "tool_use":
			if c.Name == structuredOutput {
				continue
			}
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

// thinkingFold drops thinking that follows thinking: the CLI reports it many
// times a second.
type thinkingFold struct{ thinking bool }

func (f *thinkingFold) next(items []evidence.AgentItem) []evidence.AgentItem {
	var kept []evidence.AgentItem
	for _, item := range items {
		thinking := item.Kind == evidence.ItemKindThinking
		if !thinking || !f.thinking {
			kept = append(kept, item)
		}
		f.thinking = thinking
	}
	return kept
}

// Output adds a receipt only once the launcher has finished recording the request.
func Output(rec evidence.AgentRecord, data []byte) []evidence.AgentItem {
	items := []evidence.AgentItem{}
	var decision *reviewDecision
	var fold thinkingFold
	for line := range bytes.SplitSeq(data, []byte("\n")) {
		items = append(items, fold.next(Items(line))...)
		if rec.Role == evidence.RoleAsk {
			decision = lastReview(line, decision)
		}
	}
	if decision == nil || !*decision.RequestChanges || rec.State == evidence.AgentStateRunning {
		return items
	}
	if rec.State == evidence.AgentStateExited {
		return append(items, evidence.AgentItem{Kind: evidence.ItemKindText, Text: "Change request recorded."})
	}
	return append(items, evidence.AgentItem{Kind: evidence.ItemKindError, Text: "Change request not recorded. Check the current report."})
}

func lastReview(line []byte, previous *reviewDecision) *reviewDecision {
	if !bytes.Contains(line, []byte(`"result"`)) {
		return previous
	}
	var parsed claudeLine
	if json.Unmarshal(line, &parsed) == nil && parsed.Type == "result" {
		return reviewResult(parsed)
	}
	return previous
}
