# Bug Fix: Dual Headers Causing Token Truncation

## Fecha
15 de Junio de 2026

## Problema Identificado

### Síntomas
- Errores 401 con mensaje: `"invalid token format: error decoding token: token is malformed: token contains an invalid number of segments"`
- En los logs aparecía solo el header del JWT: `eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9`
- Afectaba a múltiples usuarios desde las IPs 163.116.243.97 y 79.152.108.239

### Causa Raíz

El cliente (Cline) estaba enviando **DOS headers simultáneamente**:

```
Authorization: Bearer eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9
x-api-key: eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9.eyJ1c2VyX2lkIjoiNDIzNTg0NjQtNDBiMS03MGQxLTdkYTUtMTk4Mzg2ZTcyYmNlIi...
```

El código del middleware daba **prioridad al header `Authorization`**, que solo contenía el header del JWT (truncado), ignorando el header `x-api-key` que contenía el token completo.

### Código Problemático (ANTES)

```go
// Intentar extraer token del header Authorization (formato: Bearer <token>)
authHeader := r.Header.Get("Authorization")
if authHeader != "" {
    tokenString, err = ExtractBearerToken(authHeader)
    // ... usa el token truncado
} else {
    // Solo si NO hay Authorization, usa x-api-key
    apiKey := r.Header.Get("x-api-key")
    tokenString = apiKey
}
```

**Problema**: Cuando ambos headers están presentes, se usa `Authorization` (truncado) e ignora `x-api-key` (completo).

## Solución Implementada

### Cambio en el Código

Se invirtió la prioridad para dar preferencia a `x-api-key`:

```go
// PRIORIDAD 1: x-api-key (formato usado por Cline - token completo)
// PRIORIDAD 2: Authorization Bearer (puede estar incompleto si Cline envía ambos)
apiKey := r.Header.Get("x-api-key")
if apiKey != "" {
    tokenString = apiKey
} else {
    // Si no hay x-api-key, intentar con Authorization Bearer
    authHeader := r.Header.Get("Authorization")
    if authHeader != "" {
        tokenString, err = ExtractBearerToken(authHeader)
        // ...
    } else {
        // No hay ninguno de los dos headers
        return error
    }
}
```

### Archivo Modificado
- `proxy-bedrock/pkg/auth/middleware.go` (líneas 87-110)

## Impacto

### Antes del Fix
- ❌ 14 errores 401 en un día
- ❌ Usuarios bloqueados sin poder usar el servicio
- ❌ Token completo ignorado cuando ambos headers presentes

### Después del Fix
- ✅ `x-api-key` tiene prioridad (token completo)
- ✅ Fallback a `Authorization` si `x-api-key` no está presente
- ✅ Compatibilidad con ambos métodos de autenticación
- ✅ Usuarios pueden trabajar normalmente

## Testing

### Escenarios Cubiertos

1. **Solo x-api-key** (Cline normal): ✅ Funciona
2. **Solo Authorization** (otros clientes): ✅ Funciona
3. **Ambos headers** (Cline con bug): ✅ Ahora funciona (usa x-api-key)
4. **Ningún header**: ✅ Error apropiado

## Deployment

### Pasos para Desplegar

```bash
cd proxy-bedrock
# Build
go build -o bin/proxy ./cmd/main.go

# Deploy to ECS (dev)
# ... terraform apply o actualización manual del task definition
```

### Verificación Post-Deployment

```bash
# Verificar que no hay más errores token_decode_failed
aws logs filter-log-events \
  --log-group-name /ecs/bedrock-proxy/dev \
  --filter-pattern '"token_decode_failed"' \
  --start-time $(date -u -v-1H +%s)000
```

## Lecciones Aprendidas

1. **Priorizar headers según el cliente principal**: Cline usa `x-api-key`, debe tener prioridad
2. **Logging mejorado**: El sanitizer estaba ocultando información valiosa para debugging
3. **Testing con múltiples headers**: Añadir tests para casos donde el cliente envía headers duplicados

## Referencias

- Issue: Errores 401 masivos desde IPs 163.116.243.97 y 79.152.108.239
- Usuario afectado: vbayarri@leancustomer.es
- Fecha de detección: 15 de Junio de 2026, 08:45 UTC
- Fecha de fix: 15 de Junio de 2026, 23:30 CEST