package pkg

import (
	"encoding/json"
	"fmt"
	"io"
	"sort"
)

// sseUsage es el bloque `usage` de los eventos message_start / message_delta de Anthropic.
type sseUsage struct {
	InputTokens         int32 `json:"input_tokens"`
	OutputTokens        int32 `json:"output_tokens"`
	CacheCreationTokens int32 `json:"cache_creation_input_tokens"`
	CacheReadTokens     int32 `json:"cache_read_input_tokens"`
}

// anthropicSSE emite el stream en el orden que define el protocolo de Anthropic Messages:
//
//	message_start -> (content_block_start -> content_block_delta* -> content_block_stop)* -> message_delta -> message_stop
//
// Los clientes recientes validan esa secuencia y fallan con errores como "text part 0 not found".
//
// Los indices de bloque que se emiten son consecutivos desde 0, con independencia de los que use
// Bedrock: si el modelo emite razonamiento (que no se reenvia) el primer bloque visible seria el 1
// y los SDK de Anthropic indexan el contenido como un array.
type anthropicSSE struct {
	w        io.Writer
	flush    func()
	model    string
	id       string
	started  bool
	finished bool
	next     int32
	index    map[int32]int32 // indice de Bedrock -> indice emitido
	open     map[int32]bool  // indices emitidos que siguen abiertos
}

func newAnthropicSSE(w io.Writer, flush func(), model, id string) *anthropicSSE {
	if flush == nil {
		flush = func() {}
	}
	return &anthropicSSE{
		w: w, flush: flush, model: model, id: id,
		index: map[int32]int32{}, open: map[int32]bool{},
	}
}

func (s *anthropicSSE) emit(event string, payload interface{}) {
	data, err := json.Marshal(payload)
	if err != nil {
		return
	}
	fmt.Fprintf(s.w, "event: %s\ndata: %s\n\n", event, data)
	s.flush()
}

// Start emite message_start una sola vez. Bedrock solo informa de los tokens al final del stream
// (evento metadata), asi que aqui van a 0 y los valores reales viajan en message_delta.
func (s *anthropicSSE) Start() {
	if s.started {
		return
	}
	s.started = true
	s.emit("message_start", map[string]interface{}{
		"type": "message_start",
		"message": map[string]interface{}{
			"id":            s.id,
			"type":          "message",
			"role":          "assistant",
			"model":         s.model,
			"content":       []interface{}{},
			"stop_reason":   nil,
			"stop_sequence": nil,
			"usage":         sseUsage{},
		},
	})
}

// openBlock reserva un indice de salida para el bloque de Bedrock y emite content_block_start.
func (s *anthropicSSE) openBlock(bedrockIdx int32, block map[string]interface{}) int32 {
	s.Start()
	out := s.next
	s.next++
	s.index[bedrockIdx] = out
	s.open[out] = true
	s.emit("content_block_start", map[string]interface{}{
		"type":          "content_block_start",
		"index":         out,
		"content_block": block,
	})
	return out
}

// Text emite un fragmento de texto, abriendo antes el bloque si todavia no lo esta.
func (s *anthropicSSE) Text(bedrockIdx int32, text string) {
	if s.finished || text == "" {
		return
	}
	out, ok := s.index[bedrockIdx]
	if !ok {
		out = s.openBlock(bedrockIdx, map[string]interface{}{"type": "text", "text": ""})
	}
	s.emit("content_block_delta", map[string]interface{}{
		"type":  "content_block_delta",
		"index": out,
		"delta": map[string]interface{}{"type": "text_delta", "text": text},
	})
}

// ToolStart abre un bloque tool_use. `name` es el nombre original que conoce el cliente.
func (s *anthropicSSE) ToolStart(bedrockIdx int32, id, name string) {
	if s.finished {
		return
	}
	if _, ok := s.index[bedrockIdx]; ok {
		return
	}
	s.openBlock(bedrockIdx, map[string]interface{}{
		"type": "tool_use", "id": id, "name": name, "input": map[string]interface{}{},
	})
}

// ToolInput emite un fragmento del JSON de entrada de la herramienta.
func (s *anthropicSSE) ToolInput(bedrockIdx int32, partialJSON string) {
	if s.finished {
		return
	}
	out, ok := s.index[bedrockIdx]
	if !ok || !s.open[out] {
		return
	}
	s.emit("content_block_delta", map[string]interface{}{
		"type":  "content_block_delta",
		"index": out,
		"delta": map[string]interface{}{"type": "input_json_delta", "partial_json": partialJSON},
	})
}

// Stop cierra el bloque solo si llego a abrirse (los bloques de razonamiento no se emiten).
func (s *anthropicSSE) Stop(bedrockIdx int32) {
	if s.finished {
		return
	}
	out, ok := s.index[bedrockIdx]
	if !ok || !s.open[out] {
		return
	}
	delete(s.index, bedrockIdx)
	delete(s.open, out)
	s.emit("content_block_stop", map[string]interface{}{"type": "content_block_stop", "index": out})
}

// Finish cierra los bloques pendientes y emite message_delta (con el usage real) y message_stop.
func (s *anthropicSSE) Finish(stopReason string, usage sseUsage) {
	if s.finished {
		return
	}
	s.Start()

	pending := make([]int, 0, len(s.open))
	for out := range s.open {
		pending = append(pending, int(out))
	}
	sort.Ints(pending)
	for _, out := range pending {
		delete(s.open, int32(out))
		s.emit("content_block_stop", map[string]interface{}{"type": "content_block_stop", "index": out})
	}

	s.finished = true
	s.emit("message_delta", map[string]interface{}{
		"type":  "message_delta",
		"delta": map[string]interface{}{"stop_reason": stopReason, "stop_sequence": nil},
		"usage": usage,
	})
	s.emit("message_stop", map[string]interface{}{"type": "message_stop"})
}
