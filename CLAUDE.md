# Paceron Backend — Guía de trabajo

> **Nota (2026-09-19):** el desarrollo de este repo se mudó a OpenCode — ver [`AGENTS.md`](AGENTS.md) (mismo contenido, adaptado). Claude Code queda reservado para `paceron-frontend`. Si una sesión de Claude Code resume trabajo acá, tratarla como secundaria/ocasional — revisar `git log` antes de asumir el estado descripto en este archivo sigue vigente.
>
> **Excepción puntual (2026-11-21):** el change `openspec/changes/asignaciones-multiples-por-dia/` se escribió e implementó desde Claude Code, por indicación explícita del usuario. Es la contraparte de un cambio de modelo (múltiples asignaciones por día de calendario/plan) diseñado en `paceron-frontend`, y la coherencia entre las dos puntas era el requisito — partirlo en dos conversaciones/agentes lo ponía en riesgo. No cambia el default de arriba: el próximo cambio de backend que no dependa de coordinación con el frontend sigue yendo por OpenCode.

Convenciones de workflow, git y decisiones para trabajar en este repo — humanos y agentes de IA por igual. **Si tomás una decisión relevante para el equipo (workflow, arquitectura, configuración de proyecto), reflejala acá** para que aplique a todos, no solo a la sesión donde se decidió.

Esto incluye, sin limitarse a: cambios de contexto relevantes en backend o frontend (ej. el frontend depende de un modelo de roles que hoy no existe acá), incorporar una tecnología/librería nueva de peso, o configuración a nivel proyecto que afecte a todo el equipo. Si en el momento no amerita su propia sección, al menos dejar una línea en "Quirks conocidos" — mejor una nota corta que nada.

## Stack

Go 1.26 + Gin (HTTP) + GORM (ORM sobre PostgreSQL/Supabase) + JWT (`golang-jwt/jwt`) + Swagger (`swaggo/swag`). Arquitectura en capas: Controllers → Delegates → Services → DAOs/RestClients → Infrastructure (ver diagrama completo en [`README.md`](README.md)). Frontend separado (Expo/React Native, otro repo), ver sección Frontend.

Documentación técnica detallada ya existe en [`.agentics/`](.agentics/) (en inglés) y en `cmd/api/docs/documentationdetail/` (en español) — este archivo **no la duplica**, es la capa de convenciones de trabajo/git sobre esa base:

- [`docs/STATE_MACHINES.md`](docs/STATE_MACHINES.md) — referencia única de estados, transiciones, disparadores e invariantes por entidad (suscripciones, cuotas, usuarios, equipos, invitaciones, etc.). La fuente de verdad del valor de los estados son `cmd/api/domains/constants/`; este doc es la lectura navegable.
- [`docs/CATALOGO_Y_CALENDARIO.md`](docs/CATALOGO_Y_CALENDARIO.md) — modelo de datos, guards, endpoints y reglas del catálogo (`Exercise`/`Session`/`TrainingPlan`) y del calendario de grupos (`GroupCalendarDay`), incluyendo el mecanismo de instanciación al asignar contenido (§8). Actualizado al modelo de `asignacion-por-instanciacion` (implementado, ver `openspec/changes/asignacion-por-instanciacion/`).
- [`docs/DEUDA_TECNICA_Y_PENDIENTES.md`](docs/DEUDA_TECNICA_Y_PENDIENTES.md) — bugs conocidos, datos desactualizados en testing, features deferidas con diseño ya charlado. Este repo ahora se desarrolla desde OpenCode ([`AGENTS.md`](AGENTS.md)) — este doc es el conocimiento que antes solo vivía en memoria de sesiones de Claude Code, para que no se pierda.
- [`.agentics/CONVENTIONS.md`](.agentics/CONVENTIONS.md) — convenciones de código, capas, qué no está permitido (ej. service-to-service imports, DAO directo desde controller).
- [`.agentics/STRUCTURE.md`](.agentics/STRUCTURE.md) — estructura de carpetas.
- [`.agentics/WORKFLOW.md`](.agentics/WORKFLOW.md) — cómo correr, testear, buildear, regenerar swagger, agregar una feature paso a paso.
- [`.agentics/GLOSSARY.md`](.agentics/GLOSSARY.md) — glosario de términos del dominio.
- [`openspec/`](openspec/) — spec-driven development ya configurado en el repo (usar este esquema, no inventar uno nuevo tipo `docs/superpowers/`).

