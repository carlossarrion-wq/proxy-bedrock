package pkg

import (
	"strings"
	"testing"

	"github.com/aws/aws-sdk-go-v2/service/bedrockruntime/types"
)

func TestToolNameMapper(t *testing.T) {
	m := newToolNameMapper()

	if got := m.Safe("jira-demanda__search"); got != "jira-demanda__search" {
		t.Fatalf("un nombre valido no debe cambiar: %q", got)
	}
	safe := m.Safe("mcp.server/tool name")
	if safe != "mcp_server_tool_name" {
		t.Fatalf("saneado = %q", safe)
	}
	if m.Original(safe) != "mcp.server/tool name" {
		t.Fatalf("no se restaura el nombre original: %q", m.Original(safe))
	}
	if m.Safe("mcp.server/tool name") != safe {
		t.Fatal("Safe debe ser determinista")
	}
	if m.Original("desconocido") != "desconocido" {
		t.Fatal("un nombre no registrado debe devolverse tal cual")
	}
}

func TestToolNameMapper_CollisionsAndLength(t *testing.T) {
	m := newToolNameMapper()
	a, b := m.Safe("a.b"), m.Safe("a/b") // ambos saneados darian a_b
	if a == b {
		t.Fatalf("colision: %q == %q", a, b)
	}
	if m.Original(a) != "a.b" || m.Original(b) != "a/b" {
		t.Fatalf("restauracion incorrecta: %q %q", m.Original(a), m.Original(b))
	}
	long := m.Safe(strings.Repeat("x", 100))
	if len(long) > maxToolNameLen {
		t.Fatalf("nombre de %d caracteres, maximo %d", len(long), maxToolNameLen)
	}
	if m.Safe("") == "" {
		t.Fatal("un nombre vacio no puede dar uno vacio")
	}
}

func asBlocks(t *testing.T, msgs []types.Message, i int) []types.ContentBlock {
	t.Helper()
	if i >= len(msgs) {
		t.Fatalf("faltan mensajes: %d", len(msgs))
	}
	return msgs[i].Content
}

func historyWithTool() []interface{} {
	return []interface{}{
		map[string]interface{}{"role": "user", "content": "busca"},
		map[string]interface{}{"role": "assistant", "content": []interface{}{
			map[string]interface{}{"type": "text", "text": "voy"},
			map[string]interface{}{"type": "tool_use", "id": "toolu_1", "name": "mcp.search", "input": map[string]interface{}{"q": "x"}},
		}},
		map[string]interface{}{"role": "user", "content": []interface{}{
			map[string]interface{}{"type": "tool_result", "tool_use_id": "toolu_1", "content": "resultado"},
		}},
	}
}

func TestConvertMessages_NativeKeepsToolBlocks(t *testing.T) {
	names := newToolNameMapper()
	msgs, err := convertAnthropicToBedrockMessages(historyWithTool(), false, newToolConversion(true, names))
	if err != nil {
		t.Fatal(err)
	}
	use, ok := asBlocks(t, msgs, 1)[1].(*types.ContentBlockMemberToolUse)
	if !ok || *use.Value.ToolUseId != "toolu_1" || *use.Value.Name != "mcp_search" {
		t.Fatalf("tool_use mal convertido: %#v", asBlocks(t, msgs, 1)[1])
	}
	res, ok := asBlocks(t, msgs, 2)[0].(*types.ContentBlockMemberToolResult)
	if !ok || *res.Value.ToolUseId != "toolu_1" {
		t.Fatalf("tool_result mal convertido: %#v", asBlocks(t, msgs, 2)[0])
	}
	if txt := res.Value.Content[0].(*types.ToolResultContentBlockMemberText); txt.Value != "resultado" {
		t.Fatalf("contenido = %q", txt.Value)
	}
}

func TestConvertMessages_XMLModeFlattensToolBlocksToText(t *testing.T) {
	msgs, err := convertAnthropicToBedrockMessages(historyWithTool(), false, newToolConversion(false, newToolNameMapper()))
	if err != nil {
		t.Fatal(err)
	}
	for i := range msgs {
		for _, b := range msgs[i].Content {
			switch b.(type) {
			case *types.ContentBlockMemberToolUse, *types.ContentBlockMemberToolResult:
				t.Fatalf("sin toolConfig Bedrock rechaza toolUse/toolResult: %#v", b)
			}
		}
	}
	if txt := asBlocks(t, msgs, 2)[0].(*types.ContentBlockMemberText).Value; !strings.Contains(txt, "resultado") {
		t.Fatalf("el resultado debe conservarse como texto: %q", txt)
	}
}

