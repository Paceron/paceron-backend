## Why

El servidor de IA de Paceron (repo `paceron-ai-service`) ya tiene un harness RAG que contesta dudas sobre cómo usar la app. Falta que el entrenador lo pueda usar desde la app: el front nunca habla con el servidor de IA, así que el backend tiene que hacer de pasamanos con el token de servicio.

## What Changes

- **Tabla nueva `ai_parameters`** (paramétrica genérica: `name`, `description`, `active`, `text_val_one..four`, `numeric_val_one..two`). Registro `AI_SERVER`: URL, token y harness del servidor de IA, fallos seguidos y tope de fallos.
- **Config nueva**: `AI_SERVER_CONFIG_SOURCE` (`db` por default, o `env`), `AI_SERVER_URL`, `AI_SERVER_TOKEN`, `AI_SERVER_HARNESS`. La base permite rotar el token del pod sin redeploy; el entorno es para desarrollo local.
- **Endpoints nuevos** (autenticados, solo rol `entrenador`): `POST /api/v1/ai/sessions` y `POST /api/v1/ai/sessions/:id/messages`. Respuesta síncrona `{status, text, thinking[]}`.
- **Bloqueo por fallos**: 10 fallos de conexión seguidos desactivan el registro (`active=false`); una respuesta buena reinicia la cuenta.
- **Script** `cmd/api/scripts/seed_ai_parameters` para crear o rotar el registro leyendo el token del entorno.

## Non-Goals

- WebSocket o streaming: la respuesta llega entera (el front muestra el thinking plegado).
- Persistir el chat en Postgres: las sesiones viven en el servidor de IA.
- Las funciones SQL del contrato de octubre (`TEAM-QUESTION` con contexto y ejecución del SQL): quedan para cuando el harness SQL vuelva.
