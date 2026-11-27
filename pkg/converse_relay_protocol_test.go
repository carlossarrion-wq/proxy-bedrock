package pkg

import (
	"bytes"
	"fmt"
	"testing"

	"github.com/aws/aws-sdk-go-v2/service/bedrockruntime/types"
)

// validateAnthropicSequence aplica las mismas reglas que los SDK de cliente recientes.
// Devuelve el primer incumplimiento encontrado o "" si la secuencia es valida.
func validateAnthropicSequence(evs []sseEvent) string {
	started, stopped := false, false
	open := map[float64]bool{}
	for i, ev := range evs {
		switch ev.Name {
		case "message_start":
			if started {
				return fmt.Sprintf("evento %d: message_start duplicado", i)
			}
			started = true
		case "content_block_start":
			if !started {
				return fmt.Sprintf("evento %d: content_block_start antes de message_start", i)
			}
			open[ev.Data["index"].(float64)] = true
		case "content_block_delta":
			if !started {
				return fmt.Sprintf("evento %d: content_block_delta antes de message_start", i)
			}
			if !open[ev.Data["index"].(float64)] {
				return fmt.Sprintf("evento %d: text part %v not found (delta sin content_block_start)", i, ev.Data["index"])
			}
		case "content_block_stop":
			idx := ev.Data["index"].(float64)
			if !open[idx] {
				return fmt.Sprintf("evento %d: content_block_stop %v sin start", i, idx)
			}
			delete(open, idx)
		case "message_delta", "message_stop":
			if !started {
				return fmt.Sprintf("evento %d: %s antes de message_start", i, ev.Name)
			}
			if stopped {
				return fmt.Sprintf("evento %d: %s despues de message_stop", i, ev.Name)
			}
			if ev.Name == "message_stop" {
				stopped = true
			}
		}
	}
	if !stopped {
		return "el stream termina sin message_stop"
	}
	return ""
}

func TestValidator_RejectsTheOldBrokenStream(t *testing.T) {
	// Secuencia que emitia el proxy antes del arreglo (capturada en local)
	old := `event: content_block_delta
data: {"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"p"}}

event: content_block_stop
data: {"type":"content_block_stop","index":0}

event: message_delta
data: {"type":"message_delta","delta":{"stop_reason":"end_turn","stop_sequence":null},"usage":{"output_tokens":0}}

event: message_stop
data: {"type":"message_stop"}

event: message_start
data: {"type":"message_start","message":{"id":"","type":"message","role":"assistant","content":[],"model":"m","stop_reason":null,"stop_sequence":null,"usage":{"input_tokens":14,"output_tokens":5}}}
`
	if msg := validateAnthropicSequence(parseSSE(t, old)); msg == "" {
		t.Fatal("el validador deberia rechazar el stream antiguo")
	} else {
		t.Logf("stream antiguo rechazado como se esperaba: %s", msg)
	}
}

func TestValidator_AcceptsRelayOutputForRealisticScenarios(t *testing.T) {
	scenarios := map[string][]types.ConverseStreamOutput{
		"texto simple": {
			&types.ConverseStreamOutputMemberMessageStart{},
			textDelta(0, "hola"), stopBlock(0), msgStop(types.StopReasonEndTurn), metadata(10, 2, 0, 0),
		},
		"sin messageStart de bedrock": {
			textDelta(0, "hola"), stopBlock(0), msgStop(types.StopReasonEndTurn), metadata(10, 2, 0, 0),
		},
		"dos bloques de texto": {
			textDelta(0, "a"), stopBlock(0), textDelta(1, "b"), stopBlock(1), msgStop(types.StopReasonEndTurn), metadata(1, 1, 0, 0),
		},
		"respuesta vacia": {
			&types.ConverseStreamOutputMemberMessageStart{}, msgStop(types.StopReasonEndTurn), metadata(5, 0, 0, 0),
		},
		"tag XML partido": {
			textDelta(0, "ok <read_fi"), textDelta(0, "le>"), stopBlock(0), msgStop(types.StopReasonEndTurn), metadata(1, 1, 0, 0),
		},
		"max_tokens con bloque sin cerrar": {
			textDelta(0, "corta"), msgStop(types.StopReasonMaxTokens), metadata(1, 1, 0, 0),
		},
	}
	for name, events := range scenarios {
		t.Run(name, func(t *testing.T) {
			var buf bytes.Buffer
			r := relayFor(&buf)
			r.sse.Start()
			for _, ev := range events {
				r.Handle(ev)
			}
			r.Finalize()
			if msg := validateAnthropicSequence(parseSSE(t, buf.String())); msg != "" {
				t.Fatalf("secuencia invalida: %s\n%s", msg, buf.String())
			}
		})
	}
}
