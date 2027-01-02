package agent

import (
	"bytes"
	"encoding/json"
	"strings"

	"github.com/wo658/redpact/internal/evidence"
)

type streamLine struct {
	// Claude and Codex share the top-level "type" discriminator.
	Type     string          `json:"type"`
	Subtype  string          `json:"subtype"`
	IsError  bool            `json:"is_error"`
	Result   json.RawMessage `json:"result"`
	ThreadID string          `json:"thread_id"`
	Message  struct {
		Content []struct {
			Type  string          `json:"type"`
			Text  string          `json:"text"`
			Name  string          `json:"name"`
			Input json.RawMessage `json:"input"`
		} `json:"content"`
	} `json:"message"`
	// Codex item / error payloads.
	Item *struct {
		Type    string `json:"type"`
		Text    string `json:"text"`
		Command string `json:"command"`
		Tool    string `json:"tool"`
		Changes []struct {
			Path string `json:"path"`
		} `json:"changes"`
	} `json:"item"`
	Error *struct {
		Message string `json:"message"`
	} `json:"error"`
	// Antigravity uses string "event" as its top-level discriminator; kept as
	// RawMessage because Claude's stream_event lines use "event": {}.
	Event          json.RawMessage `json:"event"`
	ConversationID string          `json:"conversation_id"`
	StepUpdate     *struct {
		StepIndex int    `json:"step_index"`
		State     string `json:"state"`
		StepType  string `json:"step_type"`
		ToolName  string `json:"tool_name"`
		TextDelta string `json:"text_delta"`
		ToolInfo  *struct {
			Name       string          `json:"name"`
			Parameters json.RawMessage `json:"parameters"`
		} `json:"tool_info"`
	} `json:"step_update"`
}

type agyResult struct {
	ConversationID string `json:"conversation_id"`
	Status         string `json:"status"`
	Response       string `json:"response"`
	Error          string `json:"error"`
}

// toolTargets are the input fields that say what a tool was used on, in
// the order they are looked for.
var toolTargets = []string{"file_path", "pattern", "path", "command", "url", "Path", "CommandLine", "Query", "TargetFile", "SearchDirectory"}

func decodeLine(line []byte) (streamLine, bool) {
	line = bytes.TrimSpace(line)
	if len(line) == 0 || line[0] != '{' {
		return streamLine{}, false
	}
	var l streamLine
	if json.Unmarshal(line, &l) != nil {
		return streamLine{}, false
	}
	return l, true
}

func (l streamLine) eventName() string {
	var name string
	if json.Unmarshal(l.Event, &name) != nil {
		return ""
	}
	return name
}

func (l streamLine) resultText() string {
	var text string
	if json.Unmarshal(l.Result, &text) != nil {
		return ""
	}
	return text
}

func (l streamLine) agyResult() (agyResult, bool) {
	if len(l.Result) == 0 {
		return agyResult{}, false
	}
	var res agyResult
	if json.Unmarshal(l.Result, &res) != nil {
		return agyResult{}, false
	}
	return res, true
}

// SessionID extracts the CLI-assigned session/thread/conversation UUID from
// one JSONL line, or "" when the line carries none.
func SessionID(line []byte) string {
	l, ok := decodeLine(line)
	if !ok {
		return ""
	}
	var id string
	switch {
	case l.Type == "thread.started":
		id = l.ThreadID
	case l.eventName() == "init":
		id = l.ConversationID
	case l.eventName() == "result":
		if res, ok := l.agyResult(); ok {
			id = res.ConversationID
		}
	}
	if !ValidSession(id) {
		return ""
	}
	return id
}

// Items reads one line of Claude, Codex or Antigravity stream-json output.
// Tool results, start-up lines and results repeating the last text give
// nothing.
func Items(line []byte) []evidence.AgentItem {
	line = bytes.TrimSpace(line)
	if len(line) == 0 {
		return nil
	}
	l, ok := decodeLine(line)
	if !ok {
		return []evidence.AgentItem{{Kind: evidence.ItemKindNote, Text: string(line)}}
	}
	if ev := l.eventName(); ev != "" {
		return agyItems(ev, l)
	}
	switch l.Type {
	case "system":
		if l.Subtype == "thinking_tokens" {
			return []evidence.AgentItem{{Kind: evidence.ItemKindThinking}}
		}
	case "assistant":
		return assistantItems(l)
	case "result":
		if !l.IsError {
			return nil
		}
		text := l.resultText()
		if text == "" {
			text = l.Subtype
		}
		return []evidence.AgentItem{{Kind: evidence.ItemKindError, Text: text}}
	case "item.completed":
		return codexItem(l)
	case "turn.failed", "error":
		if l.Error != nil && strings.TrimSpace(l.Error.Message) != "" {
			return []evidence.AgentItem{{Kind: evidence.ItemKindError, Text: l.Error.Message}}
		}
		if text := l.resultText(); strings.TrimSpace(text) != "" {
			return []evidence.AgentItem{{Kind: evidence.ItemKindError, Text: text}}
		}
	}
	return nil
}

