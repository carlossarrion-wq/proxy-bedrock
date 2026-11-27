package pkg

import (
	"strings"
	"testing"
)

func TestXMLTagBuffer_NoBracketSendsEverything(t *testing.T) {
	b := NewXMLTagBuffer(100)

	got := b.ProcessChunk("hola mundo")
	if got != "hola mundo" {
		t.Fatalf("expected full text, got %q", got)
	}
	if b.HasBufferedContent() {
		t.Fatal("buffer should be empty")
	}
}

func TestXMLTagBuffer_EmptyChunk(t *testing.T) {
	b := NewXMLTagBuffer(100)

	if got := b.ProcessChunk(""); got != "" {
		t.Fatalf("expected empty string, got %q", got)
	}
	if b.HasBufferedContent() {
		t.Fatal("buffer should be empty")
	}
}

func TestXMLTagBuffer_CompleteTagSendsEverything(t *testing.T) {
	b := NewXMLTagBuffer(100)

	got := b.ProcessChunk("texto <write_to_file>")
	if got != "texto <write_to_file>" {
		t.Fatalf("expected full text, got %q", got)
	}
	if b.HasBufferedContent() {
		t.Fatal("buffer should be empty after complete tag")
	}
}

func TestXMLTagBuffer_SplitTagAcrossChunks(t *testing.T) {
	b := NewXMLTagBuffer(100)

	first := b.ProcessChunk("antes <write_fi")
	if first != "antes " {
		t.Fatalf("expected text before the tag, got %q", first)
	}
	if !b.HasBufferedContent() {
		t.Fatal("incomplete tag should be buffered")
	}

	second := b.ProcessChunk("le>contenido")
	if second != "<write_file>contenido" {
		t.Fatalf("expected reassembled tag, got %q", second)
	}
	if b.HasBufferedContent() {
		t.Fatal("buffer should be empty after tag completes")
	}
}

func TestXMLTagBuffer_TagSplitInMultipleChunks(t *testing.T) {
	b := NewXMLTagBuffer(100)

	var out strings.Builder
	for _, chunk := range []string{"<", "read", "_fi", "le>", "ok"} {
		out.WriteString(b.ProcessChunk(chunk))
	}
	out.WriteString(b.Flush())

	if out.String() != "<read_file>ok" {
		t.Fatalf("expected %q, got %q", "<read_file>ok", out.String())
	}
}

func TestXMLTagBuffer_LoneBracketAtEnd(t *testing.T) {
	b := NewXMLTagBuffer(100)

	got := b.ProcessChunk("abc <")
	if got != "abc " {
		t.Fatalf("expected %q, got %q", "abc ", got)
	}
	if !b.HasBufferedContent() {
		t.Fatal("lone bracket should be buffered")
	}
}

func TestXMLTagBuffer_NonTagBracketIsNotBuffered(t *testing.T) {
	b := NewXMLTagBuffer(100)

	// "< 5" no parece un tag (espacio tras '<'), debe enviarse completo
	got := b.ProcessChunk("si a < 5 entonces")
	if got != "si a < 5 entonces" {
		t.Fatalf("expected full text, got %q", got)
	}
	if b.HasBufferedContent() {
		t.Fatal("non-tag bracket must not be buffered")
	}
}

func TestXMLTagBuffer_BracketTooFarFromEnd(t *testing.T) {
	b := NewXMLTagBuffer(5)

	text := "<abc" + strings.Repeat("x", 20)
	got := b.ProcessChunk(text)
	if got != text {
		t.Fatalf("expected full text when '<' is beyond buffer size, got %q", got)
	}
	if b.HasBufferedContent() {
		t.Fatal("buffer should be empty")
	}
}

func TestXMLTagBuffer_FlushReturnsPendingContent(t *testing.T) {
	b := NewXMLTagBuffer(100)

	b.ProcessChunk("fin <incompl")
	if got := b.Flush(); got != "<incompl" {
		t.Fatalf("expected %q, got %q", "<incompl", got)
	}
	if b.HasBufferedContent() {
		t.Fatal("buffer should be empty after flush")
	}
	if got := b.Flush(); got != "" {
		t.Fatalf("second flush should be empty, got %q", got)
	}
}

func TestLoadXMLBufferConfigWithEnv(t *testing.T) {
	tests := []struct {
		name  string
		value string
		want  int
	}{
		{"default", "", 100},
		{"custom", "250", 250},
		{"invalid falls back to default", "abc", 100},
		{"zero falls back to default", "0", 100},
		{"negative falls back to default", "-5", 100},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("XML_BUFFER_MAX_SIZE", tt.value)
			if got := LoadXMLBufferConfigWithEnv().MaxBufferSize; got != tt.want {
				t.Fatalf("expected %d, got %d", tt.want, got)
			}
		})
	}
}
