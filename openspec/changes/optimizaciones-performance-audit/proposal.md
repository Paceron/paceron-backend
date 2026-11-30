# Proposal

## Why

La auditoría de performance encontró mejoras sustanciales que no requieren cambiar el contrato HTTP ni el mecanismo funcional: compresión de respuestas, timeouts/pool/config de runtime, proyecciones y paginación de leaderboards, consolidación de lecturas de pagos, deduplicación de comparaciones, proyecciones de roster e índices de búsqueda/pagos. También hay deuda de coverage que conviene subir progresivamente.

## Objetivo

Implementar solo mejoras internas y reversibles, preservando payloads, auth, orden, errores, timezone y semántica actual, con tests de paridad/query-count y coverage creciente.

## Alcance

- Gzip condicional para respuestas JSON grandes.
- Timeouts de servidor y `WithContext` en operaciones de request.
- Pool de DB configurable por entorno; `SkipDefaultTransaction` donde sea seguro.
- Leaderboard de equipo: proyectar solo usuarios necesarios y resolver nombres después de paginar.
- Dashboard leaderboard: resolver nombres solo para la página devuelta.
- Resumen de pagos recibidos: una lectura base en vez de tres.
- `SessionComparison`: eliminar duplicación por lado.
- Proyecciones de usuario en rosters/preview (sin password).
- Índices: trigram para búsquedas `ILIKE` y compuesto de pagos.
- Tests de paridad, query-count, benchmarks locales y coverage.

## What Changes

- Middleware de compresión condicional y configuración de timeouts.
- Config de pool por env; defaults actuales preservados.
- Nuevas queries/proyecciones en leaderboards, pagos, comparación y rosters.
- Migración SQL idempotente para índices (sin tocar datos).
- Tests nuevos en paquetes con deuda para subir coverage de forma gradual.

## No alcance

- No cambiar endpoints, DTOs, JSON, status codes, auth, orden, timezone, errores ni frontend.
- No cambiar el mecanismo de dashboard `FindSeries` (agregación SQL/pushdown) ni el de rachas incrementales.
- No volver asíncronos push/email ni cambiar hooks/goroutines.
- No agregar cachés de request ni rediseñar modelos.
- No tocar producción.

## Capabilities

Ninguna: cambio interno de performance sin cambio de comportamiento; `skip_specs: true`.

## Métrica de éxito

- Respuestas grandes comprimidas cuando el cliente lo acepta; payload idéntico.
- Leaderboards: menos filas/columnas resueltas; mismo top/page/viewer.
- Pagos: 3→1 lectura base; mismos totales.
- Índices aplicados de forma idempotente y usados por los planes.
- Suite completa, vet/build, OpenSpec estricto, diff-check y coverage ≥85% con tests nuevos.

## Impact

Middleware, configuración de DB/servidor, servicios/DAOs de leaderboard/pagos/comparación/rosters, una migración SQL y tests. Sin impacto de contrato ni frontend.
