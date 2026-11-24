-- Migración de "múltiples asignaciones por día" (change
-- asignaciones-multiples-por-dia): levanta la restricción de una sola
-- asignación por (group_id, date) en el calendario de grupo y la de un solo
-- PlanDay por sequence_no en el catálogo de planes.
--
-- CONTRATO IMPORTANTE: igual que migrate_attendance_source_provenance.sql,
-- esta migración es MANUAL y OBLIGATORIA, y va ANTES de arrancar el binario
-- nuevo. `AutoMigrate` NO renombra columnas ni tablas, y NO borra filas —
-- si se arranca el binario nuevo sin correr esto primero, GORM crea
-- `time_from`/`time_to`/`location` vacías en `group_calendar_days` (deja los
-- datos reales en las columnas `presencial_*` viejas, sin ningún error) y
-- deja `group_assignments`/`plan_activities` como tablas nuevas y vacías en
-- paralelo a las viejas.
--
-- Orden exacto, y por qué no se puede alterar:
--   1. DELETE de las filas kind='rest' — un valor que se elimina del enum en
--      el paso 4 de la Tarea 4 (fuera de este script). Una fila 'rest' no
--      tiene contenido propio (sin sesión, sin nombre, sin horario): no se
--      pierde nada al borrarla. Tiene que ir ANTES del rename de tabla para
--      poder referenciar los nombres de tabla tal cual existen hoy (da lo
--      mismo en este caso puntual, pero mantiene el mismo orden que el resto
--      de los pasos, que sí dependen de ir antes del rename).
--   2. RENAME COLUMN de los tres campos de horario — SOLO renombre, nunca
--      ALTER COLUMN ... TYPE. presencial_time_from/presencial_time_to/
--      presencial_location NO son columnas `time`/`date` de Postgres: son
--      `timestamptz` (horarios sueltos persistidos con fecha centinela
--      0000-01-01 en UTC, ver el comentario de dbs.GroupAssignment). Un
--      ALTER COLUMN ... TYPE time truncaría el componente de fecha y
--      destruiría ese centinela — pérdida de datos silenciosa. Tiene que ir
--      ANTES del RENAME TABLE del paso 3: una columna se renombra con el
--      nombre de tabla vigente en ese momento.
--   3. RENAME TABLE de group_calendar_days→group_assignments y
--      plan_days→plan_activities.
--   4. DROP del índice único (group_id, date) — a partir de acá un grupo
--      puede tener N filas en la misma fecha. plan_days nunca tuvo un
--      UNIQUE(plan_id, sequence_no) a nivel de base (verificado: el modelo
--      dbs.PlanDay no declaraba ningún uniqueIndex), así que no hay nada
--      que bajar ahí.
--   5. kind: verificado con `\d group_calendar_days` contra una base real
--      (AutoMigrate la crea, columna `kind text NOT NULL`, sin tipo enum de
--      Postgres) — la validación de valores vive en Go
--      (constants.IsValidGroupCalendarDayKind), no en un CHECK ni un ENUM de
--      Postgres. El DELETE del paso 1 alcanza: no hay ningún ALTER TYPE que
--      escribir acá.
--
-- Lo que este script NO hace (a propósito, queda para AutoMigrate o para
-- Tareas posteriores):
--   - Agregar la columna `position` (bigint, default 1) a
--     group_assignments/plan_activities, ni `day_count` a training_plans:
--     son aditivos, AutoMigrate los crea solos al arrancar el binario nuevo
--     con los structs ya renombrados. (GORM mapea el Go `int` del struct a
--     `bigint`, no a `smallint`.)
--   - El backfill de `position`/`day_count` — va en
--     scripts/backfill_multi_assignment.sql, un paso aparte que corre
--     DESPUÉS de que AutoMigrate agregó esas columnas (si se corriera acá,
--     la columna todavía no existiría).
--   - Sacar 'rest' del enum de valores válidos en Go — eso es código
--     (cmd/api/domains/constants/), no esquema; lo hace la Tarea 4.
--
-- Idempotencia: los pasos 2 y 3 (RENAME) fallan con error si ya se
-- aplicaron ("column does not exist" / "relation ... does not exist") en
-- vez de ser no-ops silenciosos — igual que el resto de RENAME de Postgres,
-- no hay forma nativa de un "RENAME ... IF EXISTS" ni para columna ni para
-- tabla. Por eso van envueltos en bloques DO que chequean el catálogo antes
-- de intentar el rename, así el archivo se puede correr más de una vez sin
-- rotura. El paso 4 (DROP INDEX IF EXISTS) ya es idempotente de por sí.
-- El paso 1 (DELETE) también necesita su propio guard: sobre una base YA
-- migrada, `DELETE FROM group_calendar_days` falla con 42P10/42P01
-- (relation does not exist) porque esa tabla ya no existe — invisible bajo
-- un `psql -f` default (sigue con el resto del archivo, el error solo se ve
-- en el output), pero aborta el archivo entero bajo `-v ON_ERROR_STOP=1`,
-- justamente el modo que este header dice soportar. Mismo guard de
-- `pg_tables` que ya usan los RENAME TABLE del paso 3.
--
-- Cuándo: una vez por base, antes de deployar el binario que usa los nombres
-- nuevos (group_assignments/plan_activities/time_from/time_to/location).

