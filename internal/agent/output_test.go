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
		{name: "handing in the structured reply", line: `{"type":"assistant","message":{"content":[{"type":"tool_use","id":"1","name":"StructuredOutput","input":{"reply":"x"}}]}}`},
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

func TestStructuredReviewReply(t *testing.T) {
	line := []byte(`{"type":"result","subtype":"success","structured_output":{"reply":"The last run failed.","requestChanges":false}}`)
	got := Items(line)
	if len(got) != 1 || got[0].Text != "The last run failed." {
		t.Fatalf("review reply = %+v", got)
	}
}

func TestOutputKeepsOneThinkingItemInARow(t *testing.T) {
	const thinking = `{"type":"system","subtype":"thinking_tokens","estimated_tokens":4}` + "\n"
	const read = `{"type":"assistant","message":{"content":[{"type":"tool_use","name":"Read","input":{"file_path":"a.go"}}]}}` + "\n"
	got := Output(evidence.AgentRecord{Role: evidence.RoleAsk}, []byte(thinking+thinking+read+thinking+thinking))
	want := []evidence.AgentItem{
		{Kind: evidence.ItemKindThinking},
		{Kind: evidence.ItemKindTool, Tool: "Read", Text: "a.go"},
		{Kind: evidence.ItemKindThinking},
	}
	if !slices.Equal(got, want) {
		t.Fatalf("Output =\n%+v\nwant\n%+v", got, want)
	}
}
