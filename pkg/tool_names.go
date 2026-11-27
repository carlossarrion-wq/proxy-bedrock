package pkg

import (
	"fmt"
	"regexp"
	"strings"
)

// Bedrock exige nombres de herramienta con [a-zA-Z0-9_-] y un maximo de 64 caracteres.
// Los nombres que no cumplan (p.ej. con puntos o espacios en servidores MCP) se sanean al
// enviarlos y se restauran al devolver el tool_use, para que el cliente reciba su nombre original.
const maxToolNameLen = 64

var invalidToolNameChars = regexp.MustCompile(`[^a-zA-Z0-9_-]`)

type toolNameMapper struct {
	toSafe map[string]string
	toOrig map[string]string
}

func newToolNameMapper() *toolNameMapper {
	return &toolNameMapper{toSafe: map[string]string{}, toOrig: map[string]string{}}
}

// Safe devuelve el nombre valido para Bedrock y lo registra. Es determinista y evita colisiones.
func (m *toolNameMapper) Safe(name string) string {
	if m == nil {
		return name
	}
	if s, ok := m.toSafe[name]; ok {
		return s
	}
	base := invalidToolNameChars.ReplaceAllString(name, "_")
	if base == "" {
		base = "tool"
	}
	if len(base) > maxToolNameLen {
		base = base[:maxToolNameLen]
	}
	safe := base
	for n := 2; ; n++ {
		if orig, taken := m.toOrig[safe]; !taken || orig == name {
			break
		}
		suffix := fmt.Sprintf("_%d", n)
		cut := base
		if len(cut)+len(suffix) > maxToolNameLen {
			cut = cut[:maxToolNameLen-len(suffix)]
		}
		safe = cut + suffix
	}
	m.toSafe[name] = safe
	m.toOrig[safe] = name
	return safe
}

// Original restaura el nombre que uso el cliente. Si no se conoce, devuelve el mismo nombre.
func (m *toolNameMapper) Original(safe string) string {
	if m == nil {
		return safe
	}
	if o, ok := m.toOrig[safe]; ok {
		return o
	}
	return safe
}

// flattenText aplana una lista de bloques tool_result a texto plano (para el modo de reserva).
func flattenText(parts []string) string {
	return strings.TrimSpace(strings.Join(parts, "\n"))
}
