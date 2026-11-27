package pkg

import (
	"github.com/aws/aws-sdk-go-v2/service/bedrockruntime/types"
)

// converseRelay traduce los eventos de Bedrock ConverseStream a eventos SSE de Anthropic.
//
// Orden real de Bedrock: messageStart, contentBlockDelta*, contentBlockStop, messageStop, metadata.
// El usage solo llega en metadata (el ultimo), por eso message_delta/message_stop se emiten cuando
// se conocen el stop_reason Y el usage.
type converseRelay struct {
	sse       *anthropicSSE
	xml       *XMLTagBuffer
	stopSeen  bool
	metaSeen  bool
	stopReson string
	usage     sseUsage
}

func newConverseRelay(sse *anthropicSSE, xml *XMLTagBuffer) *converseRelay {
	return &converseRelay{sse: sse, xml: xml, stopReson: "end_turn"}
}

func blockIndex(i *int32) int32 {
	if i == nil {
		return 0
	}
	return *i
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

	case *types.ConverseStreamOutputMemberContentBlockDelta:
		textDelta, ok := e.Value.Delta.(*types.ContentBlockDeltaMemberText)
		if !ok {
			return // razonamiento / tool use: no se reenvia
		}
		// El buffer evita cortar tags XML (<write_to_file>) entre chunks
		if text := r.xml.ProcessChunk(textDelta.Value); text != "" {
			r.sse.Text(blockIndex(e.Value.ContentBlockIndex), text)
		}

	case *types.ConverseStreamOutputMemberContentBlockStop:
		idx := blockIndex(e.Value.ContentBlockIndex)
		if r.xml.HasBufferedContent() {
			r.sse.Text(idx, r.xml.Flush())
		}
		r.sse.Stop(idx)

	case *types.ConverseStreamOutputMemberMessageStop:
		r.stopSeen = true
		if e.Value.StopReason != "" {
			r.stopReson = string(e.Value.StopReason)
		}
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
