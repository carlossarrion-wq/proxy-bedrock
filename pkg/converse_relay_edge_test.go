package pkg

import (
	"bytes"
	"strings"
	"testing"

	"github.com/aws/aws-sdk-go-v2/service/bedrockruntime/types"
)

func TestRelay_FinalizeClosesMessageWhenMetadataMissing(t *testing.T) {
	var buf bytes.Buffer
	r := relayFor(&buf)
	r.Handle(textDelta(0, "hola"))
	r.Handle(stopBlock(0))
	r.Handle(msgStop(types.StopReasonMaxTokens))
	if strings.Contains(buf.String(), "message_stop") {
		t.Fatal("no debe cerrar antes de conocer el usage")
	}
	r.Finalize()

	got := names(parseSSE(t, buf.String()))
	if got[len(got)-1] != "message_stop" {
		t.Fatalf("Finalize debe cerrar el mensaje: %v", got)
	}
	if !strings.Contains(buf.String(), `"stop_reason":"max_tokens"`) {
		t.Fatal("stop_reason max_tokens no propagado")
	}
}

func TestRelay_FinalizeWithoutStopDoesNothing(t *testing.T) {
	var buf bytes.Buffer
	r := relayFor(&buf)
	r.Handle(textDelta(0, "parcial"))
	r.Finalize() // el stream se corto sin messageStop: no se inventa un cierre "ok"

	if strings.Contains(buf.String(), "message_stop") {
		t.Fatal("no debe emitir message_stop sin messageStop de Bedrock")
	}
}

func TestRelay_XMLTagSplitAcrossChunksIsReassembled(t *testing.T) {
	var buf bytes.Buffer
	r := relayFor(&buf)
	for _, c := range []string{"antes <write_fi", "le>contenido"} {
		r.Handle(textDelta(0, c))
	}
	r.Handle(stopBlock(0))

	var text strings.Builder
	for _, ev := range parseSSE(t, buf.String()) {
		if ev.Name == "content_block_delta" {
			text.WriteString(ev.Data["delta"].(map[string]interface{})["text"].(string))
		}
	}
	if text.String() != "antes <write_file>contenido" {
		t.Fatalf("texto reensamblado = %q", text.String())
	}
}

func TestRelay_ReasoningDeltasDoNotOpenBlocks(t *testing.T) {
	var buf bytes.Buffer
	r := relayFor(&buf)
	r.Handle(&types.ConverseStreamOutputMemberContentBlockDelta{Value: types.ContentBlockDeltaEvent{
		ContentBlockIndex: i32(0),
		Delta:             &types.ContentBlockDeltaMemberReasoningContent{Value: &types.ReasoningContentBlockDeltaMemberText{Value: "pensando"}},
	}})
	r.Handle(stopBlock(0)) // el stop de un bloque que no se abrio NO debe emitirse
	r.Handle(textDelta(1, "respuesta"))
	r.Handle(stopBlock(1))
	r.Handle(msgStop(types.StopReasonEndTurn))
	r.Handle(metadata(1, 1, 0, 0))

	got := parseSSE(t, buf.String())
	if msg := validateAnthropicSequence(got); msg != "" {
		t.Fatalf("secuencia invalida: %s", msg)
	}
	starts, stops := 0, 0
	for _, ev := range got {
		switch ev.Name {
		case "content_block_start":
			starts++
			// El bloque de razonamiento (indice 0 de Bedrock) no se reenvia: el texto debe salir como indice 0,
			// porque los SDK de Anthropic indexan el contenido como un array.
			if ev.Data["index"].(float64) != 0 {
				t.Fatalf("el primer bloque visible debe tener indice 0, tiene %v", ev.Data["index"])
			}
		case "content_block_stop":
			stops++
		}
	}
	if starts != 1 || stops != 1 {
		t.Fatalf("solo el bloque de texto debe abrirse y cerrarse: starts=%d stops=%d", starts, stops)
	}
}

func TestRelay_EveryStopHasMatchingStart(t *testing.T) {
	var buf bytes.Buffer
	r := relayFor(&buf)
	r.Handle(textDelta(0, "a"))
	r.Handle(stopBlock(0))
	r.Handle(textDelta(1, "b"))
	// el bloque 1 queda abierto: Finish debe cerrarlo antes de message_delta
	r.Handle(msgStop(types.StopReasonEndTurn))
	r.Handle(metadata(1, 1, 0, 0))

	open := map[float64]bool{}
	for _, ev := range parseSSE(t, buf.String()) {
		switch ev.Name {
		case "content_block_start":
			open[ev.Data["index"].(float64)] = true
		case "content_block_stop":
			idx := ev.Data["index"].(float64)
			if !open[idx] {
				t.Fatalf("content_block_stop %v sin content_block_start", idx)
			}
			delete(open, idx)
		case "message_delta":
			if len(open) != 0 {
				t.Fatalf("message_delta con bloques aun abiertos: %v", open)
			}
		}
	}
}

func TestRelay_EmptyTextIsIgnored(t *testing.T) {
	var buf bytes.Buffer
	r := relayFor(&buf)
	r.Handle(textDelta(0, ""))
	if strings.Contains(buf.String(), "content_block") {
		t.Fatalf("un delta vacio no debe abrir bloque: %q", buf.String())
	}
}

func TestSSE_JSONEscapesSpecialCharacters(t *testing.T) {
	var buf bytes.Buffer
	sse := newAnthropicSSE(&buf, nil, "m", "msg_1")
	sse.Text(0, "linea1\nlinea2 \"comillas\" \\ <tag>")

	for _, ev := range parseSSE(t, buf.String()) {
		if ev.Name == "content_block_delta" {
			got := ev.Data["delta"].(map[string]interface{})["text"].(string)
			if got != "linea1\nlinea2 \"comillas\" \\ <tag>" {
				t.Fatalf("texto alterado: %q", got)
			}
			return
		}
	}
	t.Fatal("no se emitio content_block_delta")
}
