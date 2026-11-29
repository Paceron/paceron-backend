# Tasks

## Restricciones globales

- No cambiar contrato HTTP/DTO/JSON/status/auth/orden/timezone ni mecanismos de negocio.
- Cambios internos y de configuración; tests de paridad/query-count.
- Coverage total ≥85%, sin bajar el umbral; sumar tests de las partes tocadas.
- Stagear rutas explícitas; no `.superpowers/`; commit/push al terminar; el usuario mergea.

## 1. HTTP, contexto y configuración

- [x] 1.1 Agregar middleware de gzip condicional (solo respuestas compresibles, respetar `Content-Encoding`/`Vary`, no comprimir binarios). Verificar con tests de handler y `go test ./cmd/api/app -run 'Gzip|Compression'`.
- [x] 1.2 Configurar timeouts conservadores de `http.Server` y propagar `*gin.Context`/`context.Context` a las consultas de los flujos tocados; no cambiar códigos/errores. Verificar con `go test ./cmd/api/app ./cmd/api/services -run 'Timeout|Context'`.
- [x] 1.3 Hacer configurable el pool de DB (`MaxOpen`, `MaxIdle`, `ConnMaxLifetime`) con defaults actuales seguros; evaluar `SkipDefaultTransaction` solo con tests verdes. Verificar `go test ./cmd/api/infrastructure/postgresdb ./cmd/api/config`.

## 2. Leaderboards y proyecciones

- [x] 2.1 Team leaderboard: resolver solo top 5 + viewer + récord con proyección mínima (sin `dbs.User` completo/password) y sin cambiar ranking/paginación. Verificar `go test ./cmd/api/services -run TestLeaderboardService`.
- [x] 2.2 Dashboard leaderboard: paginar primero y resolver nombres solo de la página; preservar orden/tie-breaks. Verificar `go test ./cmd/api/services -run TestDashboardService_Leaderboard` y query-count.
- [x] 2.3 Rosters/preview: usar proyecciones de usuario sin email/password donde el contrato no los expone. Verificar tests de shape y paridad.

## 3. Pagos, comparación y feedback

- [x] 3.1 Payment received summary: reemplazar las 3 lecturas del mismo historial por una sola consulta/agregado sin cambiar totales. Verificar `go test ./cmd/api/services -run TestPaymentHistoryService` y query-count.
- [x] 3.2 SessionComparison: compartir la carga de datos por sesión/lado en vez de duplicarla; preservar payload. Verificar `go test ./cmd/api/services -run TestDashboardService_SessionComparison`.
- [x] 3.3 Feedback history: evitar recalcular pools `DISTINCT` sobre todo el filtro en cada página; preservar valores/orden. Verificar `go test ./cmd/api/services ./cmd/api/daos -run TestWorkoutFeedback.*History` y query-count.

## 4. Índices idempotentes

- [x] 4.1 Agregar SQL idempotente para índices trigram de búsqueda (`users.name/surname/email`, `teams.name`) y compuesto de pagos (`seller_user_id, concept, created_at, id`), con `IF NOT EXISTS` y sin romper ambientes existentes. Verificar `go test ./cmd/api/daos` y revisar `EXPLAIN` de las búsquedas.
- [x] 4.2 Documentar el orden de aplicación (extensión/índices) y rollback; no ejecutar en producción.

## 5. Verificación final

- [x] 5.1 Ejecutar `TEST_DB_* go test -count=1 ./...`, `go vet ./...`, `go build ./...`, `openspec validate optimizaciones-performance-audit --strict` y `git diff --check`. Evidencia: todos los comandos exit 0.
- [x] 5.2 Medir coverage CI-equivalente y confirmar ≥85%; documentar resultado y cualquier exclusión justificada. Evidencia: 89.7% (15861/17683) con `.testcoverage.yml`; threshold 85% PASS; sin exclusiones nuevas.
