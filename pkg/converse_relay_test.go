package pkg

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/aws/aws-sdk-go-v2/service/bedrockruntime/types"
)

type sseEvent struct {
	Name string
	Data map[string]interface{}
}

func parseSSE(t *testing.T, raw string) []sseEvent {
	t.Helper()
	var out []sseEvent
	for _, block := range strings.Split(strings.TrimSpace(raw), "\n\n") {
		if strings.TrimSpace(block) == "" {
			continue
		}
		var ev sseEvent
		for _, line := range strings.Split(block, "\n") {
			switch {
			case strings.HasPrefix(line, "event: "):
				ev.Name = strings.TrimPrefix(line, "event: ")
			case strings.HasPrefix(line, "data: "):
				if err := json.Unmarshal([]byte(strings.TrimPrefix(line, "data: ")), &ev.Data); err != nil {
					t.Fatalf("data no es JSON valido: %v (%q)", err, line)
				}
			}
		}
		out = append(out, ev)
	}
	return out
}

func names(evs []sseEvent) []string {
	n := make([]string, len(evs))
	for i, e := range evs {
		n[i] = e.Name
	}
	return n
}

func i32(v int32) *int32 { return &v }

func textDelta(idx int32, s string) types.ConverseStreamOutput {
	return &types.ConverseStreamOutputMemberContentBlockDelta{Value: types.ContentBlockDeltaEvent{
		ContentBlockIndex: i32(idx),
		Delta:             &types.ContentBlockDeltaMemberText{Value: s},
	}}
}

func stopBlock(idx int32) types.ConverseStreamOutput {
	return &types.ConverseStreamOutputMemberContentBlockStop{Value: types.ContentBlockStopEvent{ContentBlockIndex: i32(idx)}}
}

func msgStop(reason types.StopReason) types.ConverseStreamOutput {
	return &types.ConverseStreamOutputMemberMessageStop{Value: types.MessageStopEvent{StopReason: reason}}
}

func metadata(in, out, cr, cw int32) types.ConverseStreamOutput {
	return &types.ConverseStreamOutputMemberMetadata{Value: types.ConverseStreamMetadataEvent{
		Usage: &types.TokenUsage{InputTokens: i32(in), OutputTokens: i32(out), CacheReadInputTokens: i32(cr), CacheWriteInputTokens: i32(cw)},
	}}
}

func relayFor(buf *bytes.Buffer) *converseRelay {
	sse := newAnthropicSSE(buf, nil, "test-model", "msg_test")
	return newConverseRelay(sse, NewXMLTagBuffer(100), newToolNameMapper())
}

// Orden real de Bedrock: messageStart, deltas, contentBlockStop, messageStop, metadata.
func TestRelay_BedrockOrderProducesAnthropicProtocol(t *testing.T) {
	var buf bytes.Buffer
	r := relayFor(&buf)
	for _, ev := range []types.ConverseStreamOutput{
		&types.ConverseStreamOutputMemberMessageStart{},
		textDelta(0, "p"), textDelta(0, "ong"),
		stopBlock(0),
		msgStop(types.StopReasonEndTurn),
		metadata(14, 5, 3, 2),
	} {
		r.Handle(ev)
	}

	got := parseSSE(t, buf.String())
	want := []string{"message_start", "content_block_start", "content_block_delta", "content_block_delta", "content_block_stop", "message_delta", "message_stop"}
	if strings.Join(names(got), ",") != strings.Join(want, ",") {
		t.Fatalf("orden incorrecto:\n got  %v\n want %v", names(got), want)
	}

	// content_block_start debe preceder al primer delta del indice 0 (causa de "text part 0 not found")
	if got[1].Data["index"].(float64) != 0 {
		t.Fatalf("content_block_start index = %v", got[1].Data["index"])
	}
	if cb := got[1].Data["content_block"].(map[string]interface{}); cb["type"] != "text" {
		t.Fatalf("content_block = %v", cb)
	}

	// el usage real viaja en message_delta, no en message_start
	md := got[5].Data
	usage := md["usage"].(map[string]interface{})
	if usage["input_tokens"] != float64(14) || usage["output_tokens"] != float64(5) ||
		usage["cache_read_input_tokens"] != float64(3) || usage["cache_creation_input_tokens"] != float64(2) {
		t.Fatalf("usage de message_delta incorrecto: %v", usage)
	}
	if md["delta"].(map[string]interface{})["stop_reason"] != "end_turn" {
		t.Fatalf("stop_reason = %v", md["delta"])
	}
}

func TestRelay_NoEventBeforeMessageStart(t *testing.T) {
	var buf bytes.Buffer
	r := relayFor(&buf)
	// sin MessageStart previo de Bedrock: el primer delta debe abrir el mensaje igualmente
	r.Handle(textDelta(0, "hola"))
	r.Handle(stopBlock(0))
	r.Handle(msgStop(types.StopReasonEndTurn))
	r.Handle(metadata(1, 1, 0, 0))

	got := names(parseSSE(t, buf.String()))
	if got[0] != "message_start" {
		t.Fatalf("el primer evento debe ser message_start, fue %v", got)
	}
}

func TestRelay_MessageStartIsEmittedOnce(t *testing.T) {
	var buf bytes.Buffer
	r := relayFor(&buf)
	r.sse.Start() // lo que hace el handler antes de leer el stream
	r.Handle(&types.ConverseStreamOutputMemberMessageStart{})
	r.Handle(textDelta(0, "x"))

	count := 0
	for _, n := range names(parseSSE(t, buf.String())) {
		if n == "message_start" {
			count++
		}
	}
	if count != 1 {
		t.Fatalf("message_start emitido %d veces", count)
	}
}
