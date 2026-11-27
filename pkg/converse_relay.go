package pkg

import (
	"github.com/aws/aws-sdk-go-v2/service/bedrockruntime/types"
)

// converseRelay traduce los eventos de Bedrock ConverseStream a eventos SSE de Anthropic.
//
// Orden real de Bedrock: messageStart, (contentBlockStart)?, contentBlockDelta*, contentBlockStop,
// messageStop, metadata. El usage solo llega en metadata (el ultimo), por eso message_delta y
// message_stop se emiten cuando se conocen el stop_reason Y el usage.
type converseRelay struct {
	sse       *anthropicSSE
	xml       *XMLTagBuffer
	names     *toolNameMapper
	stopSeen  bool
	metaSeen  bool
	stopReson string
	usage     sseUsage
}

func newConverseRelay(sse *anthropicSSE, xml *XMLTagBuffer, names *toolNameMapper) *converseRelay {
	return &converseRelay{sse: sse, xml: xml, names: names, stopReson: "end_turn"}
}

func blockIndex(i *int32) int32 {
	if i == nil {
		return 0
	}
	return *i
}

// mapStopReason traduce los motivos de parada de Bedrock a los que entienden los clientes de Anthropic.
func mapStopReason(reason types.StopReason) string {
	switch reason {
	case types.StopReasonGuardrailIntervened, types.StopReasonContentFiltered:
		return "refusal"
	case "":
		return "end_turn"
	default: // end_turn, tool_use, max_tokens, stop_sequence ya coinciden
		return string(reason)
	}
}

// Run consume el canal de eventos hasta que se cierra.
func (r *converseRelay) Run(events <-chan types.ConverseStreamOutput) {
	for event := range events {
		r.Handle(event)
	}
}

// Handle procesa un evento de Bedrock.
func (r *converseRelay) Handle(event types.ConverseStreamOutput) {
	switch e := event.(type) {
	case *types.ConverseStreamOutputMemberMessageStart:
		r.sse.Start()

	case *types.ConverseStreamOutputMemberContentBlockStart:
		if tu, ok := e.Value.Start.(*types.ContentBlockStartMemberToolUse); ok {
			r.flushText(blockIndex(e.Value.ContentBlockIndex))
			r.sse.ToolStart(blockIndex(e.Value.ContentBlockIndex), deref(tu.Value.ToolUseId), r.names.Original(deref(tu.Value.Name)))
		}

	case *types.ConverseStreamOutputMemberContentBlockDelta:
		idx := blockIndex(e.Value.ContentBlockIndex)
		switch d := e.Value.Delta.(type) {
		case *types.ContentBlockDeltaMemberText:
			// El buffer evita cortar tags XML (<write_to_file>) entre chunks (modo XML)
			if text := r.xml.ProcessChunk(d.Value); text != "" {
				r.sse.Text(idx, text)
			}
		case *types.ContentBlockDeltaMemberToolUse:
			r.sse.ToolInput(idx, deref(d.Value.Input))
		}
		// razonamiento y otros deltas: no se reenvian

	case *types.ConverseStreamOutputMemberContentBlockStop:
		idx := blockIndex(e.Value.ContentBlockIndex)
		r.flushText(idx)
		r.sse.Stop(idx)

	case *types.ConverseStreamOutputMemberMessageStop:
		r.stopSeen = true
		r.stopReson = mapStopReason(e.Value.StopReason)
		r.tryFinish()

	case *types.ConverseStreamOutputMemberMetadata:
		r.metaSeen = true
		if u := e.Value.Usage; u != nil {
			if u.InputTokens != nil {
				r.usage.InputTokens = *u.InputTokens
			}
			if u.OutputTokens != nil {
				r.usage.OutputTokens = *u.OutputTokens
			}
			if u.CacheReadInputTokens != nil {
				r.usage.CacheReadTokens = *u.CacheReadInputTokens
			}
			if u.CacheWriteInputTokens != nil {
				r.usage.CacheCreationTokens = *u.CacheWriteInputTokens
			}
		}
		r.tryFinish()
	}
}

func (r *converseRelay) flushText(idx int32) {
	if r.xml.HasBufferedContent() {
		r.sse.Text(idx, r.xml.Flush())
	}
}

func (r *converseRelay) tryFinish() {
	if r.stopSeen && r.metaSeen {
		r.sse.Finish(r.stopReson, r.usage)
	}
}

// Finalize debe llamarse cuando el stream termina SIN error: si Bedrock no mando metadata,
// cierra el mensaje igualmente para que el cliente no se quede esperando.
func (r *converseRelay) Finalize() {
	if r.stopSeen {
		r.sse.Finish(r.stopReson, r.usage)
	}
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