func TestConvertMessages_OrphanToolResultBecomesText(t *testing.T) {
	// Cline puede recortar el contexto y dejar un tool_result sin su tool_use: Bedrock lo rechazaria
	history := []interface{}{
		map[string]interface{}{"role": "user", "content": []interface{}{
			map[string]interface{}{"type": "tool_result", "tool_use_id": "toolu_perdido", "content": "datos"},
		}},
	}
	msgs, err := convertAnthropicToBedrockMessages(history, false, newToolConversion(true, newToolNameMapper()))
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := asBlocks(t, msgs, 0)[0].(*types.ContentBlockMemberText); !ok {
		t.Fatalf("un tool_result huerfano debe enviarse como texto: %#v", asBlocks(t, msgs, 0)[0])
	}
}

func TestConvertMessages_EmptyAndErrorToolResult(t *testing.T) {
	history := []interface{}{
		map[string]interface{}{"role": "assistant", "content": []interface{}{
			map[string]interface{}{"type": "tool_use", "id": "t1", "name": "x", "input": map[string]interface{}{}},
		}},
		map[string]interface{}{"role": "user", "content": []interface{}{
			map[string]interface{}{"type": "tool_result", "tool_use_id": "t1", "content": "", "is_error": true},
		}},
	}
	msgs, _ := convertAnthropicToBedrockMessages(history, false, newToolConversion(true, newToolNameMapper()))
	res := asBlocks(t, msgs, 1)[0].(*types.ContentBlockMemberToolResult)
	if res.Value.Status != types.ToolResultStatusError {
		t.Fatalf("status = %q", res.Value.Status)
	}
	if len(res.Value.Content) != 1 {
		t.Fatalf("un tool_result vacio debe llevar un texto de relleno, tiene %d bloques", len(res.Value.Content))
	}
}

func TestToolCallModeConfig(t *testing.T) {
	for raw, want := range map[string]string{"": "native", "native": "native", "XML": "xml", " xml ": "xml", "otro": "native"} {
		if got := normalizeToolCallMode(raw); got != want {
			t.Errorf("normalizeToolCallMode(%q) = %q, want %q", raw, got, want)
		}
	}
	if !(&BedrockConfig{ToolCallMode: "native"}).NativeTools() || (&BedrockConfig{ToolCallMode: "xml"}).NativeTools() {
		t.Fatal("NativeTools no respeta ToolCallMode")
	}
}

func endsWithCachePoint(blocks []types.ContentBlock) bool {
	if len(blocks) == 0 {
		return false
	}
	_, ok := blocks[len(blocks)-1].(*types.ContentBlockMemberCachePoint)
	return ok
}

// Regresion: con tool use nativo el ultimo mensaje de usuario acaba en tool_result y antes no llevaba
// cache point, de modo que todo el historial se facturaba como input normal.
func TestConvertMessages_CachePointAfterToolResult(t *testing.T) {
	msgs, err := convertAnthropicToBedrockMessages(historyWithTool(), true, newToolConversion(true, newToolNameMapper()))
	if err != nil {
		t.Fatal(err)
	}
	if !endsWithCachePoint(asBlocks(t, msgs, len(msgs)-1)) {
		t.Fatal("el ultimo mensaje de usuario (tool_result) debe terminar en cache point")
	}
	count := 0
	for _, m := range msgs {
		for _, b := range m.Content {
			if _, ok := b.(*types.ContentBlockMemberCachePoint); ok {
				count++
			}
		}
	}
	if count != 1 {
		t.Fatalf("cache points en mensajes = %d, esperado 1", count)
	}
}

func TestConvertMessages_NoCachePointWhenNotForced(t *testing.T) {
	msgs, _ := convertAnthropicToBedrockMessages(historyWithTool(), false, newToolConversion(true, newToolNameMapper()))
	if endsWithCachePoint(asBlocks(t, msgs, len(msgs)-1)) {
		t.Fatal("sin ForcePromptCaching no debe anadirse cache point")
	}
}

func TestConvertMessages_NoDuplicateCachePointOnText(t *testing.T) {
	history := []interface{}{
		map[string]interface{}{"role": "user", "content": []interface{}{
			map[string]interface{}{"type": "text", "text": "hola"},
		}},
	}
	msgs, _ := convertAnthropicToBedrockMessages(history, true, newToolConversion(true, newToolNameMapper()))
	blocks := asBlocks(t, msgs, 0)
	n := 0
	for _, b := range blocks {
		if _, ok := b.(*types.ContentBlockMemberCachePoint); ok {
			n++
		}
	}
	if n != 1 {
		t.Fatalf("cache points = %d, esperado 1", n)
	}
}
