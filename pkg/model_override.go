package pkg

import (
	"context"
	"strings"

	"bedrock-proxy-test/pkg/amslog"
)

// MODEL_OVERRIDE permite cambiar de forma transparente el modelo al que llaman TODOS los usuarios,
// sin emitir tokens ni perfiles de inferencia nuevos. El perfil que lleva el token se ignora y se
// usa en su lugar el valor de MODEL_OVERRIDE (p.ej. eu.anthropic.claude-sonnet-4-6).
//
// MODEL_OVERRIDE_APPLIES_TO limita el cambio a los perfiles cuyo modelo base contenga alguno de esos
// textos (por defecto "sonnet"), para no mover por error a un usuario de Haiku u Opus a un modelo
// distinto. Si el modelo base no se puede determinar, NO se sustituye (se conserva el perfil del
// usuario): preferimos no cambiar a cambiar a ciegas.

// modelResolverFunc resuelve un ARN de perfil de aplicacion a su model_id base.
type modelResolverFunc func(profile string) (string, error)

// parseCSV devuelve los elementos no vacios, en minusculas y sin espacios.
func parseCSV(raw string) []string {
	var out []string
	for _, p := range strings.Split(raw, ",") {
		if p = strings.ToLower(strings.TrimSpace(p)); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// effectiveModel decide con que modelo/perfil se llama a Bedrock.
// Devuelve el modelo final, si se ha sustituido y, cuando no, el motivo.
func effectiveModel(profile, override string, appliesTo []string, resolve modelResolverFunc) (model string, overridden bool, reason string) {
	override = strings.TrimSpace(override)
	if override == "" {
		return profile, false, "disabled"
	}
	if profile == override {
		return profile, false, "same_model"
	}
	if len(appliesTo) == 0 {
		return override, true, ""
	}

	base := profile
	if strings.HasPrefix(profile, "arn:") {
		if resolve == nil {
			return profile, false, "unresolvable"
		}
		b, err := resolve(profile)
		if err != nil || b == "" {
			return profile, false, "resolve_failed"
		}
		base = b
	}

	base = strings.ToLower(base)
	for _, pattern := range appliesTo {
		if strings.Contains(base, pattern) {
			return override, true, ""
		}
	}
	return profile, false, "excluded"
}

// effectiveModel aplica MODEL_OVERRIDE al perfil del usuario y deja traza de cada sustitucion.
func (this *BedrockClient) effectiveModel(ctx context.Context, profile string) string {
	var resolve modelResolverFunc
	if this.modelResolver != nil {
		resolve = this.modelResolver.ResolveModelID
	}

	model, overridden, reason := effectiveModel(profile, this.config.ModelOverride, this.config.ModelOverrideAppliesTo, resolve)

	if Logger != nil {
		switch {
		case overridden:
			Logger.InfoContext(ctx, amslog.Event{
				Name:    "BEDROCK_MODEL_OVERRIDE",
				Message: "Model overridden by MODEL_OVERRIDE",
				Fields:  map[string]interface{}{"from_profile": profile, "to_model": model},
			})
		case reason == "resolve_failed" || reason == "unresolvable" || reason == "excluded":
			Logger.WarningContext(ctx, amslog.Event{
				Name:    "BEDROCK_MODEL_OVERRIDE_SKIPPED",
				Message: "MODEL_OVERRIDE not applied; keeping the user's inference profile",
				Fields:  map[string]interface{}{"profile": profile, "reason": reason},
			})
		}
	}
	return model
}
