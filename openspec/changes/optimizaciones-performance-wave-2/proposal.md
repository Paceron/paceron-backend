# Proposal

## Why

La segunda auditoría de performance encontró round trips y scans evitables en caminos calientes: los DAOs no propagan el contexto de la request, el scope del dashboard hace 3–4 queries fijas, las rachas releen todo el histórico con filas completas, la autorización de asistencia hace 3 queries, el autocompletar hidrata `users` completo (incluido `password`) y `CountOpenSessions` repite joins pesados. Son mejoras internas, sin cambio de contrato ni de mecanismo de negocio.

## Objetivo

Reducir round trips, scans y presión del pool en dashboard, rachas, asistencia, búsqueda de usuarios y métricas, preservando exactamente payloads, autorización, errores, status, orden y timezone. Sumar tests de paridad y query-count.

## Alcance

- Propagar el contexto de la request en DAOs calientes, desacoplando antes los hooks async para que una request cancelada no corte gamificación/push.
- Resolver el scope del dashboard en 2 queries (grupos con flag `owned` + teams).
- Rachas: proyectar solo `date/group_id/session_instance_id` y acotar el scan inferior por el alta mínima del corredor.
- Autorización de asistencia: una query con `exists/is_owner/role`.
- `SearchActive`: proyección `UserContact` sin `password`; limpiar el camino muerto `UsersByIDs`.
- `CountOpenSessions` con `EXISTS` en lugar de materializar joins.
- Extender el script idempotente de índices con competencia por atleta, el join del dashboard (par sesión/ejercicio) y unseen por equipo; el índice de pagos por cuota (H7) se descartó por no evitar el `ORDER BY` global.

## What Changes

Se modifican DAOs, services y tests internos; se agrega un helper de contexto, un método de scope del dashboard, autorización batch de asistencia, proyección de búsqueda y un `EXISTS` para open sessions. El script `scripts/performance_indexes.sql` y su documentación se amplían. No se agregan endpoints, campos ni flags.

## No alcance

- No cambiar contrato HTTP/DTO/JSON, auth, status, orden visible, timezone ni mecanismos de negocio.
- No hacer mail/push asíncronos, coalescing de hooks, persistir `best` de rachas, cachés, ranking/paginación SQL ni truncar listados sin paginación.
- No cambiar el orden de `FindSeries` ni el schema de tablas.
- No ejecutar índices en producción; el script es manual e idempotente.

## Capabilities

None. `skip_specs: true`: son optimizaciones internas sin cambio de comportamiento observable.

## Métrica de éxito

- Suite completa con DB de test, `go vet`, `go build`, OpenSpec strict y `git diff --check` verdes.
- Coverage CI-equivalente ≥85%, sin bajar el umbral ni agregar exclusiones.
- Tests de paridad y query-count demuestran la reducción (scope 4→2, auth asistencia 3→1, rachas con proyección/cota, `SearchActive` sin `password`, open sessions con `EXISTS`).

## Impact

- Servicios/DAOs de dashboard, rachas/gamificación, asistencia, usuarios, pagos y métricas.
- Sin impacto para el frontend.
- Los índices quedan como script operativo documentado, no como migración automática.
