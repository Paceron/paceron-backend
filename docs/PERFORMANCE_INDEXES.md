# Índices de performance (trigram de búsqueda, pagos y joins calientes)

Changes `openspec/changes/optimizaciones-performance-audit/` (sección 4, design D7) y
`openspec/changes/optimizaciones-performance-wave-2/` (H10; H7 descartado, ver abajo).

Script: [`scripts/performance_indexes.sql`](../scripts/performance_indexes.sql). Es **manual e idempotente**: no lo ejecuta el arranque de la app, `AutoMigrate` ni CI. Se aplica una vez por base y se puede volver a correr sin error ni cambios.

## Qué crea

| Índice | Tabla / columnas | Para |
|---|---|---|
| `idx_users_name_trgm` | `users` GIN `(name gin_trgm_ops)` | `userDao.SearchActive` (`name ILIKE '%…%'`) |
| `idx_users_surname_trgm` | `users` GIN `(surname gin_trgm_ops)` | idem, apellido |
| `idx_users_email_trgm` | `users` GIN `(email gin_trgm_ops)` | idem, email |
| `idx_teams_name_trgm` | `teams` GIN `(name gin_trgm_ops)` | `teamDao.SearchPublic` (`teams.name ILIKE '%…%'`) |
| `idx_payments_seller_concept_created_at_id` | `payments` btree `(seller_user_id, concept, created_at DESC, id DESC)` | historial de cobros por vendedor, ordenado por fecha |
| `idx_runner_session_competition_athlete` | `runner_session` btree `(competition_id, athlete_user_id)` `WHERE competition_id IS NOT NULL` | `ExistsAttemptByCompetitionAndAthlete` y `CountAttemptsByCompetitionAndAthlete` |
| `idx_session_exercise_instances_session_exercise` | `session_exercise_instances` btree `(session_instance_id, exercise_instance_id)` | `ExerciseBelongsToSessionInstance` y join del dashboard por el par |
| `idx_gamification_unseen_user_section_team` | `gamification_unseen` btree `(user_id, section, team_id)` `WHERE team_id IS NOT NULL` | `HasUnseenTeam` (banner de competencias por equipo) |

La extensión `pg_trgm` es un requisito de los índices GIN (`gin_trgm_ops`), no al revés.

## Orden de aplicación

1. `CREATE EXTENSION IF NOT EXISTS pg_trgm;` — **primero**, porque define `gin_trgm_ops`.
2. `CREATE INDEX IF NOT EXISTS …` — después, con los nombres de arriba.

El script ya respeta ese orden; no reordenar sentencias al copiarlo.

## Cómo aplicarlo

```bash
# Cualquier base accesible por connection string (testing, local, Supabase).
psql "$DATABASE_URL" -v ON_ERROR_STOP=1 -f scripts/performance_indexes.sql
```

Contra el Postgres local del compose:

```bash
docker compose exec db psql -U postgres -d paceron_local -v ON_ERROR_STOP=1 \
  < scripts/performance_indexes.sql
```

Consideraciones operativas:

- **No se ejecuta automáticamente en producción.** `CREATE EXTENSION` puede requerir privilegios que el rol de la app no tiene; por eso el script es un paso operativo, no parte del arranque. En Supabase la extensión probablemente ya esté habilitada: en ese caso la sentencia es un no-op. Si no lo está, habilitarla desde el dashboard o con un rol con permisos antes de correr los índices.
- `CREATE INDEX` (sin `CONCURRENTLY`) toma un lock `SHARE` que bloquea escrituras sobre la tabla mientras construye. En tablas grandes conviene correrlo en una ventana de baja actividad. Si hace falta cero bloqueo, ejecutar cada `CREATE INDEX` a mano cambiándolo a `CREATE INDEX CONCURRENTLY IF NOT EXISTS` (fuera de transacción); el script en bloque no lo usa para poder correr con `psql -f` y dentro de una transacción de test.
- La idempotencia es por `IF NOT EXISTS`: correrlo dos veces no falla y no recrea nada.

## Verificación

```sql
-- Extensión e índices presentes.
SELECT extname FROM pg_extension WHERE extname = 'pg_trgm';

SELECT indexname, indexdef FROM pg_indexes
WHERE indexname IN (
  'idx_users_name_trgm', 'idx_users_surname_trgm', 'idx_users_email_trgm',
  'idx_teams_name_trgm', 'idx_payments_seller_concept_created_at_id',
  'idx_runner_session_competition_athlete',
  'idx_session_exercise_instances_session_exercise', 'idx_gamification_unseen_user_section_team'
);

-- Plan indexado (forzado para tablas chicas).
SET enable_seqscan = off;
EXPLAIN (COSTS OFF)
SELECT id FROM users
WHERE status = 'active'
  AND (name ILIKE '%ana%' OR surname ILIKE '%ana%' OR email ILIKE '%ana%');

EXPLAIN (COSTS OFF)
SELECT id FROM payments
WHERE seller_user_id = 1 AND concept = 'team_subscription'
ORDER BY created_at DESC, id DESC LIMIT 21;

-- Intento de competencia del atleta (y el count del listado).
EXPLAIN (COSTS OFF)
SELECT COUNT(*) FROM runner_session WHERE competition_id = 1 AND athlete_user_id = 2;

EXPLAIN (COSTS OFF)
SELECT COUNT(*) FROM session_exercise_instances
WHERE session_instance_id = 1 AND exercise_instance_id = 2;

EXPLAIN (COSTS OFF)
SELECT COUNT(*) FROM gamification_unseen
WHERE user_id = 1 AND section = 'competitions' AND team_id = 2;
```

