package pkg

import (
	"bytes"
	"strings"
	"testing"

	"github.com/aws/aws-sdk-go-v2/service/bedrockruntime/types"
)

func toolStart(idx int32, id, name string) types.ConverseStreamOutput {
	return &types.ConverseStreamOutputMemberContentBlockStart{Value: types.ContentBlockStartEvent{
		ContentBlockIndex: i32(idx),
		Start:             &types.ContentBlockStartMemberToolUse{Value: types.ToolUseBlockStart{ToolUseId: &id, Name: &name}},
	}}
}

func toolInput(idx int32, part string) types.ConverseStreamOutput {
	return &types.ConverseStreamOutputMemberContentBlockDelta{Value: types.ContentBlockDeltaEvent{
		ContentBlockIndex: i32(idx),
		Delta:             &types.ContentBlockDeltaMemberToolUse{Value: types.ToolUseBlockDelta{Input: &part}},
	}}
}

func TestRelay_ToolUseStreamsAsAnthropicToolUse(t *testing.T) {
	var buf bytes.Buffer
	r := relayFor(&buf)
	for _, ev := range []types.ConverseStreamOutput{
		&types.ConverseStreamOutputMemberMessageStart{},
		textDelta(0, "Voy a buscar."), stopBlock(0),
		toolStart(1, "toolu_1", "jira_demanda_search"),
		toolInput(1, `{"jql":`), toolInput(1, `"assignee = x"}`),
		stopBlock(1),
		msgStop(types.StopReasonToolUse), metadata(10, 4, 0, 0),
	} {
		r.Handle(ev)
	}

	got := parseSSE(t, buf.String())
	if msg := validateAnthropicSequence(got); msg != "" {
		t.Fatalf("secuencia invalida: %s", msg)
	}
	var partial strings.Builder
	var toolBlock map[string]interface{}
	for _, ev := range got {
		if ev.Name == "content_block_start" {
			if cb := ev.Data["content_block"].(map[string]interface{}); cb["type"] == "tool_use" {
				toolBlock = cb
				if ev.Data["index"].(float64) != 1 {
					t.Fatalf("el tool_use debe ser el bloque 1, es %v", ev.Data["index"])
				}
			}
		}
		if ev.Name == "content_block_delta" {
			if d := ev.Data["delta"].(map[string]interface{}); d["type"] == "input_json_delta" {
				partial.WriteString(d["partial_json"].(string))
			}
		}
	}
	if toolBlock == nil || toolBlock["id"] != "toolu_1" {
		t.Fatalf("falta el bloque tool_use: %v", toolBlock)
	}
	if partial.String() != `{"jql":"assignee = x"}` {
		t.Fatalf("input_json acumulado = %q", partial.String())
	}
	if !strings.Contains(buf.String(), `"stop_reason":"tool_use"`) {
		t.Fatal("stop_reason tool_use no propagado")
	}
}

func TestRelay_ToolNameIsRestoredToClientName(t *testing.T) {
	names := newToolNameMapper()
	safe := names.Safe("jira.demanda/search issues")
	var buf bytes.Buffer
	r := newConverseRelay(newAnthropicSSE(&buf, nil, "m", "msg_1"), NewXMLTagBuffer(100), names)
	r.Handle(toolStart(0, "toolu_1", safe))
	r.Handle(stopBlock(0))
	r.Handle(msgStop(types.StopReasonToolUse))
	r.Handle(metadata(1, 1, 0, 0))

	if !strings.Contains(buf.String(), `"name":"jira.demanda/search issues"`) {
		t.Fatalf("el cliente debe recibir su nombre original:\n%s", buf.String())
	}
}

func TestRelay_ToolUseAfterReasoningKeepsIndexesConsecutive(t *testing.T) {
	var buf bytes.Buffer
	r := relayFor(&buf)
	r.Handle(&types.ConverseStreamOutputMemberContentBlockDelta{Value: types.ContentBlockDeltaEvent{
		ContentBlockIndex: i32(0),
		Delta:             &types.ContentBlockDeltaMemberReasoningContent{Value: &types.ReasoningContentBlockDeltaMemberText{Value: "..."}},
	}})
	r.Handle(stopBlock(0))
	r.Handle(toolStart(1, "t1", "tool"))
	r.Handle(toolInput(1, `{}`))
	r.Handle(stopBlock(1))
	r.Handle(msgStop(types.StopReasonToolUse))
	r.Handle(metadata(1, 1, 0, 0))

	for _, ev := range parseSSE(t, buf.String()) {
		if ev.Name == "content_block_start" && ev.Data["index"].(float64) != 0 {
			t.Fatalf("el primer bloque visible debe ser el 0, es %v", ev.Data["index"])
		}
	}
}

func TestMapStopReason(t *testing.T) {
	cases := map[types.StopReason]string{
		types.StopReasonEndTurn:             "end_turn",
		types.StopReasonToolUse:             "tool_use",
		types.StopReasonMaxTokens:           "max_tokens",
		types.StopReasonStopSequence:        "stop_sequence",
		types.StopReasonGuardrailIntervened: "refusal",
		types.StopReasonContentFiltered:     "refusal",
		"":                                  "end_turn",
	}
	for in, want := range cases {
		if got := mapStopReason(in); got != want {
			t.Errorf("mapStopReason(%q) = %q, want %q", in, got, want)
		}
	}
}
