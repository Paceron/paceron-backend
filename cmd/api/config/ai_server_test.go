package config

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func envOf(m map[string]string) func(string) string { return func(k string) string { return m[k] } }

func TestAiServerEnvPorDefaultLeeDeLaBase(t *testing.T) {
	got := parseAiServerEnv(envOf(nil))
	assert.Equal(t, AiServerEnv{FromDB: true, Harness: "rag"}, got)
}

func TestAiServerEnvDesdeElEntorno(t *testing.T) {
	got := parseAiServerEnv(envOf(map[string]string{
		"AI_SERVER_CONFIG_SOURCE": " ENV ", "AI_SERVER_URL": "http://127.0.0.1:8100", "AI_SERVER_TOKEN": "t", "AI_SERVER_HARNESS": "rag",
	}))
	assert.Equal(t, AiServerEnv{FromDB: false, URL: "http://127.0.0.1:8100", Token: "t", Harness: "rag"}, got)
}

func TestLoadAiServerEnv(t *testing.T) {
	t.Setenv("AI_SERVER_CONFIG_SOURCE", "env")
	t.Setenv("AI_SERVER_URL", "http://x")
	assert.Equal(t, "http://x", LoadAiServerEnv().URL)
}