## Workflow de branches y PRs

- **Rama base:** `develop`. Producción es `master`, se llega ahí vía release (`release/<version>` → PR manual a `master`).
- **Nomenclatura de rama:** `feature/<kebab-case>`, `fix/<kebab-case>`, `chore/<kebab-case>` — siempre creada desde `develop` actualizado. Un cambio = una rama = un tema. No mezclar en la misma rama cosas sin relación (ej. no meter un fix de CORS en la misma rama que un setup de CI).
- **Ciclo de PR:** al hacer push de una rama `feature/*`, `fix/*` o `chore/*`, un workflow de GitHub Actions (`auto-pr.yml`) crea automáticamente una PR en draft hacia `develop` con título/descripción placeholder. Se actualiza título y descripción (ver formato abajo), se marca como lista (`gh pr ready`), se espera CI verde (`ci.yml`), y se mergea. Después: `git checkout develop && git pull && git branch -d <rama> && git remote prune origin`.
- **Quién corre los comandos git:** a elección de cada dev. El agente de IA puede ejecutarlos directamente, o armar el bloque de comandos para que el desarrollador lo corra él mismo. Ninguna de las dos es "la forma correcta" — se acuerda con quien esté trabajando.
- Hoy en la práctica solo se usa `feature/*` → `develop`. El modelo completo (`release/*`, `hotfix/*`, `backport/*`) está soportado por los workflows pero todavía no se usó — si empieza a usarse, documentar acá lo que se aprenda del flujo real.

### Mensajes de commit

