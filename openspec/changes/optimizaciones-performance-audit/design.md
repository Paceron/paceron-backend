# Design

## Context

La auditoría de performance encontró mejoras internas de bajo riesgo sin cambios de contrato. Este change implementa solo las que preservan payloads, auth, estados, errores y mecanismos existentes. Quedan fuera el reagrupado SQL del dashboard, rachas incrementales, push/email asíncronos, cachés y cambios de firma de hooks.

## Goals / Non-Goals

- Goal: reducir bytes, round-trips, scans y presión de pool con cambios reversibles.
- Goal: mantener exactamente el contrato HTTP y el comportamiento visible.
- Non-goal: cambiar mecanismos ni agregar infraestructura nueva.

## Decisions

### D1 — Gzip condicional

Agregar middleware Gin que comprima respuestas JSON cuando el cliente envíe `Accept-Encoding: gzip`, con un umbral mínimo y `Vary: Accept-Encoding`. No comprimir errores pequeños ni respuestas ya codificadas. Tests de bytes y paridad de body.

### D2 — Timeouts y contexto

Configurar `http.Server` con `ReadHeaderTimeout`, `ReadTimeout`, `WriteTimeout` e `IdleTimeout` razonables, sin cambiar handlers. Propagar `request.Context()` en las queries nuevas tocadas por este change; no hacer un barrido masivo.

### D3 — Pool configurable y transacciones GORM

Leer `DB_MAX_OPEN_CONNS`/`DB_MAX_IDLE_CONNS`/`DB_CONN_MAX_LIFETIME` con defaults actuales o un default más alto documentado; no hardcodear 5. Habilitar `SkipDefaultTransaction` en GORM solo si los tests confirman que no hay escrituras que dependan de la transacción implícita de una sola operación; si hay riesgo, dejarlo fuera y documentarlo.

### D4 — Leaderboards y rosters con proyección/paginación

- Team leaderboard: resolver solo top 5 + viewer + record, con proyección mínima de usuario (sin password) y batch de nombres.
- Dashboard leaderboard: paginar filas primero y resolver nombres solo de la página.
- Rosters: proyectar solo columnas necesarias.

### D5 — Payment summary en una lectura

Reemplazar las tres lecturas sobre la misma base por una consulta agregada o una lectura única reutilizada para between/all/earliest. Mantener shape y errores.

### D6 — SessionComparison sin duplicación por lado

Cargar una vez los datos compartidos y reutilizarlos para planned/realized. Mantener side shapes y orden.

### D7 — Índices seguros

Agregar índices trigram para búsquedas `ILIKE` de users/teams y un índice compuesto de payments. Usar SQL explícito idempotente (`CREATE EXTENSION IF NOT EXISTS pg_trgm`, `CREATE INDEX IF NOT EXISTS`) en la inicialización existente; no renombrar columnas ni tocar datos.

## Risks / Trade-offs

- [Gzip cambia bytes pero no JSON] → Test de decompresión y paridad; respetar `Vary`.
- [Timeouts pueden cortar requests lentas] → Valores conservadores y tests de servidor.
- [SkipDefaultTransaction puede cambiar atomicidad de una escritura] → Solo si todas las escrituras de una sentencia son atómicas; si no, omitir.
- [Índices trigram requieren extensión] → `IF NOT EXISTS` y fallback documentado; no bloquear arranque si no hay permisos.
- [Paginación antes de nombres cambia el orden de lookup, no el visible] → Tests de paridad de líderboard.

## Migration Plan

Índices idempotentes al arrancar/init; sin migración de datos. Rollback: revertir commit; los índices pueden quedar sin impacto funcional.

## Open Questions

Ninguna.