El test `TestDaos_PerformanceIndexesScript` (`cmd/api/daos/performance_indexes_test.go`) aplica el script dos veces contra la base de test, valida `pg_extension`/`pg_indexes` y hace los `EXPLAIN` con `enable_seqscan=off`:

```bash
TEST_DB_HOST=localhost TEST_DB_PORT=5433 TEST_DB_USER=postgres \
TEST_DB_PASSWORD=postgres TEST_DB_NAME=paceron_test \
go test ./cmd/api/daos -run TestDaos_PerformanceIndexesScript -count=1
```

## Rollback

```sql
DROP INDEX IF EXISTS idx_gamification_unseen_user_section_team;
DROP INDEX IF EXISTS idx_session_exercise_instances_session_exercise;
DROP INDEX IF EXISTS idx_runner_session_competition_athlete;
DROP INDEX IF EXISTS idx_payments_seller_concept_created_at_id;
DROP INDEX IF EXISTS idx_teams_name_trgm;
DROP INDEX IF EXISTS idx_users_email_trgm;
DROP INDEX IF EXISTS idx_users_surname_trgm;
DROP INDEX IF EXISTS idx_users_name_trgm;
```

Bajar los índices no cambia ninguna respuesta ni rompe la app: solo se pierde la mejora de plan. La extensión **solo** se dropea si nada más la usa. `pg_trgm` es una extensión, no un tipo/relación: no existe `'pg_trgm'::regclass`; su OID se busca en `pg_extension`.

```sql
-- OID de la extensión.
SELECT oid FROM pg_extension WHERE extname = 'pg_trgm';

-- Miembros de la extensión (funciones, operadores, opclasses, tipo gtrgm).
-- Se van con ella: NO son un motivo para no dropearla.
SELECT pg_describe_object(classid, objid, 0) AS miembro
FROM pg_depend
WHERE refclassid = 'pg_extension'::regclass
  AND refobjid = (SELECT oid FROM pg_extension WHERE extname = 'pg_trgm');

-- Objetos externos que usan las clases de operadores de pg_trgm. Si después
-- de bajar los índices de arriba esta consulta vuelve vacía, no queda ningún
-- índice trigram dependiente.
SELECT DISTINCT i.indexrelid::regclass AS indice, i.indrelid::regclass AS tabla
FROM pg_index i
CROSS JOIN LATERAL generate_subscripts(i.indclass, 1) AS s
JOIN pg_opclass c ON c.oid = i.indclass[s]
WHERE c.opcname IN ('gin_trgm_ops', 'gist_trgm_ops');
```

El chequeo autoritativo es el `DROP` **sin** `CASCADE` (comportamiento `RESTRICT` por defecto): si algo más depende de `pg_trgm` falla y lista los objetos, sin borrarlos. Con los índices de arriba ya bajados:

```sql
-- Falla y nombra dependientes si todavía hay alguno (defaults, vistas, etc.).
-- Solo usar CASCADE después de revisar ese listado.
DROP EXTENSION IF EXISTS pg_trgm;
```

## Relación con los índices existentes

Ninguno de estos índices **reemplaza** a los que ya crea GORM/`AutoMigrate`; todos los complementan y se eliminan aparte:

- **Pagos.** `idx_payments_seller_concept_created_at_id` sirve al patrón `seller_user_id + concept + ORDER BY created_at DESC, id DESC`. Los simples `idx_payments_seller_user_id` e `idx_payments_installment_id` siguen cubriendo búsquedas por una sola columna y FKs. Si alguno queda redundante por un índice futuro, sacarlo es una decisión aparte con su propio `DROP INDEX`.
- **`runner_session`.** `idx_runner_session_competition_athlete` complementa a `idx_runner_session_competition` (parcial, sólo `competition_id`) e `idx_runner_session_athlete`; el compuesto sirve a igualdad por competencia **y** atleta. No reemplaza al único `uq_runner_session_session_athlete`.
- **`session_exercise_instances`.** El par `(session_instance_id, exercise_instance_id)` complementa los dos índices simples que emite el tag `index` de cada columna, que siguen sirviendo a búsquedas por una sola.
- **`gamification_unseen`.** El compuesto `(user_id, section, team_id)` complementa a `idx_gamification_unseen_user_section` (sin `team_id`). El parcial excluye `team_id IS NULL`, que son las secciones sin equipo (streaks/logros) y la query no las consulta.

**H7 descartado.** `paymentHistoryDao.ListHistory` filtra por `i.user_id` y ordena globalmente por `p.created_at, p.id`, sin fijar un único `installment_id`: un índice con prefijo `installment_id` no evita el `Sort` global y su prefijo duplicaría a `idx_payments_installment_id`. Queda sin índice nuevo; si el costo aparece, la solución es un índice que cubra el join+orden de otra forma (p. ej. resolver el orden sobre `installments.user_id`), no un compuesto por cuota.