-- ---------------------------------------------------------------------------
-- 1. Borrar las filas kind='rest'. Sin esto, cualquier backfill posterior
--    cuenta filas 'rest' como asignaciones reales (ej. day_count por
--    max(sequence_no) incluiría días que van a desaparecer del enum).
-- ---------------------------------------------------------------------------
DO $$
BEGIN
  IF EXISTS (SELECT 1 FROM pg_tables WHERE tablename = 'group_calendar_days') THEN
    DELETE FROM group_calendar_days WHERE kind = 'rest';
  END IF;
END $$;

DO $$
BEGIN
  IF EXISTS (SELECT 1 FROM pg_tables WHERE tablename = 'plan_days') THEN
    DELETE FROM plan_days WHERE kind = 'rest';
  END IF;
END $$;

-- ---------------------------------------------------------------------------
-- 2. Renombrar presencial_time_from/presencial_time_to/presencial_location
--    a time_from/time_to/location en group_calendar_days. SOLO RENAME COLUMN
--    — el tipo sigue siendo timestamptz/jsonb, ver el comentario de arriba.
--    Los default_time_from/default_time_to/default_location de plan_days
--    NO se tocan: ese prefijo no miente, siguen siendo los valores que el
--    stamp copia por defecto (design.md §7.5).
-- ---------------------------------------------------------------------------
DO $$
BEGIN
  IF EXISTS (
    SELECT 1 FROM information_schema.columns
    WHERE table_name = 'group_calendar_days' AND column_name = 'presencial_time_from'
  ) THEN
    ALTER TABLE group_calendar_days RENAME COLUMN presencial_time_from TO time_from;
  END IF;
END $$;

DO $$
BEGIN
  IF EXISTS (
    SELECT 1 FROM information_schema.columns
    WHERE table_name = 'group_calendar_days' AND column_name = 'presencial_time_to'
  ) THEN
    ALTER TABLE group_calendar_days RENAME COLUMN presencial_time_to TO time_to;
  END IF;
END $$;

DO $$
BEGIN
  IF EXISTS (
    SELECT 1 FROM information_schema.columns
    WHERE table_name = 'group_calendar_days' AND column_name = 'presencial_location'
  ) THEN
    ALTER TABLE group_calendar_days RENAME COLUMN presencial_location TO location;
  END IF;
END $$;

-- ---------------------------------------------------------------------------
-- 3. Renombrar las tablas. group_calendar_days→group_assignments afirma que
--    la invariante de uno-por-día ya no existe (ver design.md §7.1); el
--    nombre viejo mentiría. plan_days→plan_activities, porque sequence_no
--    deja de ser único por plan (N actividades por slot, §7.5).
-- ---------------------------------------------------------------------------
DO $$
BEGIN
  IF EXISTS (SELECT 1 FROM pg_tables WHERE tablename = 'group_calendar_days') THEN
    ALTER TABLE group_calendar_days RENAME TO group_assignments;
  END IF;
END $$;

DO $$
BEGIN
  IF EXISTS (SELECT 1 FROM pg_tables WHERE tablename = 'plan_days') THEN
    ALTER TABLE plan_days RENAME TO plan_activities;
  END IF;
END $$;

