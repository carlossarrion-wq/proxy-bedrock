package pkg

import (
	"errors"
	"testing"

	"bedrock-proxy-test/pkg/metrics"
)

const (
	sonnet46EU = "eu.anthropic.claude-sonnet-4-6"
	arnSonnet  = "arn:aws:bedrock:eu-west-1:701055077130:application-inference-profile/hio2o5etdowi"
	arnHaiku   = "arn:aws:bedrock:eu-west-1:701055077130:application-inference-profile/kb2twga41cr4"
)

// resolver de pruebas: simula la tabla identity-manager-profiles-tbl -> identity-manager-models-tbl
func fakeResolver(profile string) (string, error) {
	switch profile {
	case arnSonnet:
		return "eu.anthropic.claude-sonnet-4-5-20250929-v1:0", nil
	case arnHaiku:
		return "eu.anthropic.claude-haiku-4-5-20251001-v1:0", nil
	}
	return "", errors.New("perfil desconocido")
}

func TestEffectiveModel_DisabledKeepsUserProfile(t *testing.T) {
	got, over, reason := effectiveModel(arnSonnet, "", []string{"sonnet"}, fakeResolver)
	if got != arnSonnet || over || reason != "disabled" {
		t.Fatalf("sin override debe conservar el perfil: got=%q over=%v reason=%q", got, over, reason)
	}
	// solo espacios tambien cuenta como desactivado
	if got, over, _ := effectiveModel(arnSonnet, "   ", nil, nil); got != arnSonnet || over {
		t.Fatalf("override en blanco debe estar desactivado: %q %v", got, over)
	}
}

func TestEffectiveModel_SonnetProfileIsOverridden(t *testing.T) {
	got, over, _ := effectiveModel(arnSonnet, sonnet46EU, []string{"sonnet"}, fakeResolver)
	if got != sonnet46EU || !over {
		t.Fatalf("un perfil Sonnet debe pasar a %q: got=%q over=%v", sonnet46EU, got, over)
	}
}

func TestEffectiveModel_HaikuIsExcluded(t *testing.T) {
	got, over, reason := effectiveModel(arnHaiku, sonnet46EU, []string{"sonnet"}, fakeResolver)
	if got != arnHaiku || over || reason != "excluded" {
		t.Fatalf("Haiku no debe moverse a Sonnet: got=%q over=%v reason=%q", got, over, reason)
	}
}

func TestEffectiveModel_UnresolvableProfileIsNotOverridden(t *testing.T) {
	// Si no sabemos que modelo es, es mas seguro no tocarlo
	got, over, reason := effectiveModel("arn:aws:bedrock:eu-west-1:1:application-inference-profile/zzz", sonnet46EU, []string{"sonnet"}, fakeResolver)
	if over || reason != "resolve_failed" || got == sonnet46EU {
		t.Fatalf("un perfil no resoluble debe conservarse: got=%q over=%v reason=%q", got, over, reason)
	}
	if _, over, reason := effectiveModel(arnSonnet, sonnet46EU, []string{"sonnet"}, nil); over || reason != "unresolvable" {
		t.Fatalf("sin resolver (sin BD) tampoco se sustituye: over=%v reason=%q", over, reason)
	}
}

func TestEffectiveModel_EmptyAppliesToMeansEverything(t *testing.T) {
	got, over, _ := effectiveModel(arnHaiku, sonnet46EU, nil, nil)
	if got != sonnet46EU || !over {
		t.Fatalf("sin filtro debe sustituir todo, sin necesidad de resolver: got=%q over=%v", got, over)
	}
}

func TestEffectiveModel_SameModelIsNoop(t *testing.T) {
	got, over, reason := effectiveModel(sonnet46EU, sonnet46EU, []string{"sonnet"}, fakeResolver)
	if got != sonnet46EU || over || reason != "same_model" {
		t.Fatalf("got=%q over=%v reason=%q", got, over, reason)
	}
}

