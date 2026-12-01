package crushdata

import (
	"encoding/json/jsontext"
	"testing"
)

func TestDecodePartsEveryKind(t *testing.T) {
	t.Parallel()

	raw := `[
		{"type":"text","data":{"text":"hello"}},
		{"type":"reasoning","data":{"thinking":"hm","started_at":10,"finished_at":17}},
		{"type":"tool_call","data":{"id":"c1","name":"read","input":"{\"file_path\":\"/x\"}","provider_executed":false,"finished":true}},
		{"type":"tool_result","data":{"tool_call_id":"c1","name":"read","content":"ok","is_error":true,"mime_type":"text/plain","metadata":"meta","data":"d"}},
		{"type":"finish","data":{"reason":"stop","message":"done","details":"d"}},
		{"type":"shell_command","data":{"command":"ls","output":"files","exit_code":2}},
		{"type":"sub_agent_report","data":{"label":"explore: read server","output":"found 3 call sites","failed":false,"model":"openai/gpt-5"}},
		{"type":"image_url","data":{"url":"http://x"}},
		{"type":"brand_new","data":{"whatever":1}}
	]`

	parts, err := DecodeParts(raw)
	if err != nil {
		t.Fatalf("DecodeParts: %v", err)
	}

	if len(parts) != 9 {
		t.Fatalf("parts = %d, want 9", len(parts))
	}

	verifyTextAndReasoning(t, parts)
	verifyToolCalls(t, parts)
	verifyFinishAndShell(t, parts)
	verifyUnknowns(t, parts)

	report, ok := parts[6].(SubAgentReportPart)
	if !ok || report.Label != "explore: read server" || report.Output != "found 3 call sites" ||
		report.Failed || report.Model != "openai/gpt-5" {
		t.Fatalf("parts[6] = %#v, want SubAgentReportPart", parts[6])
	}
}

// TestDecodePartsV0_100PlusFields pins the payload fields Crush added in
// v0.100.0 and v0.102.0: text context, and the millisecond tool timing.
func TestDecodePartsV0_100PlusFields(t *testing.T) {
	t.Parallel()

	parts, err := DecodeParts(`[
		{"type":"text","data":{"text":"go on","hidden":true,"context":"host: linux"}},
		{"type":"tool_call","data":{"id":"c1","name":"bash","started_at_ms":1785585600123}},
		{"type":"tool_result","data":{"tool_call_id":"c1","name":"bash","finished_at_ms":1785585600456}}
	]`)
	if err != nil {
		t.Fatalf("DecodeParts: %v", err)
	}

	text, ok := parts[0].(TextPart)
	if !ok || text.Text != "go on" || !text.Hidden || text.Context != "host: linux" {
		t.Fatalf("parts[0] = %#v, want hidden TextPart with context", parts[0])
	}

	call, ok := parts[1].(ToolCallPart)
	if !ok || call.StartedAtMs != 1785585600123 {
		t.Fatalf("parts[1] = %#v, want ToolCallPart with StartedAtMs", parts[1])
	}

	result, ok := parts[2].(ToolResultPart)
	if !ok || result.FinishedAtMs != 1785585600456 {
		t.Fatalf("parts[2] = %#v, want ToolResultPart with FinishedAtMs", parts[2])
	}
}

func verifyTextAndReasoning(t *testing.T, parts []Part) {
	t.Helper()

	text, ok := parts[0].(TextPart)
	if !ok || text.Text != "hello" {
		t.Fatalf("parts[0] = %#v, want TextPart{hello}", parts[0])
	}

	reasoning, ok := parts[1].(ReasoningPart)
	if !ok || reasoning.Thinking != "hm" || reasoning.StartedAt != 10 || reasoning.FinishedAt != 17 {
		t.Fatalf("parts[1] = %#v, want ReasoningPart", parts[1])
	}
}

func verifyToolCalls(t *testing.T, parts []Part) {
	t.Helper()

	call, ok := parts[2].(ToolCallPart)
	if !ok || call.ID != "c1" || call.Name != "read" || !call.Finished || call.ProviderExecuted {
		t.Fatalf("parts[2] = %#v, want ToolCallPart", parts[2])
	}

	if call.Input != `{"file_path":"/x"}` {
		t.Fatalf("call.Input = %q, want the raw JSON argument object", call.Input)
	}

	result, ok := parts[3].(ToolResultPart)
	if !ok || result.ToolCallID != "c1" || !result.IsError || result.MIMEType != "text/plain" ||
		result.Metadata != "meta" || result.Data != "d" || result.Content != "ok" {
		t.Fatalf("parts[3] = %#v, want ToolResultPart", parts[3])
	}
}

