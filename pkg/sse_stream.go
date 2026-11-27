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
// Los clientes recientes (AI SDK, @anthropic-ai/sdk) validan esa secuencia y fallan con errores como
// "text part 0 not found" si llega un delta sin su content_block_start, o si message_start llega tarde.
type anthropicSSE struct {
	w        io.Writer
	flush    func()
	model    string
	id       string
	started  bool
	finished bool
	open     map[int32]bool
}

func newAnthropicSSE(w io.Writer, flush func(), model, id string) *anthropicSSE {
	if flush == nil {
		flush = func() {}
	}
	return &anthropicSSE{w: w, flush: flush, model: model, id: id, open: map[int32]bool{}}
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

// Text emite un fragmento de texto, abriendo antes el bloque si todavia no lo esta.
func (s *anthropicSSE) Text(index int32, text string) {
	if s.finished || text == "" {
		return
	}
	s.Start()
	if !s.open[index] {
		s.open[index] = true
		s.emit("content_block_start", map[string]interface{}{
			"type":          "content_block_start",
			"index":         index,
			"content_block": map[string]interface{}{"type": "text", "text": ""},
		})
	}
	s.emit("content_block_delta", map[string]interface{}{
		"type":  "content_block_delta",
		"index": index,
		"delta": map[string]interface{}{"type": "text_delta", "text": text},
	})
}

// Stop cierra el bloque solo si llego a abrirse (p.ej. los bloques de razonamiento no se emiten).
func (s *anthropicSSE) Stop(index int32) {
	if s.finished || !s.open[index] {
		return
	}
	delete(s.open, index)
	s.emit("content_block_stop", map[string]interface{}{"type": "content_block_stop", "index": index})
}

// Finish cierra los bloques pendientes y emite message_delta (con el usage real) y message_stop.
func (s *anthropicSSE) Finish(stopReason string, usage sseUsage) {
	if s.finished {
		return
	}
	s.Start()

	pending := make([]int, 0, len(s.open))
	for idx := range s.open {
		pending = append(pending, int(idx))
	}
	sort.Ints(pending)
	for _, idx := range pending {
		s.Stop(int32(idx))
	}

	s.finished = true
	s.emit("message_delta", map[string]interface{}{
		"type":  "message_delta",
		"delta": map[string]interface{}{"stop_reason": stopReason, "stop_sequence": nil},
		"usage": usage,
	})
	s.emit("message_stop", map[string]interface{}{"type": "message_stop"})
}
