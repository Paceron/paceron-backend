package config

import (
	"os"
	"strings"
)

// AiServerEnv es la configuración del servidor de IA que viene del entorno.
//
//   - AI_SERVER_CONFIG_SOURCE: "db" (default) lee URL y token de la tabla
//     ai_parameters (registro AI_SERVER), que se puede rotar sin redeploy;
//     "env" usa AI_SERVER_URL y AI_SERVER_TOKEN (cómodo para desarrollo local).
//   - AI_SERVER_URL: URL base del servidor de IA (el harness, no el motor), ej.
//     http://127.0.0.1:8100 o la del pod.
//   - AI_SERVER_TOKEN: token de servicio del servidor de IA (su AI_SERVICE_TOKEN).
//   - AI_SERVER_HARNESS: harness a usar, default "rag".
type AiServerEnv struct {
	FromDB  bool
	URL     string
	Token   string
	Harness string
}

func LoadAiServerEnv() AiServerEnv {
	return parseAiServerEnv(os.Getenv)
}

func parseAiServerEnv(get func(string) string) AiServerEnv {
	harness := strings.TrimSpace(get("AI_SERVER_HARNESS"))
	if harness == "" {
		harness = "rag"
	}
	return AiServerEnv{
		FromDB:  !strings.EqualFold(strings.TrimSpace(get("AI_SERVER_CONFIG_SOURCE")), "env"),
		URL:     strings.TrimSpace(get("AI_SERVER_URL")),
		Token:   strings.TrimSpace(get("AI_SERVER_TOKEN")),
		Harness: harness,
	}
}