-- ---------------------------------------------------------------------------
-- 4. Bajar el UNIQUE(group_id, date). A partir de acá un grupo puede tener
--    N filas en la misma fecha; el GORM del struct nuevo (dbs.GroupAssignment)
--    ya no declara ningún uniqueIndex ahí, solo un index no único
--    (idx_group_assignments_group_date, lo crea AutoMigrate al arrancar con
--    el struct nuevo). plan_activities nunca tuvo un UNIQUE(plan_id,
--    sequence_no) a nivel de Postgres (confirmado: dbs.PlanDay no declaraba
--    ningún uniqueIndex), así que no hay índice que bajar ahí.
--
--    Además, dos índices quedan STALE (no redundantes-por-nombre-viejo-
--    deliberado como idx_group_calendar_days_source_plan_id, que postgres.go
--    sigue creando con ese nombre literal a propósito): AutoMigrate no
--    renombra el índice auto-generado por un tag `index` sin nombre cuando
--    renombra la tabla, así que al arrancar el binario nuevo quedan DOS
--    btrees idénticos por columna — idx_group_calendar_days_session_instance_id
--    (del tag `index` en SessionInstanceID) convive con
--    idx_group_assignments_session_instance_id, e idx_plan_days_plan_id (del
--    tag `index` en PlanID) convive con idx_plan_activities_plan_id.
--    group_assignments es write-hot (stamp/bulk de N filas por request), así
--    que mantener el duplicado es mantenimiento de índice doble sin ningún
--    beneficio de lectura. Van después del RENAME TABLE del paso 3 porque
--    recién ahí existen con el nombre viejo sobre la tabla nueva.
-- ---------------------------------------------------------------------------
DROP INDEX IF EXISTS idx_group_calendar_day_group_date;
DROP INDEX IF EXISTS idx_group_calendar_days_session_instance_id;
DROP INDEX IF EXISTS idx_plan_days_plan_id;

-- ---------------------------------------------------------------------------
-- 5. kind: confirmado `text`, no un tipo enum de Postgres (`\d
--    group_calendar_days` contra una base levantada con AutoMigrate — ver
--    el comentario de arriba). La validación de valores es 100% Go
--    (constants.IsValidGroupCalendarDayKind), así que no hace falta ningún
--    ALTER TYPE acá: el DELETE del paso 1 ya alcanza para sacar 'rest' de
--    los datos. Sacarlo de la lista de valores válidos es cambio de código
--    (Tarea 4), no de esquema.
-- ---------------------------------------------------------------------------

-- ---------------------------------------------------------------------------
-- 6. Red de seguridad (Tarea 9): repite el DELETE del paso 1, pero contra
--    los nombres de tabla DE DESPUÉS del rename (group_assignments/
--    plan_activities). Entre la Tarea 1 (que corrió el DELETE original
--    contra group_calendar_days/plan_days) y la Tarea 9 (que saca 'rest' del
--    enum de Go), el valor seguía siendo aceptado por
--    IsValidGroupCalendarDayKind/IsValidPlanDayKind — cualquier escritura
--    intermedia (un test, un seed corrido a mano) pudo haber sembrado una
--    fila 'rest' de nuevo. El DELETE es idempotente (no-op sobre una base
--    ya limpia), así que repetirlo acá no tiene costo. Va DESPUÉS del
--    rename (paso 3) a propósito — es la red de seguridad para una base que
--    YA corrió este script una vez y ya tiene los nombres nuevos; sobre una
--    base que corre el script por primera vez, el paso 1 ya la deja en 0 y
--    este paso es un no-op.
-- ---------------------------------------------------------------------------
DO $$
BEGIN
  IF EXISTS (SELECT 1 FROM pg_tables WHERE tablename = 'group_assignments') THEN
    DELETE FROM group_assignments WHERE kind = 'rest';
  END IF;
END $$;

DO $$
BEGIN
  IF EXISTS (SELECT 1 FROM pg_tables WHERE tablename = 'plan_activities') THEN
    DELETE FROM plan_activities WHERE kind = 'rest';
  END IF;
END $$;

-- ---------------------------------------------------------------------------
-- Verificación: correr después de este script y ANTES de levantar el
-- binario nuevo. Todo en 0 menos la última fila.
--
-- Siguiente paso, en orden: 1) levantar el binario nuevo una vez (AutoMigrate
-- agrega `position`/`day_count`), 2) correr
-- scripts/backfill_multi_assignment.sql.
-- ---------------------------------------------------------------------------
SELECT
  (SELECT count(*) FROM group_assignments WHERE kind = 'rest')               AS rest_en_group_assignments, -- 0
  (SELECT count(*) FROM plan_activities WHERE kind = 'rest')                 AS rest_en_plan_activities,   -- 0
  (SELECT count(*) FROM information_schema.tables
     WHERE table_name = 'group_calendar_days')                              AS tabla_vieja_calendario,    -- 0
  (SELECT count(*) FROM information_schema.tables
     WHERE table_name = 'plan_days')                                        AS tabla_vieja_planes,        -- 0
  (SELECT count(*) FROM information_schema.columns
     WHERE table_name = 'group_assignments' AND column_name = 'time_from')  AS time_from_existe;          -- 1