func TestEffectiveModel_PlainModelIDIsMatchedWithoutResolver(t *testing.T) {
	// Un perfil que no es ARN (p.ej. "eu.anthropic.claude-sonnet-4-5-...") se evalua tal cual
	got, over, _ := effectiveModel("eu.anthropic.claude-sonnet-4-5-20250929-v1:0", sonnet46EU, []string{"sonnet"}, nil)
	if got != sonnet46EU || !over {
		t.Fatalf("got=%q over=%v", got, over)
	}
	if got, over, _ := effectiveModel("eu.anthropic.claude-haiku-4-5-20251001-v1:0", sonnet46EU, []string{"sonnet"}, nil); over || got == sonnet46EU {
		t.Fatalf("Haiku sin ARN tampoco debe moverse: got=%q over=%v", got, over)
	}
}

func TestParseCSV(t *testing.T) {
	got := parseCSV(" Sonnet, opus ,, ")
	if len(got) != 2 || got[0] != "sonnet" || got[1] != "opus" {
		t.Fatalf("parseCSV = %#v", got)
	}
	if len(parseCSV("")) != 0 {
		t.Fatal("cadena vacia debe dar lista vacia")
	}
}

func TestModelOverrideConfigFromEnv(t *testing.T) {
	t.Setenv("MODEL_OVERRIDE", "  "+sonnet46EU+" ")
	t.Setenv("MODEL_OVERRIDE_APPLIES_TO", "")
	cfg := LoadBedrockConfigWithEnv()
	if cfg.ModelOverride != sonnet46EU {
		t.Fatalf("ModelOverride = %q", cfg.ModelOverride)
	}
	if len(cfg.ModelOverrideAppliesTo) != 0 {
		t.Fatalf("APPLIES_TO vacio explicito = sin filtro: %#v", cfg.ModelOverrideAppliesTo)
	}
}

func TestModelOverrideConfigDefaults(t *testing.T) {
	t.Setenv("MODEL_OVERRIDE", "")
	cfg := LoadBedrockConfigWithEnv()
	if cfg.ModelOverride != "" {
		t.Fatalf("por defecto el override debe estar desactivado, es %q", cfg.ModelOverride)
	}
	if len(cfg.ModelOverrideAppliesTo) != 1 || cfg.ModelOverrideAppliesTo[0] != "sonnet" {
		t.Fatalf("por defecto solo se aplica a sonnet: %#v", cfg.ModelOverrideAppliesTo)
	}
}

// El coste debe poder calcularse con el modelo sustituido; si no, queda registrado como $0 en silencio.
func TestPricingKnowsOverrideTargets(t *testing.T) {
	for _, id := range []string{
		"eu.anthropic.claude-sonnet-4-6", "global.anthropic.claude-sonnet-4-6",
		"eu.anthropic.claude-sonnet-5-5", "global.anthropic.claude-sonnet-5-5",
	} {
		cost, err := metrics.CalculateCostWithCacheAndResolver(id, 1_000_000, 1_000_000, 0, 0, nil)
		if err != nil || cost <= 0 {
			t.Errorf("sin precio para %s: cost=%v err=%v", id, cost, err)
		}
	}
	// Sonnet 4.6 en la UE: $3,30 + $16,50 por 1M de input + 1M de output
	if cost, _ := metrics.CalculateCostWithCacheAndResolver("eu.anthropic.claude-sonnet-4-6", 1_000_000, 1_000_000, 0, 0, nil); cost < 19.79 || cost > 19.81 {
		t.Errorf("coste de 4.6 eu. = %v, esperado 19.80", cost)
	}
	// Sonnet 5.5 en la UE: $2,20 + $11,00
	if cost, _ := metrics.CalculateCostWithCacheAndResolver("eu.anthropic.claude-sonnet-5-5", 1_000_000, 1_000_000, 0, 0, nil); cost < 13.19 || cost > 13.21 {
		t.Errorf("coste de 5.5 eu. = %v, esperado 13.20", cost)
	}
}