func codexItem(l streamLine) []evidence.AgentItem {
	if l.Item == nil {
		return nil
	}
	switch l.Item.Type {
	case "agent_message":
		if strings.TrimSpace(l.Item.Text) != "" {
			return []evidence.AgentItem{{Kind: evidence.ItemKindText, Text: l.Item.Text}}
		}
	case "reasoning":
		return []evidence.AgentItem{{Kind: evidence.ItemKindThinking}}
	case "command_execution":
		return []evidence.AgentItem{{Kind: evidence.ItemKindTool, Tool: "Bash", Text: l.Item.Command}}
	case "file_change":
		target := ""
		if len(l.Item.Changes) > 0 {
			target = l.Item.Changes[0].Path
		}
		return []evidence.AgentItem{{Kind: evidence.ItemKindTool, Tool: "Edit", Text: target}}
	case "mcp_tool_call":
		return []evidence.AgentItem{{Kind: evidence.ItemKindTool, Tool: l.Item.Tool}}
	}
	return nil
}

func agyItems(event string, l streamLine) []evidence.AgentItem {
	switch event {
	case "step_update":
		su := l.StepUpdate
		if su == nil {
			return nil
		}
		switch su.StepType {
		case "agent_response":
			if su.TextDelta != "" {
				return []evidence.AgentItem{{Kind: evidence.ItemKindText, Text: su.TextDelta}}
			}
		case "tool":
			if su.State != "DONE" {
				return nil
			}
			name := su.ToolName
			var params json.RawMessage
			if su.ToolInfo != nil {
				if name == "" {
					name = su.ToolInfo.Name
				}
				params = su.ToolInfo.Parameters
			}
			return []evidence.AgentItem{{Kind: evidence.ItemKindTool, Tool: normalizeAgyTool(name), Text: toolTarget(params)}}
		}
	case "result":
		res, ok := l.agyResult()
		if !ok || res.Status == "" || res.Status == "SUCCESS" {
			return nil
		}
		text := res.Error
		if text == "" {
			text = res.Status
		}
		return []evidence.AgentItem{{Kind: evidence.ItemKindError, Text: text}}
	}
	return nil
}

func normalizeAgyTool(name string) string {
	switch name {
	case "run_command":
		return "Bash"
	case "read_file", "view_file":
		return "Read"
	case "grep_search":
		return "Grep"
	case "find_by_name":
		return "Glob"
	case "edit_file", "replace_file_content", "multi_replace_file_content":
		return "Edit"
	case "write_file", "write_to_file":
		return "Write"
	default:
		return name
	}
}

func assistantItems(l streamLine) []evidence.AgentItem {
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

// Output reads an agent's whole log, merging incremental text deltas emitted
// by Antigravity into one text item per step.
func Output(data []byte) []evidence.AgentItem {
	items := []evidence.AgentItem{}
	var fold thinkingFold
	inDelta := false
	deltaStep := -1
	for line := range bytes.SplitSeq(data, []byte("\n")) {
		l, ok := decodeLine(line)
		if ok && l.eventName() == "step_update" && l.StepUpdate != nil && l.StepUpdate.StepType == "agent_response" && l.StepUpdate.TextDelta != "" {
			if inDelta && deltaStep == l.StepUpdate.StepIndex && len(items) > 0 && items[len(items)-1].Kind == evidence.ItemKindText {
				items[len(items)-1].Text += l.StepUpdate.TextDelta
				continue
			}
			inDelta = true
			deltaStep = l.StepUpdate.StepIndex
			items = append(items, fold.next([]evidence.AgentItem{{Kind: evidence.ItemKindText, Text: l.StepUpdate.TextDelta}})...)
			continue
		}
		inDelta = false
		deltaStep = -1
		items = append(items, fold.next(Items(line))...)
	}
	return items
}
