package agent

import (
	"slices"
	"testing"

	"github.com/wo658/redpact/internal/evidence"
)

func TestItems(t *testing.T) {
	tests := []struct {
		name string
		line string
		want []evidence.AgentItem
	}{
		{name: "start-up line", line: `{"type":"system","subtype":"init","session_id":"s","tools":["Read"]}`},
		{
			name: "text and tools",
			line: `{"type":"assistant","message":{"content":[` +
				`{"type":"text","text":"Reading the test."},` +
				`{"type":"tool_use","id":"1","name":"Read","input":{"file_path":"/w/src/a_test.go"}},` +
				`{"type":"tool_use","id":"2","name":"Grep","input":{"pattern":"Refund","path":"src"}},` +
				`{"type":"tool_use","id":"3","name":"Bash","input":{"command":"git log -3","description":"x"}},` +
				`{"type":"tool_use","id":"4","name":"TodoWrite","input":{"todos":[]}},` +
				`{"type":"thinking","thinking":"hmm"}]}}`,
			want: []evidence.AgentItem{
				{Kind: evidence.ItemKindText, Text: "Reading the test."},
				{Kind: evidence.ItemKindTool, Tool: "Read", Text: "/w/src/a_test.go"},
				{Kind: evidence.ItemKindTool, Tool: "Grep", Text: "Refund"},
				{Kind: evidence.ItemKindTool, Tool: "Bash", Text: "git log -3"},
				{Kind: evidence.ItemKindTool, Tool: "TodoWrite"},
				{Kind: evidence.ItemKindThinking},
			},
		},
		{name: "thinking in progress", line: `{"type":"system","subtype":"thinking_tokens","estimated_tokens":4}`, want: []evidence.AgentItem{{Kind: evidence.ItemKindThinking}}},
		{name: "blank text", line: `{"type":"assistant","message":{"content":[{"type":"text","text":"  \n"}]}}`},
		{name: "tool results", line: `{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"1","content":"package a","is_error":false}]}}`},
		{name: "a result repeats the last text", line: `{"type":"result","subtype":"success","is_error":false,"result":"The test expects 10."}`},
		{name: "out of turns", line: `{"type":"result","subtype":"error_max_turns","is_error":true}`, want: []evidence.AgentItem{{Kind: evidence.ItemKindError, Text: "error_max_turns"}}},
		{name: "error with text", line: `{"type":"result","subtype":"success","is_error":true,"result":"Not logged in · Please run /login"}`, want: []evidence.AgentItem{{Kind: evidence.ItemKindError, Text: "Not logged in · Please run /login"}}},
		{name: "not json", line: `redpact: exec: "claude": executable file not found in $PATH`, want: []evidence.AgentItem{{Kind: evidence.ItemKindNote, Text: `redpact: exec: "claude": executable file not found in $PATH`}}},
		{name: "blank line", line: "   "},
		{name: "json of another shape", line: `{"type":"stream_event","event":{}}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Items([]byte(tt.line)); !slices.Equal(got, tt.want) {
				t.Fatalf("Items =\n%+v\nwant\n%+v", got, tt.want)
			}
		})
	}
}

func TestOutputKeepsOneThinkingItemInARow(t *testing.T) {
	const thinking = `{"type":"system","subtype":"thinking_tokens","estimated_tokens":4}` + "\n"
	const read = `{"type":"assistant","message":{"content":[{"type":"tool_use","name":"Read","input":{"file_path":"a.go"}}]}}` + "\n"
	got := Output([]byte(thinking + thinking + read + thinking + thinking))
	want := []evidence.AgentItem{
		{Kind: evidence.ItemKindThinking},
		{Kind: evidence.ItemKindTool, Tool: "Read", Text: "a.go"},
		{Kind: evidence.ItemKindThinking},
	}
	if !slices.Equal(got, want) {
		t.Fatalf("Output =\n%+v\nwant\n%+v", got, want)
	}
}

func TestOutputCodexAndAntigravity(t *testing.T) {
	t.Run("codex jsonl", func(t *testing.T) {
		log := `{"type":"thread.started","thread_id":"0199a213-81c0-7800-8aa1-bbab2a035a53"}` + "\n" +
			`{"type":"item.completed","item":{"id":"i0","type":"reasoning","text":"checking"}}` + "\n" +
			`{"type":"item.completed","item":{"id":"i1","type":"command_execution","command":"git diff"}}` + "\n" +
			`{"type":"item.completed","item":{"id":"i2","type":"file_change","changes":[{"path":"a.go","kind":"update"}]}}` + "\n" +
			`{"type":"item.completed","item":{"id":"i3","type":"agent_message","text":"All clear."}}` + "\n" +
			`{"type":"turn.completed","usage":{"input_tokens":10}}` + "\n"
		want := []evidence.AgentItem{
			{Kind: evidence.ItemKindThinking},
			{Kind: evidence.ItemKindTool, Tool: "Bash", Text: "git diff"},
			{Kind: evidence.ItemKindTool, Tool: "Edit", Text: "a.go"},
			{Kind: evidence.ItemKindText, Text: "All clear."},
		}
		if got := Output([]byte(log)); !slices.Equal(got, want) {
			t.Fatalf("Output =\n%+v\nwant\n%+v", got, want)
		}
	})

	t.Run("codex error", func(t *testing.T) {
		got := Items([]byte(`{"type":"turn.failed","error":{"message":"rate limit"}}`))
		want := []evidence.AgentItem{{Kind: evidence.ItemKindError, Text: "rate limit"}}
		if !slices.Equal(got, want) {
			t.Fatalf("Items = %+v, want %+v", got, want)
		}
	})

	t.Run("agy stream-json merges deltas", func(t *testing.T) {
		log := `{"event":"init","conversation_id":"c3b66b04-872b-4fbe-a3a4-058a026ef20a","init":{"cwd":"/w"}}` + "\n" +
			`{"event":"step_update","step_update":{"step_index":0,"state":"DONE","step_type":"user_input"}}` + "\n" +
			`{"event":"step_update","step_update":{"step_index":1,"state":"DONE","step_type":"tool","tool_name":"run_command","tool_info":{"name":"run_command","parameters":{"CommandLine":"git status"}}}}` + "\n" +
			`{"event":"step_update","step_update":{"step_index":2,"state":"ACTIVE","step_type":"agent_response","text_delta":"Looks "}}` + "\n" +
			`{"event":"step_update","step_update":{"step_index":2,"state":"DONE","step_type":"agent_response","text_delta":"good."}}` + "\n" +
			`{"event":"result","result":{"conversation_id":"c3b66b04-872b-4fbe-a3a4-058a026ef20a","status":"SUCCESS","response":"Looks good."}}` + "\n"
		want := []evidence.AgentItem{
			{Kind: evidence.ItemKindTool, Tool: "Bash", Text: "git status"},
			{Kind: evidence.ItemKindText, Text: "Looks good."},
		}
		if got := Output([]byte(log)); !slices.Equal(got, want) {
			t.Fatalf("Output =\n%+v\nwant\n%+v", got, want)
		}
	})

	t.Run("agy error result", func(t *testing.T) {
		got := Items([]byte(`{"event":"result","result":{"status":"ERROR","error":"authentication required"}}`))
		want := []evidence.AgentItem{{Kind: evidence.ItemKindError, Text: "authentication required"}}
		if !slices.Equal(got, want) {
			t.Fatalf("Items = %+v, want %+v", got, want)
		}
	})
}

func TestSessionID(t *testing.T) {
	tests := []struct {
		name string
		line string
		want string
	}{
		{"codex thread.started", `{"type":"thread.started","thread_id":"0199a213-81c0-7800-8aa1-bbab2a035a53"}`, "0199a213-81c0-7800-8aa1-bbab2a035a53"},
		{"agy init", `{"event":"init","conversation_id":"c3b66b04-872b-4fbe-a3a4-058a026ef20a"}`, "c3b66b04-872b-4fbe-a3a4-058a026ef20a"},
		{"agy result", `{"event":"result","result":{"conversation_id":"c3b66b04-872b-4fbe-a3a4-058a026ef20a","status":"SUCCESS"}}`, "c3b66b04-872b-4fbe-a3a4-058a026ef20a"},
		{"invalid id ignored", `{"type":"thread.started","thread_id":"--bad"}`, ""},
		{"other line", `{"type":"assistant"}`, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := SessionID([]byte(tt.line)); got != tt.want {
				t.Fatalf("SessionID = %q, want %q", got, tt.want)
			}
		})
	}
}
