package pkg

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/bedrockruntime/document"
	"github.com/aws/aws-sdk-go-v2/service/bedrockruntime/types"

	"bedrock-proxy-test/pkg/amslog"
)

// Modos de tool calling (variable de entorno TOOL_CALL_MODE).
const (
	// ToolCallModeNative reenvia `tools` a Bedrock y devuelve bloques tool_use (versiones recientes de Cline).
	ToolCallModeNative = "native"
	// ToolCallModeXML es el modo antiguo: las herramientas se describen en el system prompt
	// y el modelo las invoca escribiendo XML en el texto.
	ToolCallModeXML = "xml"
)

// emptyToolResultText evita enviar a Bedrock un tool_result vacio, que rechaza.
const emptyToolResultText = "(no output)"

func normalizeToolCallMode(raw string) string {
	if strings.EqualFold(strings.TrimSpace(raw), ToolCallModeXML) {
		return ToolCallModeXML
	}
	return ToolCallModeNative
}

// NativeTools indica si las herramientas del cliente viajan por la API nativa de Bedrock.
func (c *BedrockConfig) NativeTools() bool {
	return c.ToolCallMode != ToolCallModeXML
}

func warnToolBlock(msg string, err error) {
	if Logger == nil {
		return
	}
	text := msg
	if err != nil {
		text = fmt.Sprintf("%s: %v", msg, err)
	}
	Logger.Warning(amslog.Event{
		Name:    "BEDROCK_TOOL_BLOCK_SKIPPED",
		Message: text,
		Error:   &amslog.ErrorInfo{Type: "ConversionWarning", Message: text},
	})
}

// convertImageSource convierte un bloque `source` base64 de Anthropic a ImageBlock de Bedrock.
func convertImageSource(source map[string]interface{}) (*types.ImageBlock, error) {
	if t, _ := source["type"].(string); t != "base64" {
		return nil, fmt.Errorf("unsupported image source type %q", t)
	}
	mediaType, _ := source["media_type"].(string)
	data, _ := source["data"].(string)
	raw, err := base64.StdEncoding.DecodeString(data)
	if err != nil {
		return nil, err
	}
	return &types.ImageBlock{
		Format: types.ImageFormat(strings.TrimPrefix(mediaType, "image/")),
		Source: &types.ImageSourceMemberBytes{Value: raw},
	}, nil
}

// toolConversion lleva el estado de la conversion de tool_use / tool_result del historial.
//
// keep=true: se envian como bloques nativos de Bedrock (requiere toolConfig en la peticion).
// keep=false: se aplanan a texto, porque Bedrock rechaza toolUse/toolResult sin toolConfig.
type toolConversion struct {
	keep  bool
	names *toolNameMapper
	seen  map[string]bool // ids de tool_use ya emitidos como bloque nativo
}

func newToolConversion(keep bool, names *toolNameMapper) *toolConversion {
	return &toolConversion{keep: keep, names: names, seen: map[string]bool{}}
}

func (tc *toolConversion) toolUse(block map[string]interface{}) (types.ContentBlock, bool) {
	id, _ := block["id"].(string)
	name, _ := block["name"].(string)
	if id == "" || name == "" {
		warnToolBlock("tool_use without id or name", nil)
		return nil, false
	}
	input := block["input"]
	if input == nil {
		input = map[string]interface{}{}
	}
	if !tc.keep {
		raw, _ := json.Marshal(input)
		return &types.ContentBlockMemberText{Value: fmt.Sprintf("[Tool call: %s %s]", name, raw)}, true
	}
	tc.seen[id] = true
	return &types.ContentBlockMemberToolUse{Value: types.ToolUseBlock{
		ToolUseId: aws.String(id),
		Name:      aws.String(tc.names.Safe(name)),
		Input:     document.NewLazyDocument(input),
	}}, true
}

// toolResultParts extrae el contenido de un tool_result (string o lista de bloques text/image).
func toolResultParts(block map[string]interface{}) (texts []string, images []*types.ImageBlock) {
	switch c := block["content"].(type) {
	case string:
		if c != "" {
			texts = append(texts, c)
		}
	case []interface{}:
		for _, item := range c {
			m, ok := item.(map[string]interface{})
			if !ok {
				continue
			}
			switch m["type"] {
			case "text":
				if t, _ := m["text"].(string); t != "" {
					texts = append(texts, t)
				}
			case "image":
				src, _ := m["source"].(map[string]interface{})
				img, err := convertImageSource(src)
				if err != nil {
					warnToolBlock("image inside tool_result skipped", err)
					continue
				}
				images = append(images, img)
			}
		}
	}
	return texts, images
}

func (tc *toolConversion) toolResult(block map[string]interface{}) (types.ContentBlock, bool) {
	id, _ := block["tool_use_id"].(string)
	texts, images := toolResultParts(block)

	// Sin tool_use previo en el historial (p.ej. Cline recorto el contexto): Bedrock lo rechazaria.
	if !tc.keep || id == "" || !tc.seen[id] {
		if tc.keep {
			warnToolBlock("tool_result without matching tool_use, sent as text", nil)
		}
		body := flattenText(texts)
		if body == "" {
			body = emptyToolResultText
		}
		return &types.ContentBlockMemberText{Value: "[Tool result]\n" + body}, true
	}

	var content []types.ToolResultContentBlock
	for _, t := range texts {
		content = append(content, &types.ToolResultContentBlockMemberText{Value: t})
	}
	for _, img := range images {
		content = append(content, &types.ToolResultContentBlockMemberImage{Value: *img})
	}
	if len(content) == 0 {
		content = []types.ToolResultContentBlock{&types.ToolResultContentBlockMemberText{Value: emptyToolResultText}}
	}
	result := types.ToolResultBlock{ToolUseId: aws.String(id), Content: content}
	if isErr, _ := block["is_error"].(bool); isErr {
		result.Status = types.ToolResultStatusError
	}
	return &types.ContentBlockMemberToolResult{Value: result}, true
}