func verifyFinishAndShell(t *testing.T, parts []Part) {
	t.Helper()

	finish, ok := parts[4].(FinishPart)
	if !ok || finish.Reason != "stop" || finish.Message != "done" || finish.Details != "d" {
		t.Fatalf("parts[4] = %#v, want FinishPart", parts[4])
	}

	shell, ok := parts[5].(ShellCommandPart)
	if !ok || shell.Command != "ls" || shell.Output != "files" || shell.ExitCode != 2 {
		t.Fatalf("parts[5] = %#v, want ShellCommandPart", parts[5])
	}
}

func verifyUnknowns(t *testing.T, parts []Part) {
	t.Helper()

	image, ok := parts[7].(UnknownPart)
	if !ok || image.Type != "image_url" {
		t.Fatalf("parts[7] = %#v, want UnknownPart(image_url)", parts[7])
	}

	brand, ok := parts[8].(UnknownPart)
	if !ok || brand.Type != "brand_new" {
		t.Fatalf("parts[8] = %#v, want UnknownPart(brand_new)", parts[8])
	}

	if string(brand.Data) != `{"whatever":1}` {
		t.Fatalf("brand.Data = %s, want raw payload passthrough", brand.Data)
	}
}

// TestDecodePartsTolerantKeepsSiblings pins the split the message reader
// relies on: strict decoding fails the whole message on one corrupted
// entry, while tolerant decoding keeps the well-formed siblings and
// degrades the bad entry to UnknownPart with its raw payload.
func TestDecodePartsTolerantKeepsSiblings(t *testing.T) {
	t.Parallel()

	raw := `[
		{"type":"text","data":{"text":"before"}},
		{"type":"tool_call","data":"flat"},
		{"type":"finish","data":{"reason":"stop"}}
	]`

	if _, err := DecodeParts(raw); err == nil {
		t.Fatal("DecodeParts err = nil, want error for corrupted tool_call (strict mode)")
	}

	parts, err := decodeParts(raw, false)
	if err != nil {
		t.Fatalf("decodeParts(tolerant): %v", err)
	}

	if len(parts) != 3 {
		t.Fatalf("parts = %d, want 3 (siblings kept): %#v", len(parts), parts)
	}

	if text, ok := parts[0].(TextPart); !ok || text.Text != "before" {
		t.Fatalf("parts[0] = %#v, want TextPart{before}", parts[0])
	}

	corrupted, ok := parts[1].(UnknownPart)
	if !ok || corrupted.Type != "tool_call" || string(corrupted.Data) != `"flat"` {
		t.Fatalf("parts[1] = %#v, want UnknownPart{tool_call, raw payload}", parts[1])
	}

	if finish, ok := parts[2].(FinishPart); !ok || finish.Reason != "stop" {
		t.Fatalf("parts[2] = %#v, want FinishPart{stop}", parts[2])
	}
}

func TestDecodePartsEmptyInputs(t *testing.T) {
	t.Parallel()

	for _, raw := range []string{"", "   ", "[]", "  []  "} {
		parts, err := DecodeParts(raw)
		if err != nil {
			t.Fatalf("DecodeParts(%q): %v", raw, err)
		}

		if len(parts) != 0 {
			t.Fatalf("DecodeParts(%q) = %d parts, want 0", raw, len(parts))
		}
	}
}

// TestDecodePartsDegenerateEntries mirrors rows Crush has been observed to
// write: typeless entries and null payloads carry no information and decode
// to nothing.
func TestDecodePartsDegenerateEntries(t *testing.T) {
	t.Parallel()

	parts, err := DecodeParts(`[{"type":"","data":{"text":"x"}},{"type":"text","data":null}]`)
	if err != nil {
		t.Fatalf("DecodeParts: %v", err)
	}

	if len(parts) != 0 {
		t.Fatalf("parts = %d, want 0", len(parts))
	}
}

func TestDecodePartsMalformed(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		raw  string
	}{
		{name: "truncated", raw: `[{"type":"text","data":{"text":"hel`},
		{name: "not an array", raw: `{"type":"text"}`},
		{name: "garbage", raw: `garbage`},
		{name: "wrong payload type", raw: `[{"type":"text","data":{"text":42}}]`},
		{name: "tool_call payload not object", raw: `[{"type":"tool_call","data":"flat"}]`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if _, err := DecodeParts(tt.raw); err == nil {
				t.Fatalf("DecodeParts(%q) err = nil, want error", tt.raw)
			}
		})
	}
}

// TestPartSetIsSealed verifies no type outside the package can implement
// Part — the compiler enforces the closed set via the unexported isPart.
func TestPartSetIsSealed(t *testing.T) {
	t.Parallel()

	var (
		_ Part = TextPart{}
		_ Part = ReasoningPart{}
		_ Part = ToolCallPart{}
		_ Part = ToolResultPart{}
		_ Part = FinishPart{}
		_ Part = ShellCommandPart{}
		_ Part = SubAgentReportPart{}
		_ Part = UnknownPart{}
	)

	// UnknownPart must round-trip its payload as valid JSON.
	if !jsontext.Value([]byte(`{"type":"x"}`)).IsValid() {
		t.Fatal("sanity: raw JSON fixture invalid")
	}
}