Formato [Conventional Commits](https://www.conventionalcommits.org/): `tipo(alcance): resumen corto en imperativo`. Tipos usados: `feat`, `fix`, `docs`, `refactor`, `chore`.

Preferir simple: **el subject alcanza en la mayoría de los casos.** Agregar cuerpo (1-2 oraciones) solo cuando el "por qué" no sea obvio desde el diff — no narrar el "qué" (el diff ya lo muestra).

```
# Bien — subject solo, cambio mecánico y autoexplicativo
feat(cors): sumar dominios de Vercel a origenes permitidos

# Bien — cuerpo corto, explica un "por qué" no obvio
fix(auth): invalidar refresh token en logout, no solo el access token

El refresh token sobrevivía al logout y permitía reautenticar sin login.

# Evitar — cuerpo largo narrando el "qué", eso ya está en el diff
feat(user): nuevo endpoint de actualización de estado

Agrega PATCH /users/:id/status que permite cambiar el estado del
usuario entre active/inactive/pause/blocked/suspended...
[3 párrafos más]
```

### Formato de PR

**Título:** mismo estilo que el commit principal — `tipo(alcance): resumen corto`.

**Descripción — corta y concreta:**

```markdown
## Qué cambió
- Bullet corto por cambio, no párrafos.
- Otro bullet.

Spec: `openspec/changes/<nombre>/` ← SOLO si esta rama usó una spec de OpenSpec

## Cómo probarlo
Pasos mínimos para confirmar que funciona.

`go test ./...` → todo verde.
```

## Cuándo usar OpenSpec

El repo ya tiene `openspec/` configurado para spec-driven development (ver [`SETUP.md`](SETUP.md) sección OpenSpec). Regla práctica:

| Tamaño del cambio | Spec de OpenSpec |
|---|---|
| Retoque/corrección chica (1-3 archivos, sin decisión de arquitectura) | No — alcanza con charlarlo y aprobar en el chat |
| Feature nueva, endpoint nuevo, cambio de modelo/schema | Sí |
| Cambio grande o que afecta varias capas con decisiones no triviales | Sí |

Sea cual sea el tamaño: **siempre crear la rama dedicada antes de tocar código**, incluso si se saltea la spec — no quedan commits sueltos en `develop`.

## Testing

`go test ./...` corre sobre archivos `*_test.go` co-ubicados con el código que testean (convención `testify`). La mayoría de las capas (`services`/`controllers`/`delegates`) siguen usando mocks. `daos` es la excepción: desde que hay Postgres real disponible en CI (ver debajo), sus tests corren contra una base real vía `testutils.SetupTestDB(t)` — se skipean solos si no hay `TEST_DB_HOST` seteada, así que `go test ./...` sigue funcionando sin Docker en cualquier máquina. Detalle completo, cómo correrlos localmente contra Postgres, y por qué se descartó sqlmock/SQLite: [`docs/TESTING.md`](docs/TESTING.md). Antes de mergear, la suite completa debe estar en verde (`ci.yml` la corre automáticamente en cada push/PR, con el service de Postgres levantado).

### Coverage

`make coverage` corre la suite con `-coverprofile` y muestra el resumen por paquete (`go tool cover -func`) — sin DB, `daos` skipea y el número es parcial. `make coverage-with-db` (requiere `make test-db-up` antes) corre lo mismo con Postgres real, mismo comando que usa CI. `make coverage-html`/`coverage-html` con DB generan `ci/test_coverage/coverage.html` navegable.

El comando usa `-coverpkg=./...` (no solo `-coverprofile` sobre los paquetes testeados) para que el % refleje código ejercitado indirectamente por otros tests (ej. `customlogger`/`httpclient` se llaman desde controllers/services aunque no tengan su propio `_test.go`) — sin esto, el total queda inflado porque ignora por completo cualquier paquete sin tests propios, ocultando deuda real.

`ci.yml` mide coverage en cada push/PR y además escribe un resumen (`go tool cover -func`) al Job Summary del run — visible directo en la pestaña de checks de GitHub, sin abrir logs. El gate lo hace la action `vladopajic/go-test-coverage`, configurada en `.testcoverage.yml` — **`threshold.total: 85`, bloquea el merge si el coverage cae por debajo.** Alcanzado agregando Postgres real en CI para testear `daos` (antes ~4%, ahora >85% ese paquete; total del proyecto ~85%). No bajar el número real del proyecto para pasar el gate — si baja, agregar tests, no ajustar el umbral hacia abajo.

**Qué cuenta y qué no:** `.testcoverage.yml` tiene una sección `exclude.paths` para paquetes sin lógica real (structs/DTOs puros como `domains/{dbs,user,auth,apierror,exampleweather}`, constantes, swagger autogenerado en `cmd/api/docs`, helpers de test en `testutils`, el `main.go` de arranque) — se sacan del cálculo porque no tiene sentido exigirles tests. **Un paquete con lógica real y 0% de cobertura nunca entra ahí** — paquetes como `infrastructure/httpclient` (donde no se ejercita indirectamente), `restclients/exampleweatherclient`, `delegates` o `metrics` cuentan en el total tal cual están, a propósito, para que la deuda sea visible y no quede maquillada.

## CORS

`CORSMiddleware()` en [`cmd/api/app/middleware.go`](cmd/api/app/middleware.go) lee `CORS_ALLOWED_ORIGINS` (env var, orígenes separados por coma). Si no está seteada, cae a una lista default hardcodeada en el código (hoy incluye localhost de desarrollo + los dominios de Vercel del frontend). En producción (Render, ver [`render.yaml`](render.yaml)) se configura explícitamente vía esa env var — al agregar un nuevo dominio de frontend, actualizar **ambos** lugares (el fallback en código y `render.yaml`) para que quede documentado en el repo, no solo en el dashboard de Render.

## Callback de OAuth de Mercado Pago (mp-connect)

`GET /api/v1/mercadopago/connect/callback` es una **navegación del navegador**, no una
llamada de API: Mercado Pago redirige ahí al entrenador al terminar de autorizar. Por eso
responde **302 hacia el frontend** (`?status=success`, o `?status=error&reason=<slug>`) en vez
de JSON — antes devolvía JSON y el usuario quedaba varado mirando `{"success":true}` sin forma
de volver a la app.

- **El destino viaja adentro del `state`** (`"<userID>-<timestampNanos>-<target>"`, con
  `target ∈ {web, app}`), porque `MP_OAUTH_REDIRECT_URI` es fijo y tiene que coincidir exacto
  con lo registrado en el panel de MP. El frontend elige el target con
  `GET /api/v1/mercadopago/connect?platform=web|app`. Todo el formato vive en
  [`cmd/api/domains/mpconnect/state.go`](cmd/api/domains/mpconnect/state.go) — no reimplementarlo
  con `fmt.Sprintf`/`Sscanf` en otro lado.
- **`MP_OAUTH_WEB_RETURN_URL` y `MP_OAUTH_APP_RETURN_URL`** son el destino de cada target. Mismo
  criterio que CORS: hay que mantenerlas sincronizadas en `.env.example` y en **los dos services**
  de [`render.yaml`](render.yaml), no solo en el dashboard de Render. La web apunta al origen de
  Vercel del entorno; la app a un deep link (`paceron://` en producción, `paceron-dev://` en la
  variante de desarrollo — los schemes los define `app.config.js` del frontend).
- **Estas dos URLs no se registran en Mercado Pago.** MP siempre redirige al backend; el salto al
  frontend es un segundo hop interno que MP nunca ve.
- Si quedan vacías, el callback responde el JSON de antes — degradación deliberada, para que un
  entorno mal configurado no redirija a `""`.
- Los `reason` son slugs ASCII estables (`invalid_state`, `expired_state`, `exchange_failed`, …),
  no el texto del error: esa URL termina en el historial del navegador y en los logs de acceso de
  Vercel, y el mensaje crudo puede arrastrar la respuesta de MP.

**Riesgo conocido, decidido no arreglar por ahora:** el `state` no está firmado, no se persiste y
no es single-use — solo tiene expiry de 10 min. Como el callback es público, alguien puede
autorizar su propia cuenta de MP y reenviar su `code` con un `state` forjado con el `user_id` de
otro (son secuenciales), quedándose con los cobros de ese entrenador. Está documentado en
[`openspec/changes/redirect-callback-mp-connect-al-frontend/design.md`](openspec/changes/redirect-callback-mp-connect-al-frontend/design.md).
**Revisar antes de cualquier uso con dinero real.**

## Stages de Supabase (testing / production)

Dos proyectos de Supabase separados — `master` en Render pega a producción, `develop`/local/todo lo demás pega a testing **por default**. Producción exige un flag explícito (`--stage=production`) al arrancar el binario; sin él, siempre es testing, a propósito (falla seguro). Detalle completo, variables de entorno, y checklist de Render: [`docs/ENVIRONMENTS.md`](docs/ENVIRONMENTS.md). No confundir con `ENVIRONMENT` (esa gobierna cómo se carga la config local/test/prod, no a qué proyecto de Supabase apunta — son ejes independientes).

## Entorno local con Docker Compose

Tercer ambiente, 100% local, que se activa solo con `--stage=local`: Postgres + storage S3-compatible por `docker compose up -d`, con la base clonada de Supabase via `pg_dump`/`pg_restore`. Es opt-in: sin el flag, todo resuelve a testing cloud exactamente como antes (ni `render.yaml` ni `ci.yml` cambian). Si vienen `--stage=local` y `--stage=production`, gana `local`.

```bash
make local-up
make local-restore
go run ./cmd/api --stage=local
```

Cosas que hay que saber antes de tocarlo:

- Las variables del stage local salen de `.env.local` (gitignored), que el compose lee con `--env-file` y el backend carga solo bajo `--stage=local` con `godotenv.Overload` y no `Load`: si fuera `Load`, las vars de Supabase del `.env` compartido ganarian y el stage local seria inerte.
- `S3_PUBLIC_BASE_URL` es obligatoria en local. Sin ella las URLs de avatar e icono se derivan con la forma de Supabase y dan 404. `S3_FORCE_PATH_STYLE` (default `true`) y `S3_PUBLIC_BASE_URL` se leen igual en los tres ambientes: no son especificas de un stage.
- El storage local es RustFS (`rustfs/rustfs:latest`), no MinIO: las imagenes oficiales de MinIO ya no se pueden pulls (404 en Docker Hub). RustFS lee `RUSTFS_ACCESS_KEY` y `RUSTFS_SECRET_KEY`, no `RUSTFS_ROOT_USER` ni `MINIO_ROOT_USER`.
- La imagen de Postgres tiene que coincidir con la del dump (hoy `postgres:17-alpine`, porque Supabase corre 17.6). Un `pg_restore` no puede leer un dump de version mayor: con 15 falla con `unsupported version (1.16) in file header`.
- El `docker-compose.yml` de la raiz no es lo mismo que los targets `test-db-*` del `Makefile`: aquellos son una base de test descartable en `:5433` para los tests de `daos/`; este es el entorno de desarrollo en `:5432`.
- `backup/` tiene datos reales de usuarios: gitignored, no compartir.

Manual completo: `docs/ENTORNO_LOCAL.md`. Spec: `openspec/changes/entorno-local-docker/`.

## Frontend

- Repo separado (Expo/React Native + React Native Web), no vive en este working directory, lo mantiene otro miembro del equipo.
- Se comunica vía REST, ver tabla de endpoints en [`README.md`](README.md).
- Deploy: producción en Vercel (`https://paceron-frontend.vercel.app`), preview de `develop` en `https://paceron-frontend-git-develop-paceron.vercel.app` — ambos dominios deben estar en `CORS_ALLOWED_ORIGINS`.
- La app nativa registra los schemes `paceron://` (producción) y `paceron-dev://` (variante de desarrollo). El backend los usa como destino del redirect del callback de Mercado Pago — ver sección arriba.

## Seed del dashboard analítico

`cmd/api/scripts/seed_dashboard/` siembra el dataset que necesita el dashboard de rendimiento (12 ejercicios, 4 sesiones, 2 planes de 7 días estampados por el mecanismo de calendario, 7 corredores con arquetipos y 2 semanas de feedback). Manual completo: [`RUNBOOK.md`](cmd/api/scripts/seed_dashboard/RUNBOOK.md).

```bash
SEEDING_ENABLED=true make seed-dashboard SEED_FLAGS=--seed   # siembra
SEEDING_ENABLED=true make seed-dashboard-cleanup             # qué borraría
```

Tres cosas que no son obvias y conviene no volver a descubrir:

- **El calendario se siembra con `CalendarService.Stamp`, nunca insertando a mano.** Es lo único que crea las `session_instances`/`exercise_instances`; sin esa instanciación el dashboard no tiene nada que leer. La idempotencia sale de `exclude_dates` (las fechas objetivo que ya son de este plan se listan ahí), no de `Force`.
- **El seed rompe los datos a propósito.** Tiene un plan de rupturas explícito (`defectPlan`) para que los seis contadores de `data_quality` den números distintos de cero, y la corrida **compara** lo que devuelve el dashboard contra lo que el plan esperaba: si no coinciden, sale con error. Un dataset limpio se ve igual de lindo en la pantalla y no ejercita ninguna de las ramas que el change especificó.
- **`--stage=local` + `SEEDING_ENABLED=true` son las dos mitades del guard** (`config.AssertSeedingStage`, reutilizado tal cual): sin la bandera el calendario cierra toda fecha pasada y no hay stamping posible.
- **`group_users` no se borra en la limpieza**: el seed solo mueve `date_start` para que la primera sesión entre en la ventana de membresía, y el valor previo queda en el log para revertirlo a mano.
- Sembrar contra la base de test (`--db postgres://postgres:postgres@localhost:5433/paceron_test`) deja filas que rompen los tests que cuentan sin filtrar: después hay que correr el `--cleanup --yes` o `make test-db-restart`.

## Herramientas de conversión de documentación

- `scripts/md-to-pdf/` — convierte un `.md` (con diagramas mermaid) a **HTML autocontenido** y **PDF** renderizado igual que el preview de VS Code (mermaid v11). Es la alternativa al plugin "Markdown PDF" de VS Code, que usa un mermaid viejo y falla con `rect`/`note over`/unicode en sequence diagrams. Uso: `cd scripts/md-to-pdf && npm i && node convert.mjs <archivo.md> --pdf`. Primera corrida baja `mermaid.min.js` a `.cache/` (gitignoreado) para que después sea offline. Requiere Chrome para el PDF (`--html` solo produce el HTML). `.gitignore` cubre `node_modules/`, `.cache/` y `build/`.

## Asistente de IA del entrenador

`POST /api/v1/ai/sessions` y `POST /api/v1/ai/sessions/:id/messages` hacen de pasamanos al servidor de IA (repo `paceron-ai-service`, el harness RAG, no el motor de inferencia). Solo entrenadores. La respuesta es síncrona (`{status, text, thinking[]}`), sin WebSocket: el front muestra el thinking plegado.

- **De dónde sale la URL y el token:** `AI_SERVER_CONFIG_SOURCE=db` (default) los lee de la tabla `ai_parameters`, registro `AI_SERVER` (`text_val_one` URL, `text_val_two` token, `text_val_three` harness); `env` usa `AI_SERVER_URL`/`AI_SERVER_TOKEN`. La tabla existe porque el token del pod se rota seguido y no queremos redeployar para cambiarlo.
- **Timeouts según GPU o CPU:** el `/health` del servidor de IA dice `device` (`gpu` con vLLM, `cpu` con llama.cpp). El servicio lo cachea un minuto y espera cada mensaje 150 s en GPU o 660 s en CPU (`aiassistant.TurnTimeout`); si `/health` falla asume GPU. `device` viaja al front en `POST /ai/sessions` y `GET /ai/sessions/:id` para que use su propio par de timeouts. No hay variable de entorno para esto.
- **Bloqueo por fallos:** cada fallo de conexión (red, timeout, 401, 502-504 de proxy) suma en `numeric_val_one`; al llegar a `numeric_val_two` (10) el registro pasa a `active=false` y el asistente responde 503 hasta reactivarlo. Una respuesta buena pone la cuenta en 0. Con `env` no se cuenta nada.
- **Cargar o rotar la clave:** `AI_SERVER_URL=... AI_SERVER_TOKEN=... go run ./cmd/api/scripts/seed_ai_parameters` (lee el token del entorno, nunca de argumentos; reactiva el registro). Sin Go a mano: `scripts/ai_parameters.sql` crea la tabla (mismo esquema que AutoMigrate) y hace el upsert, para pegar en pgAdmin reemplazando `<TOKEN>`.
- **Historial:** `GET /api/v1/ai/conversations` lista las conversaciones del usuario (más recientes primero, solo las que tienen al menos un turno) y `GET /api/v1/ai/sessions/:id` trae una con sus mensajes y el thinking de cada respuesta, para reabrirla. Los mensajes viven en el servidor de IA; la tabla `ai_conversations` guarda de quién es cada sesión, su tipo (`harness`: `rag`, `sql`, `exercises`, el front lo pinta de un color por tipo), el título (la primera pregunta, recortada a 80 caracteres), el estado y la cantidad de turnos. Script para pgAdmin: `scripts/ai_conversations.sql`.
- Cada conversación sigue en el harness con el que se creó, aunque después cambie `text_val_three`.
- Si el servidor de IA pierde una sesión (otra base, pod nuevo), reabrirla da 404 y el front abre una nueva; la fila del listado queda.

## Quirks conocidos

- `attendances.training_session_id` es una FK **opaca** (BIGINT > 0 validada por la app, sin constraint de base de datos): la tabla `training_sessions` todavía no existe. Un change futuro creará la tabla y el FK real. El QR de asistencia es determinista (`github.com/skip2/go-qrcode`, tamaño/level fijos) y la URL pública depende de `ATTENDANCE_BASE_URL` — mismos inputs siempre producen el mismo QR. **Esa URL es del FRONTEND, no del backend**: codifica `/attendance/register?team_id=&session_instance_id=`, la pantalla que abre el corredor al escanear. Apuntar al backend funcionaba en los tests (solo comparaban strings) pero en uso real dejaba al corredor viendo un 401 crudo, porque el link abría la API.
- `workout_feedback.assigned_session_id` / `assigned_exercise_id` son FK **opacas** (BIGINT > 0, sin constraints): las tablas de asignación (`assigned_*`) son un change futuro que agregará las constraints reales. La unicidad "un feedback activo por set" la garantiza un índice único **parcial** (`unique_feedback_per_set`, `WHERE deleted_at IS NULL`) y no un UNIQUE plano: así el soft-delete no bloquea reportar de nuevo el mismo set. `route_summary` (ruta GPS) quedó **postergada** del schema de la spec porque requiere la extensión PostGIS (no disponible en Supabase/testing/CI).
- `workout_feedback_points` (change `workout-feedback-gps-points`) persiste el recorrido GPS de cada serie: `feedback_id` es FK **opaca** a `workout_feedback` (sin cascade — un hipotético borrado no arrastra el historial), `session_instance_id`/`exercise_instance_id` van **denormalizadas** (consulta por sesión/ejercicio sin join) y `"order"` es el ordinal 0-based del punto dentro de la serie. La idempotencia del bulk `POST /workout-feedback/:id/points` la da la DB: índice único `uq_feedback_point_order (feedback_id, "order")` + `ON CONFLICT DO NOTHING` → `{ created, skipped }`; `"order"` se cita en SQL crudo (palabra reservada).
- `runner_session` (change `session-registration-review`) es el **estado de dominio** del corredor para una sesión asignada: `status` `wip` (se dio Play o se entró al registro manual) → `finished` (micro-endpoint `POST /session-instances/:id/runner` para wip, `PATCH` del mismo path para finished). `session_instance_id`/`athlete_user_id` son FK **opacas**, pero la **unicidad es real y plana**: índice único `uq_runner_session_session_athlete` (no parcial) — un atleta tiene un solo estado por sesión y dos atletas comparten la sesión en un día de grupo. La creación es **idempotente** vía `ON CONFLICT DO NOTHING`: reintentar el wip no duplica ni pisa (devuelve `created=false` y el estado actual, 200). `end_date` la setea el servidor al pasar a `finished`, y el UPDATE lleva `WHERE status='wip'` como guard: una sesión ya finalizada nunca se reescribe.
- El deploy en Render tiene cold-start de ~20-25s en la primera request tras inactividad (plan free) — no es un error real si el backend "no responde" al toque.
- El toolchain de Go 1.26 descargado automáticamente por `GOTOOLCHAIN=auto` (módulo `golang.org/toolchain@...go1.26.0...` en el mod cache) no trae el binario `covdata` — falla con `go: no such tool "covdata"` al correr `go test -coverprofile` sobre paquetes sin ningún `_test.go`. Confirmado que no es caché corrupto (persiste tras redescarga limpia). Por eso `make coverage`/`ci.yml` corren coverage solo sobre paquetes con `TestGoFiles` (`go list -f '{{if .TestGoFiles}}{{.ImportPath}}{{end}}' ./... | xargs go test ...`), no sobre `./...` directo — no tocar ese patrón sin motivo, evita el bug.
- Los workspaces de agentes (`.superpowers/`) son scratch auto-ignoreado — nunca commitear sus artefactos ni hacer `git add -A`/`-f` que los arrastre. Quedó pendiente borrar un `.superpowers/sdd/tasks/task-3-report.md` que entró por error a `develop` (detalle: `docs/DEUDA_TECNICA_Y_PENDIENTES.md` "Pendientes de limpieza").
- **GORM `AutoMigrate` no renombra columnas ni tablas — un `RENAME` omitido crea la columna/tabla nueva vacía y deja los datos en la vieja, sin ningún error (change `asignaciones-multiples-por-dia`, 2026-11-21/24).** Compara el struct contra el schema actual y solo agrega lo que falta; nunca infiere que `GroupCalendarDay`→`GroupAssignment` o `presencial_time_from`→`time_from` es el mismo campo con otro nombre. Todo renombre va en SQL explícito (`ALTER TABLE ... RENAME COLUMN` / `RENAME TO`) antes de levantar el binario con los structs nuevos — ver `scripts/migrate_multi_assignment.sql`. De paso: `kind` es `text` en Postgres, no un enum nativo — sacar un valor del enum de Go no necesita `ALTER TYPE`.
