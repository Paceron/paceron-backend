# Deuda técnica y decisiones pendientes conocidas

Conocimiento acumulado en sesiones previas de asistente de IA (memoria privada de esas sesiones, no reconstruible por otra herramienta) que nunca llegó a quedar escrito en el repo. Volcado acá el 2026-09-19 al migrar el desarrollo de este repo a OpenCode, para que no se pierda. Actualizar esta lista a medida que cada ítem se resuelve o se descarta — no es un backlog formal, es memoria institucional.

## Bugs conocidos, no arreglados

### `ActivateEntrenador` falla 500 en testing (nombre de tier)

`POST /api/v1/users/:id/trainer-role` (`services/user_role_service.go`, `defaultTierName = "base"`) busca un tier llamado exactamente `"base"` para el rol `entrenador` vía `tierDao.FindByNameAndRole`. En la DB de testing, los tiers de `entrenador` están nombrados `"base entrenador"`/`"medium entrenador"`/`"premium entrenador"` — no `"base"` a secas. Cualquier usuario nuevo que intente activar entrenador en testing hoy falla con 500. No verificado en producción. No es un bug introducido por ningún PR reciente, el código no se tocó.

Dos alternativas, a decidir:
1. Corregir el seed de testing para que el tier base de entrenador se llame `"base"`.
2. Cambiar la búsqueda en `user_role_service.go` para matchear por `hierarchy`/`payment_required=false` en vez de nombre literal — más robusto, pero es cambio de código. Conecta con `openspec/changes/cambio-tier-suscripciones/` (usa `hierarchy` como fuente de verdad) — si esa spec avanza, este bug se resuelve como efecto colateral.

### `HandleWebhook` de Mercado Pago no valida la firma HMAC

**RESUELTO** (change `optimizaciones-y-seguridad-api`, 2026-10-19, Task 7): ambos webhooks MP (pagos y deauth) validan la firma con `MERCADOPAGO_WEBHOOK_SECRET`; sin secret configurado aceptan sin validar + warning (rollout gradual). Mecánica en `docs/CATALOGO_Y_CALENDARIO.md` §8.15. Residual: tolerancia temporal no configurada — ver sección "Seguridad" de esta lista.

### Las cuotas esperadas se calculan, no se guardan

Desde el change `cobros-pendientes-y-vencimientos`, lo que un corredor todavía debe (cobros pendientes, a vencer y vencidos, y los próximos vencimientos del usuario) se deriva del alta, `init_amount` y `paid_installments` de cada membresía o suscripción. El motor de cuotas crea la N+1 recién cuando se paga la N, así que los meses no pagados no existen como filas. El cálculo supone tres cosas:

- el monto no cambia sin actualizar `init_amount` (lo hacen `teamDao.Update` y `tierDao.Update`, ver `daos/reprice.go`; un cambio de precio directo por SQL no pasa por ahí);
- `paid_installments` coincide con las cuotas pagadas (en develop, sí en las 8 membresías con cuota al 2026-11-02);
- ninguna cuota se crea fuera de `installment_engine.go`.

Si alguna falla, lo pendiente que ve el entrenador no va a coincidir con las cuotas reales. Además, el neto de lo pendiente se estima con el porcentaje de comisión vigente: si cambia antes del pago, el neto real va a ser otro. Si el producto empieza a necesitar historia de deuda por mes (recargos, condonaciones), conviene materializar las cuotas en vez de seguir calculándolas (por ejemplo, con un proceso batch que cree la cuota del mes aunque la anterior no se haya pagado).

El mismo cálculo decide si un corredor puede dejar el equipo (`RemoveUser`, design D7): con cuotas que vencen hoy o antes, incluida la #1, responde `409`. Por eso un desfasaje en `paid_installments` también podría bloquear o dejar ir a alguien por error; el chequeo mira además las cuotas pending que ya existen como fila. El entrenador sí puede sacar a un corredor con deuda, y eso la perdona: no queda registro de lo que se debía.

### El webhook lee los pagos de equipo con el token de la plataforma

`HandleWebhook` (`services/payment_service.go`) consulta el pago a Mercado Pago con `s.accessToken`, el token de Paceron. Los pagos de membresía de equipo (`concept = team_subscription`) se crean con el token OAuth del **entrenador** (`resolveTeamSplitConfig`), así que el pago vive en la cuenta del vendedor y esa lectura probablemente falla (404/403). No verificado contra MP.

Consecuencias, si se confirma:
- La cuota de equipo no pasa a `paid`: el paso que la confirma (`applyApprovedTeamInstallment`) corre dentro del webhook.
- `payments.raw_response` se queda con el `PaymentResult` que guardó `ProcessPayment`, que no trae `transaction_details`. Ya no afecta al historial de cobros: desde el change `cobros-pendientes-y-vencimientos` el neto es bruto − comisión de Paceron y no depende de lo que informe Mercado Pago. Lo que sigue sin verse es el neto que efectivamente acreditó MP, que además descuenta su costo de procesamiento.

Fix probable: en el webhook, si el pago local es `team_subscription`, resolver el vendedor por `seller_user_id`, descifrar su token desde `seller_connections` y consultar con ese. Toca el flujo de pagos, así que va en su propio change.

### `CreatePreference` deja una fila `pending` sin `payment_id` por cada cobro

`CreatePreference` inserta un `payments` con `status = pending` y `payment_id = ''`, y le pone `external_reference` = su propio id local. Después `ProcessPayment` busca una fila existente con `FindByExternalReference(req.PreferenceID)`: compara contra el `preference_id` de MP, nunca coincide y crea otra fila. Resultado: por cada pago real queda una fila huérfana que nunca llegó a Mercado Pago.

El historial de pagos las filtra con `COALESCE(payment_id, '') <> ''` (design D7 de `historial-pagos-cobros-entrenador`). Cualquier consulta nueva sobre `payments` tiene que hacer lo mismo, o va a contar pendientes de más. Fix de fondo: que `ProcessPayment` reutilice la fila de la preferencia buscándola por `preference_id`, o que `CreatePreference` no inserte nada.

## Datos desactualizados (testing)

### `tiers`: `hierarchy`/`payment_required`/`tier_amount` sin backfill

Las filas de tiers no-base de la DB de testing fueron creadas antes de que `payment_required`/`tier_amount`/`hierarchy` importaran (feature de pagos llegó después) — nadie las backfilleó. `hierarchy` está en `0` en las 6 filas (debería ser base=1 < medium=2 < premium=3 por rol).

Fix acordado, no aplicado (esperando luz verde explícita del usuario para correrlo):

```sql
UPDATE tiers SET hierarchy = 1 WHERE id = 1;  -- base corredor (payment_required/tier_amount ya correctos)
UPDATE tiers SET payment_required = true, tier_amount = 10000, hierarchy = 2 WHERE id = 4;  -- premium corredor
UPDATE tiers SET hierarchy = 1 WHERE id = 3;  -- base entrenador
UPDATE tiers SET payment_required = true, tier_amount = 100000, hierarchy = 2 WHERE id = 5;  -- medium entrenador
UPDATE tiers SET payment_required = true, tier_amount = 350000, hierarchy = 3 WHERE id = 2;  -- premium entrenador
-- id = 6 (medium corredor) NO tocar — ver ítem siguiente
```

**Gap de código relacionado** (no cubierto por este fix de datos): `tier_service.go` `Create`/`Update` nunca escriben `Hierarchy` (siempre default 0) y no fuerzan `payment_required=false` para tiers llamados "base". Cualquier tier creado hoy vía API repite el mismo problema.

### `tiers.id=6` ("medium corredor") no debería existir

Regla de negocio del usuario: el rol `corredor` solo debe tener 2 tiers (Base gratis, Premium $10000) — `entrenador` sí tiene 3 (base/medium/premium) a propósito. La fila `id=6` fue agregada por error junto con el medium de entrenador (legítimo). **No tocar sin confirmación fresca** — antes de borrar (aunque sea soft-delete), confirmar que ninguna `subscription`/`installment` ya apunta a `tier_id=6`. Pendiente comunicárselo a quien administra los tiers.

## Features deferidas, con diseño ya charlado

### Aceptar invitación por botón en el email (magic link)

Hoy solo se acepta/rechaza in-app (`POST /api/v1/invitations/:id/accept|reject` con `user_id`, JWT de sesión normal) — explícitamente fuera de alcance en `openspec/changes/persistir-invitaciones-aceptar-rechazar/design.md`. Decisión: cuando se aborde, un botón en el email que acepte vía un **token de un solo uso, scopeado únicamente a aceptar esa invitación puntual** (no el JWT de sesión regular) — mismo patrón que `password_reset_token` pero como link en vez de código tipeado. Agregar un endpoint no autenticado `GET/POST /api/v1/invitations/:id/accept?token=...` que valide el token en vez de confiar en `user_id`, expira igual que la invitación. Los endpoints in-app existentes quedan sin cambios — esto es un camino adicional, no un reemplazo.

### Rol "admin" global (post-MVP)

Planeado para después del MVP: moderación a nivel plataforma (banear usuarios, soporte) — distinto del rol `entrenador` (rol de negocio, no de plataforma). Por eso `/api/v1/roles`, `/api/v1/tiers`, `/api/v1/permissions`, `/api/v1/auth/permissions` y `/api/v1/platform-settings/marketplace-fee` (GET y PUT) hoy solo exigen login, sin role-gating (deuda documentada en `docs/AUTH_MIGRATION.md` §6). No inventar un check de admin ad-hoc para tapar ese gap — cuando se aborde, es su propio change de OpenSpec (qué puede hacer, cómo se otorga, audit trail). No tiene relación con la auto-activación de entrenador (`POST/DELETE /api/v1/users/:id/entrenador-role`), que es una transacción del propio usuario sobre su cuenta, no una acción de moderación sobre la cuenta de otro.

Re-auditado en la ronda de seguridad del change `optimizaciones-y-seguridad-api` (2026-10-16): los guards de roles/permissions/tiers y de platform-settings-fee siguen sin autorización — **esperan el módulo admin**, no se tapan ad-hoc.

### Persistencia de mensajes WS críticos (deferida — Gap 27)

El relay dirigido de presence/control (change `sesion-interrumpida-y-eventos-en-vivo`) y todos los frames del gateway son **efímeros, en memoria del hub del proceso** — sin persistencia ni replay: quien esté offline al emitirse (o ante corte por deploy/overflow) no recibe nada; la recuperación es refetch HTTP (también explícito para el cliente en `REALTIME_WS.md` §6). Decisión de diseño explícita de Gap 27: la persistencia de mensajes críticos (con replay al resuscribir) quedó DEFERIDA. Si se aborda: es un change propio (storage de eventos, cursor/last-event-id por conexión, replay al subscribe/reconectar, y probablemente el salto a multi-instancia con Redis pub/sub — el punto "Escalar a múltiples instancias" de `docs/REALTIME_WS.md` §8).

### Búsqueda de equipos + solicitudes de ingreso (join requests)
Spec de frontend: `paceron-frontend/docs/superpowers/specs/2026-09-03-team-search-join-requests-design.md` (aprobada del lado frontend, contrato de backend todavía **no** confirmado — esa sección es una propuesta). Frontend construye contra mocks mientras tanto, no está bloqueado.

Deferido explícitamente para evitar colisión con el branch en paralelo `feature/suscripciones-tier-equipos` (team-split payments) — ambas features tocan el mismo punto exacto: la creación de `TeamUser` necesita pasar por un único lugar, porque ahí es donde aplica el gate de cuota de membresía. Ese branch ya extrajo `ApplyTeamMembershipGate(ctx, db, teamUserDao, installDao, teamUser, membershipFee)`, llamado desde `AddUser` y `AcceptInvitation`.

**Decisiones ya confirmadas, siguen válidas al retomar:**
1. `visible`/`is_public` en `Team`: no endpoint nuevo, extender `UpdateTeamRequest` (`Visible *bool`/`IsPublic *bool`, mismo patrón que `ShowGroupsToRunners`), servido por el `PUT /api/v1/teams/:id` ya existente.
2. Badge de pendientes: endpoint dedicado `GET /api/v1/join-requests/pending-count` (COUNT agregado sobre todos los equipos del caller), simétrico a `myInvitationsCount`.
3. Grupo default al aceptar: mismo fallback que `AcceptInvitation` (`Group.IsMain` si no se elige uno).

**Cómo retomar:** confirmar que `feature/suscripciones-tier-equipos` ya mergeó (`git log develop`), verificar que `ApplyTeamMembershipGate` (o su nombre post-merge) sigue con forma similar, diseñar `AcceptJoinRequest` para llamarlo directo desde el día uno (sin refactor previo). Diseño se cortó en brainstorming, antes de secciones formales — todavía pendiente: un change o dos (search vs. join-requests), códigos de error, forma de paginación (sin precedente en el repo hoy), plan de tests.

### Race condition de cupo de equipo (`MaxMembers`)

Check-then-act sin lock, en 3 call sites: `team_user_service.go:AddUser`, `invitation_service.go:AcceptInvitation`, y el futuro `join_request_service.go:Accept`. Dos altas casi simultáneas para el mismo equipo pueden pasar el check ambas y pasarse del cupo por 1.

Decisión: no parchear un solo call site (evaluado `SELECT ... FOR UPDATE` solo para `join-requests`, descartado por inconsistente). El efecto de la carrera es auto-corregible (el entrenador saca al corredor de más manualmente, sin corrupción de datos/dinero) — se acepta el riesgo hasta poder arreglar los 3 call sites juntos, misma estrategia de lock (`SELECT FOR UPDATE` sobre la fila de equipo dentro de una transacción es la más probable), no uno por uno.

### `GET /auth/permissions?user_id=` sin guard self/owner (decisión de producto pendiente)

Al auditar la authz del change `latlng-optimizaciones-y-endurecimiento` (2026-10-11) quedó marcado: cualquiera autenticado puede consultar permisos de `user_id` distintos del propio — solo exige login. Se dejó **sin cambio a propósito**: meter un guard self/owner sin definición de producto rompería cualquier uso legítimo hoy existente de consultas cruzadas. Cuando se decida qué usuarios pueden leer permisos de quién, implementar el guard (403 al patrón member-calendar). No considerar bug cerrado hasta esa decisión.

## Pendientes de limpieza

### Flake de `TestFailingDB_*`: race de migraciones concurrentes sobre la misma test DB

Cuando corren a la vez dos paquetes que migran (SetupTestDB de `testutils`) contra la misma DB de test, a veces uno falla con SQLSTATE 23505 (unique violation en tablas de migración). Pasa aislado y en re-run; no es un bug del helper. Se detectó con `go test ./...` en paralelo (2026-09-22, change `cobertura-calendario-recientes`, confirmado también en `workout-feedback-history`). **MITIGADO**: `SetupTestDB` toma ahora un advisory lock de Postgres (`pg_advisory_lock`) con conexión dedicada antes de migrar (`connectSerialized` en `cmd/api/testutils/db.go`), serializando migraciones concurrentes. La mitigación quedó en su lugar con el change `sesion-interrumpida-y-eventos-en-vivo`; si el flake reaparece en otra forma, cazarlo de nuevo ahí.

### Normalización de escritura de `date_start`/`date_end` NO requerida (Gap 25)

El fix de membresía por fecha (change `sesion-interrumpida-y-eventos-en-vivo`) compara por `::date` en lectura, **no** normaliza la escritura: `group_users.date_start`/`date_end` siguen timestamptz y las filas existentes (y las nuevas que viaje el frontend con hora) quedan como vienen. Fuente de verdad de la elegibilidad es la comparación por fecha en `activeGroupMemberWhere`/`findGroupRosterWithAttendanceSQL` — si algún día se quisiera normalizar a medianoche local, es mejora cosmética, no requisito.
### Archivo trackeado por error: `.superpowers/sdd/tasks/task-3-report.md`

Sobrevive en `develop` trackeado en git (entró con commits de Task 3 del change `asignacion-por-instanciacion`, `df18d60`/`2babf15`, por un `git add` amplio del implementador que forzó/bypaseó el ignore del workspace SDD). El workspace `.superpowers/sdd/` es scratch auto-ignoreado (su propio `.gitignore` con `*`) — briefs/reports/ledger de `subagent-driven-development` son artefactos de recuperación intra-sesión, sin valor en el historial. Fix: `git rm .superpowers/sdd/tasks/task-3-report.md`, aprovechado cualquier rama futura (no amerita PR propio). Prevención: en dispatchs de implementadores exigir stageear rutas explícitas por commit, nunca `git add -A`/`git add .` en la raíz del repo ni force-add de rutas ignoradas (registrado también en `AGENTS.md` §9).

## Rendimiento residual (post change `latlng-optimizaciones-y-endurecimiento`)

### Detección de colisiones presencial por fecha en stamp/bulk

El guard pre-escritura de stamp/bulk quedó en lecturas constantes (Task 8), pero la detección de colisiones presencial sigue corriendo **1 query por fecha con día presencial** (`findPresencialCollisions` reutilizado per-date). Para lotes asincrónicos no agrega queries. Resolución futura: reutilizar la clasificación in-memory de `AdministeredCalendar` (T5) alimentada por 1 lectura de todas las fechas del owner, preservando el 409/same_team_warnings byte-idéntico.

## Performance y estabilidad — diferidos (change `optimizaciones-performance-estabilidad`, 2026-11-09)

Cierre de la ronda `feature/gap-42-y-performance` (commits `c40b965..e01166b`, Tasks 1-8). Los ítems de abajo quedaron fuera **a propósito** (no-goals del proposal) o como minor de implementación; no reabrirlos como bugs de esa ronda.

### Fuera de alcance (no-goals)

- **Búsquedas sin tope:** `GET /attendance/search` y `GET /workout-feedback/search` siguen devolviendo todas las filas que matchean, sin paginación ni límite server-side (`attendanceDao.Search`/`workoutFeedbackDao.Search` no aplican `LIMIT`). `GET /users/search` ya tiene tope interno (`searchResultsLimit`) y `GET /teams/search` ya pagina, así que no entran en esta deuda. Agregar un tope es cambio de contrato: propio change (definir paginación o `limit` explícito).
- **gzip/PureJSON:** no se agregó compresión de respuestas ni se cambió el render JSON de Gin. `PureJSON` (no escapa `<`, `>`, `&`) es un cambio de bytes de respuesta que el front podría notar; hacerlo junto a una medición de tamaño, no suelto.
- **`WithContext` masivo:** los DAOs siguen recibiendo `*gin.Context`; no se propagó `context.Context` por todas las capas. Esta ronda solo redujo round-trips con lecturas batch en los caminos calientes.
- **Email async:** los mails (`authService.Register`, invitaciones, reset de password, equipo, despedida) siguen enviándose **sincrónicamente** dentro del request. No se movieron a goroutine/cola por el riesgo de perder el `*gin.Context` (mismo tipo de bug que Task 1 arregló en push); si se aborda, usar contexto independiente con timeout y recover, best-effort.
- **Lock de `CreateAttemptSession`:** el `SELECT ... FOR UPDATE` sobre la fila de competencia se mantiene tal cual. Serializa todos los intentos concurrentes de la misma competencia (correcto para el límite de intentos, pero contención gruesa si muchos atletas arrancan a la vez). No es la race del doble intento (esa quedó cubierta, ver "Microventana race del pre-check anti-doble"): optimizarlo exige otro diseño de lock y su propia validación.
- **Visibilidad de equipos/PII:** no se tocó `Team.Visible`/`Team.IsPublic` ni el contenido de `GET /auth/user` (la decisión de producto sobre qué PII exponer sigue pendiente). La feature de búsqueda de equipos + join requests que los usaría sigue deferida (ver "Búsqueda de equipos + solicitudes de ingreso (join requests)").

### Minors diferidos de las Tasks 6-8

- **Cache de media URL global (T6):** `mediaPublicBaseURL()` cachea la base pública de storage en un `sync.Once` de proceso. Es correcto con la config inmutable de hoy, pero el cache es global y no se resetea: un test que cambie `config.MyStorage` en el mismo proceso (o un futuro hot-reload de storage) seguiría viendo la base vieja.
- **`UpdateDatesForShift` sin callers (T6):** el método fila-por-fila del DAO quedó vivo en la interfaz, la implementación y su test, pero `Shift` usa `UpdateDatesForShiftBatch`. Candidato a borrar en una limpieza (toca interfaz y mocks), no en caliente.
- **Guard de conexiones inalcanzable (T8):** `ConfigDB` compara `sqlDB.Stats().OpenConnections > maxOpenConns` después de `SetMaxOpenConns`, que ya impide superar el máximo; el chequeo no puede dispararse (se dejó en `>` para no romper un pool de tamaño 1). Es defensa redundante: se puede eliminar cuando se toque el archivo.
- **Índice sin `CONCURRENTLY` (T8):** `idx_workout_feedback_feedback_owner_user_id` lo crea GORM `AutoMigrate` con un `CREATE INDEX` normal (bloquea escrituras de la tabla mientras se construye), a diferencia de los índices de dashboard que usan `CONCURRENTLY`. En una tabla grande, el deploy puede bloquear `workout_feedback` unos segundos; mitigación: crear el índice a mano con `CONCURRENTLY` antes del deploy (AutoMigrate lo ve existente y no lo recrea).
- **Test de aplicación del pool (T8):** `config_test.go` cubre parsing/defaults/overrides de `DB_MAX_*_CONNS`, pero no hay test de integración en `postgresdb` que abra una DB real y verifique que `ConfigDB` aplica esos valores a `sql.DB.Stats()`. La aplicación del pool ya existía; quedó sin pin.
- **Env vars sin documentar (T8):** `DB_MAX_OPEN_CONNS` y `DB_MAX_IDLE_CONNS` (default 5; valores `<= 0` o no numéricos caen al default) no están en `docs/ENVIRONMENTS.md`, `.env.example` ni `render.yaml`. Agregarlas cuando se documente el ambiente; hoy se leen solo por código (`config.LoadDBConfigDB`).

## Performance — auditoría de rama `feature/auditoria-performance-y-bugs` (2026-11-09)

Ronda de revisión de performance sobre `bff7083`, **solo diagnóstico**: no se cambió código de producción ni tests. Los ítems de la sección anterior (`optimizaciones-performance-estabilidad`) se verificaron y siguen vigentes (búsquedas sin tope, gzip/PureJSON, `WithContext` masivo, email sincrónico, lock de `CreateAttemptSession`, visibilidad de equipos/PII, cache de media, `UpdateDatesForShift`, guard de conexiones, índice sin `CONCURRENTLY`, test del pool y env vars) — no se duplican acá.

### Deuda conocida (no abordada en esta rama)

- **Rango de calendario sin cota máxima.** Los tres handlers parsean `from`/`to` y delegan sin límite de amplitud: `controllers/calendar_controller.go:119` (`GetRange`), `:436` (`MemberCalendar`) y `:495` (`AdministeredCalendar`). El service (`services/calendar_service.go:978`) llama a `FindByGroupAndRange`/`FindForGroupsInRange` (`daos/group_calendar_day_dao.go:251`, `:263`), que traen todas las filas del rango y luego arman todas las instancias embebidas. Un rango de años equivale a leer el histórico completo. Agregar cota (p. ej. 366 días → `400`) es cambio de contrato, propio change. Relacionado: `GetRange` **no valida `from <= to`** (MemberCalendar/Administered sí lo hacen).
- **Rachas releen todo el histórico en GET y hooks.** `services/streak_service.go:103` (`GetStreaks`) → `loadStreakHistory` (`:165`) → `loadHistory` (`:219`), con `FindTrainingDaysUntil` (`daos/gamification_dao.go:69`) y `FindFinishedRunnerSessions` (`:84`) sobre el pasado abierto (best cubre **todo** el histórico, D2). El mismo camino corre en `ComputeSnapshot`/`ComputeCurrentStreaks` (`:135`, `:145`) desde los hooks de finish. Evaluar estado incremental o memoización (usar `gamification_streak_state` como caché con recomputo acotado) — diseño aparte por D14 y por la exactitud del GET.
- **Dashboard `FindSeries` trae filas crudas y agrega en Go.** `daos/dashboard_dao.go:303` devuelve una fila por serie y `services/dashboard_service.go:479`/`:1096` calculan resumen, timeseries, leaderboard y comparaciones en memoria. Evaluar agregación SQL (`GROUP BY` bucket) para los KPI que hoy recorren el set completo, conservando las funciones puras para los endpoints que necesitan el detalle.
- **`UnlinkedExerciseInstances` escanea histórico sin índice ni fecha.** `daos/dashboard_dao.go:543` (`UnlinkedExerciseInstances`) ejecutaba `DISTINCT` de todo el scope sin filtro de fecha. **Resuelto en `optimizaciones-lecturas-cache-2`**: la SQL ahora acota por `from/to` de la consulta; ver la sección de cierre de esa rama.
- **Logros tratan `early_N` con todo el histórico.** `daos/achievement_dao.go:136` (`ListFinishedSessionStarts`) hacía `Pluck("start_date")` de **todas** las runner sessions finished del atleta. **Resuelto en `optimizaciones-lecturas-cache-2`**: `CountEarlyFinishedSessions` agrega en SQL con `AT TIME ZONE`; ver la sección de cierre de esa rama.
- **Push sincrónico dentro de requests de invitación/equipo/usuario.** `services/invitation_service.go:191-199` y `:593-596`, `services/team_user_service.go:361-364` y `:396-399`, `services/user_service.go:437-438` llaman `sendPushToUser` (`services/push_notifier.go:30`) en el camino de respuesta: se espera la query de tokens + `SendBatch` de Expo (hasta `pushSendTimeout`, 10s). Es best-effort ante error pero **no async**. Mover a goroutine con `context.Background()` + timeout + recover, mismo patrón que `notifyFinishAsync` (`services/competition_service.go:1113`).
- **`FindByUserIDs` de push tokens sin chunking.** **RESUELTO** (change `optimizaciones-lecturas-cache`, Task 3, `3a1b6b0`): `FindByUserIDs` parte los IDs en lotes de 500 (`pushTokenUserIDsBatchSize`) y concatena los tokens preservando el orden de los lotes. Para ≤500 IDs sigue siendo una sola query.
- **Timeout único de 10s para todos los chunks del push de cierre.** **RESUELTO** (Task 3, `3a1b6b0`/`60b4c2d`): cada lote de hasta 100 tokens crea su propio `context.WithTimeout` acotado por el presupuesto padre (`pushFinishTotalBudget = 30s`); al agotarse el presupuesto se corta el fan-out con un único log. Residual: 30s es un techo arbitrario (3× el timeout por lote) y los lotes que quedan fuera no se reintentan (best-effort, no bloquea la respuesta) — ver "Minors de esta ronda" en la sección del cierre.
- **`NextSession` con 2 queries por kind y lookups extra.** **RESUELTO** (Task 1, `06f752f`): `FindNextForGroupsByKinds` resuelve ambos kinds en una sola query con `DISTINCT ON (kind)` y las instancias/nombres de ambos banners se resuelven en un único `FindByIDs`. Residual: el desempate determinista cambió la fila ganadora en empates reales — ver "Minors de esta ronda" en la sección del cierre.
- **Aislar token inválido dentro del lote de push.** `sendPushTokenChunks` (`services/push_notifier.go:77`) ya descarta tokens vacíos y duplicados (`574d09b`) y manda lotes de 100, pero un token inválido dentro de un lote hace fallar el lote completo: no hay reintento individual ni fallback a envíos unitarios. Evaluar degradación controlada del lote (p. ej. reintentar los tokens uno a uno cuando `SendBatch` falla).
- **Errores de batch de join requests degradan todos los nombres.** `services/join_request_service.go:375` (`runnerNames`) devuelve un map vacío si `userDao.FindByIDs` (`:380`) falla, así que **todos** los `runner_name` de la respuesta quedan `""`; `ListMine` (`:271`) también ignora silenciosamente el error de `teamDao.FindByIDs` (`:296`). No rompe el status, pero oculta el fallo y degrada la UI completa — decidir si fallar 500 o loguear y seguir.
- **Orden de `Permissions` pasó a `p.id`.** `daos/tier_permission_dao.go:79` y `:101` ordenan por `p.id ASC` en los listados por tier y batch. Es un cambio de orden de la respuesta de `/auth/permissions` sin versión de contrato; si el front dependía del orden anterior, coordinarlo. Además, el fallback per-tier (`services/permissions_query_service.go:265` → `ListPermissionNamesByTier`, inner JOIN en `:77`) **descarta** `tier_permissions` cuyo permiso está soft-deleted, mientras el batch (`:99`, LEFT JOIN) conserva la fila y reporta `permiso_id=N no configurado`; si el batch falla, el fallback pierde esos permisos y cambia la respuesta.

### Bugs/edge cases remanentes de la auditoría de implementaciones (2026-11-09)

- **Rol protegido inexistente/soft-deleted.** `tierRoleIsProtected` y `tierBelongsToProtectedRole` tratan `role == nil` como “no protegido”: si el rol corredor se soft-deletea, sus tiers dejan de estar ocultos/protegidos. Endurecerlo es un change de datos/roles, no de esta rama.
- **Fallback de equipo route no filtra team vivo.** `TeamIDForSessionInstance` valida `teams.deleted_at` en la rama de día, pero no en las ramas de competencia (`competition`/`runner_session`). Un feedback route puede quedar apuntando a un team soft-deleted; el acceso por owner deja de funcionar.
- **Purga de tiers: base con permisos parciales.** `scripts/purge_runner_tiers.sql` aborta si el tier base conservado no tiene ningún permiso, pero no verifica que sea **superset** de los permisos de los tiers purgados. Documentar esa premisa o comparar el set antes de borrar.
- **Feedback route legado con `team_id NULL`.** El fix deriva el equipo al crear/cambiar instancia; las filas creadas antes del fix siguen con `team_id NULL` y no se backfillean (el entrenador no las ve hasta recrearlas).
- **Test helper:** `mockRunnerSessionDao.SessionInstanceExists` default `true` puede enmascarar tests futuros que olviden stubear la inexistencia.

### Decisión de contrato pendiente (decidido no abordar ahora)

- **`GET /tiers/{id}` y `GET /tiers/by-name` siguen exponiendo el tier interno de corredor.** `services/tier_service.go:269` (`GetByID`) y `:295` (`GetByName`) no aplican el filtro de rol `corredor` que sí aplica `GetAll` (`:321`); los handlers son `controllers/tier_controller.go:162` y `:206`. `GET /tiers` oculta el tier base de corredor (soporte interno), pero los endpoints puntuales lo devuelven si se conoce el id/nombre. No es un bug accidental: falta decidir el contrato (¿404/403 o exponerlo explícitamente?) antes de tocarlo.

## Performance — cierre optimizaciones de lecturas y cache (2026-11-10)

Cierre de la rama `feature/optimizaciones-lecturas-cache` (`6a7870c..60b4c2d`, Tasks 1-4). Resuelto en esta ronda: detalle de instancias/banners del calendario en batch (T1), `NextSession` agrupado en una query (T1), índices P1 `group_users`/`team_users`/`groups.team_id`/`exercise_instances.source_exercise_id` (T2), chunking de `FindByUserIDs` y timeout por lote del push de cierre (T3), invitaciones vencidas filtradas en SQL y N+1 de equipos/roles resueltos en batch (T4). Sin cambios de endpoints, DTOs, shapes ni autorización.

### Sigue vigente (no abordado en esta rama)

Verificados y sin cambios; el detalle y la ubicación de cada uno viven en las secciones anteriores, no se repiten acá:

- Búsquedas sin tope (`/attendance/search`, `/workout-feedback/search`) — ver "Fuera de alcance (no-goals)".
- Cota de rango de calendario (`GetRange`/member/admin sin límite de amplitud; `GetRange` no valida `from <= to`) — ver "Deuda conocida (no abordada en esta rama)".
- Rachas con histórico completo en GET y hooks — misma sección.
- `FindSeries` del dashboard trayendo filas crudas y agregando en Go — misma sección.
- Caché/memoización del matching de ruta (samples) — ver "Memoización del matching de ruta".
- `WithContext` masivo, email sincrónico, lock de `CreateAttemptSession`, visibilidad de equipos/PII — ver "Performance y estabilidad — diferidos".
- `Aislar token inválido dentro del lote` del push — ver "Deuda conocida (no abordada en esta rama)".
- Índice redundante `idx_user_achievement_progress_user` — ver "Minors de tests/internals (tasks 1-6)".

### Nuevos pendientes detectados en esta ronda

- **`ILIKE` sin `pg_trgm`.** `daos/user_dao.go:116` (`name`/`surname`/`email`) y `daos/team_dao.go:158` (`teams.name`) resuelven búsquedas con `ILIKE '%...%'`, que no puede usar un btree: scan secuencial proporcional a la tabla. Evaluar índices GIN con la extensión `pg_trgm` cuando las búsquedas sean camino caliente; requiere extensión + migración (y confirmar disponibilidad en Supabase/testing) — propio change.
- **Resuelto en `optimizaciones-lecturas-cache-2`:** el índice duplicado `idx_runner_session_athlete_user_id` se dropea con SQL idempotente y se conserva `idx_runner_session_athlete` (CONCURRENTLY).
- **Resuelto en `optimizaciones-lecturas-cache-2`:** se dropean los prefijos redundantes `idx_group_users_group_id`/`idx_team_users_team_id`; los simples de `user_id` se conservan (no son prefijo de los compuestos).

### Minors de esta ronda

- **Log de presupuesto de push sin granularidad.** Al agotarse `pushFinishTotalBudget`, `sendPushTokenChunksWithTimeout` corta el fan-out con un único `customlogger.Error`; no registra cuántos lotes/tokens quedaron sin enviar. Si importa operar el cierre, loguear el remanente o emitir una métrica.
- **Desempate de `NextSession` cambia la fila ganadora en empates.** El query agrupado de T1 ordena por `kind, date, presencial_time_from NULLS LAST, id`; antes `FindNextForGroupsByKind` ordenaba solo por `date`. En empates reales puede cambiar cuál fila gana, sin cambio de shape. Es el comportamiento pedido por D2; documentado para que no se lea como bug.
- **Resuelto en `optimizaciones-lecturas-cache-2`:** `TestDaos_HotTablesIndexes` valida `indexdef` (columnas/orden/parcialidad) además del nombre.
- **Chunks descartados al agotar presupuesto de push.** Best-effort por diseño: los lotes posteriores al vencimiento del presupuesto no se envían ni se reintentan. Aceptado; si el cierre necesita garantía, va a cola/worker con reintentos.

### Política de caching (esta rama no cachea nada)

No se agregó caché en `optimizaciones-lecturas-cache` (design D6). La ronda se limitó a reducir round-trips y trabajo redundante por request.

- **Candidatos seguros futuros:** samples de ruta de competencias (inmutables una vez creada la ruta; hoy el matching se recomputa en cada GET — ver "Memoización del matching de ruta") y, en general, datos inmutables cuyo ciclo de vida tenga invalidación explícita al escribirse.
- **No cachear:** permisos, dashboard, rachas, calendario, membresías de equipos/grupos, ni datos por usuario/PII. Cambian con frecuencia o dependen de autorización/estado de sesión, y un caché sin invalidación correcta filtra datos entre usuarios o sirve estado viejo.
- Cualquier caché futuro necesita dueño de invalidación explícito y una prueba de que respeta autorización; no se implementó en esta rama.

## Performance — cierre optimizaciones de lecturas y cache 2 (2026-11-10)

Cierre de `feature/optimizaciones-lecturas-cache-2` (`37941fe..0f8384b`, Tasks 1-6). Sin cambios de endpoints, DTOs, shapes ni autorización.

### Resuelto en esta rama

- **`early_N` en SQL.** `achievementDao.CountEarlyFinishedSessions` agrega con `COUNT(*)` + `AT TIME ZONE 'America/Argentina/Cordoba'` en vez de traer todo el histórico de `start_date`; paridad fijada con tests de 07:59/08:00, sesiones no `finished` e instantes con otro offset. Resuelve el pendiente homónimo de la sección anterior.
- **Historial de feedback en menos lecturas.** `HistorySearch` agrega `COUNT(*) OVER()` y `LEFT JOIN users`; el total y el nombre del atleta viajan en cada fila. `HistoryCount` queda solo como fallback de página vacía (offset fuera de rango) y se eliminó el batch de `UsersByIDs` del service. Los batches de equipo/grupo usan proyecciones ligeras `id/name`.
- **Instancias legacy del dashboard acotadas.** `UnlinkedExerciseInstances` recibe `from/to` y filtra `group_calendar_days.date BETWEEN ? AND ?` (inclusivo). Resuelve el pendiente de "escaneando histórico sin fecha" de la sección anterior.
- **Nombres de calendario en una consulta.** `CalendarSummary` resuelve membresías + grupos con JOIN; `MemberCalendar`/`AdministeredCalendar` resuelven grupo + equipo con LEFT JOIN, conservando orden, deduplicación y exclusión de soft-deleted.
- **Índices.** Se eliminan `idx_runner_session_athlete_user_id` (duplicado de `idx_runner_session_athlete`) y los prefijos `idx_group_users_group_id`/`idx_team_users_team_id`; se agregan los parciales `idx_feedback_assigned_exercise (assigned_exercise_id) WHERE deleted_at IS NULL` y `idx_group_calendar_days_source_plan_id (source_plan_id) WHERE source_plan_id IS NOT NULL`. Todo con SQL idempotente/CONCURRENTLY. Resuelve los dos pendientes de índices de la sección anterior.
- **Tests.** `daos_indexes_test.go` ahora valida `indexdef` (composición y parcialidad), y se sumaron caminos de error/fallback/bordes de las lecturas tocadas.

### Riesgos de índices (leer antes de tocarlos)

- Los parciales solo son usables si la consulta mantiene el predicado exacto (`deleted_at IS NULL`, `source_plan_id IS NOT NULL`). Un cambio a `OR`/expresión que rompa la implicancia los vuelve inutilizables sin error visible.
- `CREATE INDEX CONCURRENTLY IF NOT EXISTS` **no repara** un índice que quedó `INVALID` por un build interrumpido. Verificar con `pg_indexes`/`pg_class` y recrear en ese caso.
- `DROP INDEX CONCURRENTLY` no puede correr dentro de una transacción; `ConfigDB` no abre una, pero un wrapper futuro que lo haga rompería el arranque.
- El test `TestDaos_PartialIndexesUsablesConSeqscanOff` fuerza `SET LOCAL enable_seqscan = off` y verifica que el planner puede usar ambos parciales. Es determinista contra la DB de test (transacción con rollback), pero **no prueba** que el planner real los elija con volumen/estadísticas de producción: esa verificación con datos prod-like queda **parked**, junto con el costo de escritura de los parciales bajo carga real.

## Performance — cierre optimizaciones de métricas (2026-11-12)

Cierre de `feature/optimizaciones-metricas` (`3f5ba97..7791e89`, Tasks 1-8 y esta Task 9). Sin cambios de endpoints, parámetros, DTOs, JSON, status, autorización, WS ni frontend. La única corrección de resultado es la atribución de `gps_N`.

### Resuelto en esta rama

- **`gps_N` atribuye los puntos al atleta del feedback.** `achievementDao.CountGPSFinishedSessions` agrega `INNER JOIN workout_feedback` por `feedback_id` y exige `workout_feedback.athlete_user_id = rs.athlete_user_id`: los puntos de otro atleta en una instancia compartida ya no otorgan logros al evaluado. Se conserva `COUNT(DISTINCT session_instance_id)`, no se filtra `deleted_at` (política de soft-deleted vigente, ver Gamificación) y `gps_first`/`gps_10`/`gps_50` mantienen contrato e idempotencia. Tests PostgreSQL con dos atletas en la misma instancia y feedback propio soft-deleted. Spec: `optimizaciones-metricas/specs/gamification-achievements/spec.md`.
- **`DataQuality` sin resumen completo y validaciones del dashboard sin duplicación.** `dashboard.BuildDataQuality` reutiliza `dataQualityFromSeries` y lo usan Leaderboard, ExerciseSeries, Comparisons, Periods y TimeSeries; `BuildSummary` sigue armando el resumen completo. `Comparisons` ya no repite `validateAthletes`, y `resolveTeamGroup` reutiliza `DashboardScope.Groups` consultando el DAO solo para grupos fuera del scope, con 403/404 y orden de validaciones intactos.
- **`ScopeDateRange` con semijoins (adoptado con evidencia).** `scopeDateRangeSQL` reemplaza los `JOIN` a `exercise_instances`/`session_exercise_instances` por `EXISTS` (semijoin), conservando `role = 'main'`, feedback activo, runner statuses, `rs.status IS NULL` para feedback huérfano y el mismo resultado nulo. Fixture amplio de paridad `MIN/MAX` y medición `EXPLAIN (ANALYZE, BUFFERS)` mostraron menor trabajo; no quedó como deuda de medición.
- **`Close` de competencias reutiliza lecturas request-local.** El `competitionBundle` memoiza el agregado metric (`metricAgg`/`metricAggLoaded`) y las lecturas route (`routeReads`); winners, progreso y canales WS comparten el mismo snapshot lógico, sin `ListAttemptSessions` extra en metric y sin caché entre requests. Se conservan winners, stamps, unseen, notificaciones y frames WS.
- **Evaluador de logros agrupado con unlock+unseen atómico.** `CountFinishedSessionStats` combina finished/early_N y `SumAndMaxDistance` combina total/máximo por sesión en una lectura cada uno. `InsertUnlocksWithUnseen` inserta unlocks y unseen en una sola sentencia (`ON CONFLICT DO NOTHING RETURNING`) y reporta solo los IDs nuevos; cada unlock confirmado deja su unseen durable aunque la respuesta se pierda, con fallback idempotente logro por logro y push en orden de catálogo.
- **Asistencia bulk con un agregado y un job.** `BulkSaveAttendance` junta los user IDs afectados (insertados y actualizados) y encola una sola evaluación batch (`OnEventBatch`) que resuelve los días distintos de todo el roster con `CountAttendanceDaysByUsers` en una lectura. Un único job asíncrono por lote, procesamiento secuencial por usuario, sin fan-out adicional; se conservan la re-evaluación de filas actualizadas, unseen/push idempotentes y los frames WS por fila.
- **`DeleteDay` con borrado batch y D10.** El borrado reutiliza `deleteSupersededInstances` para las instancias supersedidas dentro de la misma transacción, conservando la protección D10 (feedback de sesión/ejercicio), orden, colisión y rollback.
- **Recompute GPS con proyección de columnas.** `BulkCreatePointsRecompute` selecciona solo `order`, `recorded_at`, `latitude` y `longitude` al recalcular; pace/peak quedan idénticos en lotes parciales, repetidos y puntos fuera de orden. El recompute sigue siendo completo (no incremental).

### Residuales y minors diferidos

- **Push de logros best-effort ante respuesta ambigua (aceptado).** El unlock y su unseen son atómicos y durables, pero si la confirmación de la sentencia se pierde, el push asociado puede no emitirse. Se acepta el costo excepcional: no se duplican ni inventan unseen/unlocks, y el push sigue sin garantía de entrega.
- **Paridad de `ScopeDateRange` no del todo independiente (test-only).** La SQL legacy del test de paridad comparte `membershipWindowEXISTS` con producción, así que el predicado de membresía no se valida contra una referencia separada; los bordes y la medición sí están cubiertos.
- **Query-count de `Close` route: canales con un solo ID.** El test de conteo verifica un ID de instancia registrada; una prueba futura puede asertar los IDs/canales exactos cuando los intentos usen instancias distintas.

### No abordado (sigue en deuda)

- **Índices nuevos o medición con datos representativos.** Esta rama no crea ni elimina índices; los candidatos quedan sujetos a `EXPLAIN (ANALYZE, BUFFERS)` prod-like (D9 y "Riesgos de índices").
- **Recompute GPS incremental.** Solo se redujeron columnas; el algoritmo sigue O(puntos) sobre el recorrido persistido.
- **`FindSeries` del dashboard con agregación SQL y rachas con histórico completo.** Sin cambios; ver "Deuda conocida (no abordada en esta rama)".
- **Cachés entre requests, búsquedas sin tope y cota del rango de calendario.** Siguen diferidos por contrato/diseño; ver "Política de caching" y "Fuera de alcance (no-goals)".

## Gamificación (change `gamificacion-core`, 2026-10-13)

Ítems de deuda/decisión del módulo de gamificación (rachas, logros, leaderboard, competencias). Mecánica en `docs/CATALOGO_Y_CALENDARIO.md` §8.14; contratos en `docs/FRONTEND_IMPACTO_INSTANCIACION.md` §16 y §17 (ruta, `competencias-ruta-intake`).

### Auto-cierre de competencias por cron (deuda explícita, D13)

El cierre de competencias es **SIEMPRE manual** (`PATCH /competitions/:id/close`): no existe el cron que cierra al vencer `end_at`. El guard de ventana es **metric-only** (spec 4b, `competencias-ruta-intake`): cerrar una `metric` antes de que termine su `end_at` da `400`; una `route` se cierra cuando el creador/owner decide (no tiene ventana). El frontend debe mostrar el botón de cierre al creador/owner en ambos tipos.

### Deriva del estado de triggers de racha (aproximado, D14)

`gamification_streak_state` es el baseline de los triggers de racha; su fallo/deriva solo puede producir **punto rojo tarde o doble** — el GET de rachas es exacto y no la consulta. Aceptado por diseño; no "arreglar" sin reabrir D3/D14.

### `achieved_at` del record de métricas SUM = última fila contribuyente

Para `distance`/`duration` (agregación SUM), `record.achieved_at` es la `session_date` de la **última fila que contribuyó** al valor acumulado — es la interpretación elegida de "cuándo se alcanzó el récord" (el valor acumulado solo existe al cerrar esa fila). Para `peak_speed` es la fila del argmax y para `sessions_count`/`attendance_count` la última actividad.

### Wording "record máximo histórico" para pace = MEJOR (mínimo) ritmo

La spec decía "máximo histórico del team" genérico; para `pace` el record es el valor **más bajo** (mejor ritmo) — implementado así y aclarado en el spec delta (`gamification-leaderboards`).

### `BulkCreatePoints` del DAO de feedback es operación muerta

Solo `BulkCreatePointsRecompute` está en uso (subida de points del leaderboard, D6). La variante sin recompute quedó sin call sites — marcar/eliminar en una futura limpieza (no hacerla en caliente).

### Frontera de membresía mixta: `date_end > NOW()` (instante) vs `::date >= hoy`

`FindActiveGroupMemberships` (gamificación) evalúa la vigencia con **instante** (`date_end > NOW()`), mientras otros dominios del repo comparan por `::date >= fecha`. Consistente **dentro del módulo** (todas las queries de gamificación usan la misma frontera); unificar con el resto del repo es cambio transversal aparte.

### Rachas solo sobre memberships activas: el stint histórico no cuenta

Las rachas se computan sobre los grupos con membresía **activa hoy**: si la membresía de un grupo cerró (`date_end` pasada), sus días de calendario dejan de contar para current/best aunque hayan contado en su momento. Racha "histórica" de equipos abandonados desaparece del GET por diseño.

### `date_start` entre 21:00 y 23:59 Cordoba resta hasta 1 día en la frontera de alta

El mapeo de día (`utcDateToDay`) toma la **fecha UTC** del timestamptz: un `date_start` a la noche de Cordoba (UTC-3) cae en el día UTC siguiente y ese día de alta puede quedar `skipped` (previo a la membresía) en vez de contable. Cosmético, borde de alta; arreglaría comparando en TZ Cordoba.

### Minors de tests/internals (tasks 1-6)

- **Root cause del error del trigger sin log crudo:** `EvaluateRunnerCompletion` envuelve los errores como `ErrStreakTrigger` con sufijo pero **descarta el error de driver original** — el log del trigger no muestra la causa cruda (`gamification_streak_trigger.go`). Wrap con `%v` del error fuente cuando se toque.
- **Pin de queries del trigger sin rama "sin evento" assertionada:** `TestStreakTrigger_Evaluate_QueriesConstantes` pinea el conteo (6) de la corrida **con** evento y compara 3 vs 12 días; la corrida sin evento (sin INSERT de unseen) solo se loguea (`t.Logf`), sin assert de conteo.
- **Gate del hook por service-success sin chequeo explícito de status:** los hooks de racha/logros corren tras **cualquier** PATCH exitoso del runner (finished, interrupted, interrupted idempotente) sin inspeccionar el status final de la fila; es inofensivo (recálculo idempotente + baseline) pero un gate más fino exigiría chequear status.
- **Idx redundante `idx_user_achievement_progress_user`:** `user_id` ya es prefijo de la PK compuesta `(user_id, achievement_id)`; el índice separado no aporta y podría eliminarse (requiere migración).
- **`gps_N` conserva el conteo de feedbacks soft-deleted (decisión consciente):** además de la atribución al atleta del feedback (resuelta en `optimizaciones-metricas`, ver esa sección), `CountGPSFinishedSessions` no filtra `deleted_at`: los puntos de un feedback soft-deleted del mismo atleta siguen contando para el criterio.
- **`GetUserStamps` sin test de rama 500:** la suite del controller cubre 200/403/401 del GET de stamps pero no el pin FailingDB de la rama de error interno.
- **Sin assert negativo "record nil en period=week":** el scenario existe en el spec delta pero la suite del service no tiene el assert negativo explícito (solo cubre record presente en `all`).

### `group_calendar_days.source_plan_id` se pierde al editar un día (change `comparacion-planificado-realizado`)

Solo `Stamp` setea `source_plan_id`; `UpsertDay` y `Bulk` reescriben la fila completa y lo dejan en NULL, aunque el día siga siendo el del plan. Por eso la comparación planificado vs realizado se hace por sesión (`session_instance`) y no por plan de entrenamiento. Si se quiere comparar por plan, primero hay que conservar `source_plan_id` al editar.

### `workout_feedback.set_number` en base 0 en filas viejas

Hasta el 2026-09-30 la app sincronizaba las series en base 0; desde entonces manda base 1. Las filas viejas no se migraron: la comparación las normaliza al leer (un ejercicio con alguna serie 0 se pasa entero a base 1, design D6). Cualquier otra lectura que cruce `set_number` con `repeat_count` tiene que hacer lo mismo o migrar los datos.

### Comentario desactualizado en `dbs/workout_feedback.go`

El comentario del struct dice que las tablas `assigned_*` todavía no existen. Hoy `assigned_session_id` apunta a `session_instances.id` y `assigned_exercise_id` a `exercise_instances.id` (FK opacas, sin constraint). Corregir el comentario cuando se toque el archivo.

### `TestSanitizeRelativePath_BlocksTraversal` falla en Windows

El test de `app/docs_handler_test.go` arma rutas con `/` y `filepath` usa `\` en Windows, así que falla al correr `go test ./...` en una máquina Windows. En CI (Linux) pasa. Hacerlo independiente del separador.

Mismo caso, otro motivo: `TestAttendanceMigration_ScriptDeclaresSessionInstanceForeignKey` (`daos/attendance_migration_test.go`) busca fragmentos con `\n` dentro del `.sql`, y con `core.autocrlf` en Windows el archivo queda con `\r\n`. Normalizar los saltos de línea antes de comparar, o fijar `*.sql text eol=lf` en `.gitattributes`.

## Cobertura de tests

> Registrado el 2026-09-22 con el change `cobertura-calendario-recientes` (2026-09-22, ronda de tests de calendario/controller/session/exercise/DAOs). Estado luego del change: analyzer **85.2% (7649/8976)**, meta puntual ≥84% superada, gate de `make coverage` subido a 85% (2026-09-23, `chore/coverage-threshold-85`).

### Ronda `optimizaciones-lecturas-cache-2` (2026-11-10, Task 6)

- **Antes:** analyzer **86.2% (17870/20719)**; `go tool cover` 86.0%.
- **Después:** analyzer **86.7% (17960/20719)**; `go tool cover` 86.4%. Delta **+0.5 pp / +90 statements**.
- Sumado: errores de DAO de `CountEarlyFinishedSessions`, `UnlinkedExerciseInstances`, lecturas de scope del dashboard y batches de nombres; fallbacks/errores de `buildHistoryResponse` (total de página vacía, pools, equipos/grupos); total con filtros de segundo nivel en historial; borde inclusivo `from/to` de instancias legacy; `CalendarSummary` sin grupos/error ya cubierto y verificado; `buildUpdates` completo/validaciones; `ApplyAthleteNames` y `leaderboardComparableValue`; y `EXPLAIN` con `enable_seqscan=off` para los parciales nuevos.
- **Para 88%:** faltan ~273 statements cubiertos. **Para 90%:** ~688. Los bloques más grandes restantes son `scripts/seed_dashboard/*` (~500 statements), `payment_service`, `competition_service`/`competition_dao`, `dashboard_service` (ramas de paginación/agrupación), controllers y `infrastructure`. Es trabajo de una ronda dedicada de coverage (Etapa 2), no de esta rama: forzarlo acá implicaría tests de áreas ajenas a las lecturas optimizadas.
- No se bajó `.testcoverage.yml` ni se cubrió código muerto/defensivo a la fuerza (`calendar_service.instantiateSession` 0% y sin call sites, ramas parked de la sección siguiente).

### Ronda `optimizaciones-lecturas-cache-2` (2026-11-10, Task 7)

- **Antes:** 18056/20889 statements (**86.44%**).
- **Después:** 18392/20889 statements (**88.05%**). Delta **+1.61 pp / +336 statements**.
- Sumado: ramas de error/validación de `seed_dashboard` (`main`, `cleanup`, `seed`, `full_cleanup`, `full_verify`, `full_competitions`, `profile_full`) con `FailingDB` y fixtures de test; wrappers y adapter de `customlogger`; `httpclient` completo (`Get/Post/Put/Delete`, reintentos, 4xx/5xx, breaker, telemetría, errores de armado/lectura); `CircuitBreaker`; `platform_setting_dao` (get/set/upsert y errores); `ConnString`/`ConfigDB` con conexión inválida; y asserts de valores en `buildUpdates`.
- **Para 88.5%:** faltan ~95 statements. **Para 90%:** ~409. Lo que queda está concentrado en ramas de error profundas de `seed_dashboard/full_*` (requieren escenarios full sembrados y mutados), `payment_service` (excluido a propósito de esta ronda), `dashboard_service`/`calendar_service`/`competition_service` y controllers. No se tocó `/auth/user` ni pagos.
- No se bajó `.testcoverage.yml`; la cobertura se midió con `make coverage-with-db` + analyzer.

### Etapa 2 de coverage: legacy → 90% (trabajo futuro / repuesto)

La meta de esta etapa cubrió calendario/recientes; el resto del repo (paquetes legacy de pagos/usuarios sin calendar) quedó para una **etapa 2** con objetivo 90% total, a usar como trabajo de repuesto cuando no haya gaps ni features nuevas para cubrir. Gaps principales conocidos:

- `payment_service` (~102 ramas), `customlogger` (~78), `mercadopagoclient` (~68, con `httptest` para los paths HTTP reales)
- `user_service` (~54), `tier_service`, `training_plan_service`, `join_request_service`, `workout_feedback_service`
- `team_dao.SearchPublic` (~5, ver parked más abajo)

### Riesgo de acoplamiento del helper `FailingDB` (declarado en design D1)

`cmd/api/testutils/failing_db.go` inyecta fallas discriminando por operación (`nthFail`), lo que acopla los tests al **orden de statements** que gorm ejecuta por query. Un refactor o upgrade de gorm que reordente/autoenvuelva statements rompe estos tests ruidosamente, incluso sin bug real — si pasa, re-ajustar los umbrales/posición de `Nth` de los tests, no "arreglar" el servicio. Ver `openspec/changes/cobertura-calendario-recientes/design.md` D1.

### Ramas parked legítimas (inalcanzables desde fuera, no forzar)

- `calendar_service` bulk con kind `cancelled`: la rama existe pero `BulkRequest` no expone `cancelled_reason`, inalcanzable vía API — se cubrirá junto a la feature real de bulk-cancel.
- Ramas defensivas de `calendar_service` (TOCTOU re-check de "día cerrado", JSON imposible del body): cubren condiciones de carrera/payloads que el handler previo ya filtra; forzarlas en test testearía el test.
- `team_dao.SearchPublic`: se implementa junto a la feature de búsqueda de equipos (deferida, ver arriba).

## Decisiones de "no tocar"

- **`utils.StringToInt64`/`Int64ToString`/`Contains`/`IsPositiveInteger`/`ParseInt64`** (`cmd/api/utils/`): cero call sites en todo el repo, confirmado por grep + `git log --diff-filter=A` (vienen del scaffold inicial). Decisión explícita del usuario: **no borrar**, se guardan para trabajo futuro de métricas/pagos que probablemente los necesite. No re-flaguearlos como dead code en una futura limpieza de coverage.

## Resueltos (change `optimizaciones-calendario-y-indices`, 2026-10-09)

Estos ítems se resolvieron antes de quedar registrados en esta lista — quedan acá como registro del veredicto. Detalle: `docs/CATALOGO_Y_CALENDARIO.md` §9.

- **GetRange N+1 del calendario** (y las demás vistas de colección): el builder batch `toCalendarDayResponses` resuelve las instancias embebidas en 3 queries por colección, sin una query por día. Resuelto en `077d395`.
- **`workout_feedback_points.feedback_id` sin índice**: índice agregado, junto a 6 más sobre `group_users`/`team_users`/`session_exercise_instances`. Resuelto en `fcb64c5`.
- **Team search 2N+1** (owners N + miembros N + resto): `Search` de equipos y `CalendarSummary` resuelven owners/miembros/nombres en queries por colección. Resuelto en `d147b1f`.

## Resueltos (change `latlng-optimizaciones-y-endurecimiento`, 2026-10-11)

N+1 de escritura/lectura del dominio calendario, migrados a batch con el número de round-trips **constante** (no crece con los días/invitaciones); respuestas y errores byte-idénticos. Detalle técnico con los conteos: `docs/CATALOGO_Y_CALENDARIO.md` §9.

- **N+1 de escritura en stamp/bulk:** migrados a `UpsertMany` (1 `INSERT` multi-fila `ON CONFLICT (group_id,date) DO UPDATE`) + instanciación batch (`session_instances`/`exercise_instances` multi-INSERT con `RETURNING`, links/exercicios de catálogo resueltos con `IN`). Stamp: 19 queries fijas + 1 guard de lectura por día (4 días = 19, 30 días = 45). Resuelto en `f6faebd`/`73f2c9d`.
- **N+1 de borrado de instancias y N reads del bulk-clear:** `deleteSupersededInstances` batch (semántica de §8.4 intacta — protege instancia si hay feedback de la sesión o de cualquier ejercicio; soft-deleted feedback no protege) + bulk-clear reescrito (1 read `IN` + guards en memoria + 1 delete + supersede batch), fijo en 11 queries. Resuelto en `239dbde`.
- **Loop de colisiones de AdministeredCalendar** (3 queries por fecha colisionante): clasificación in-memory sobre las filas de `FindForGroupsInRange` — 3 queries fijas para todo el rango. Resuelto en `8a17e57`.
- **Invitaciones 3N+1** (users resueltos de a 1..2 por invitación): `ListPendingInvitationsForUser` en 3 queries, listado del team en 4 queries (teams/users con `IN`). Resuelto en `8a17e57` (Task 8 completó el residuo: `can_receive_payments` del listado hoy sale en 1 query batch de `seller_connections`, ver `f4dd3e8`).

## Competencias de ruta — spec 4b (change `competencias-ruta-intake`, 2026-10-13)

Pendientes del intake/cierre de competencias de ruta. Mecánica en `docs/CATALOGO_Y_CALENDARIO.md` §8.14 (subsección "Competencias de ruta"); contratos en `docs/FRONTEND_IMPACTO_INSTANCIACION.md` §17.

### Intento wip/interrupted no se borra ni se reabre (RUTA v1)

El anti-doble intento original contaba runner sessions con `competition_id` **de cualquier status**: un intento `interrupted` consumía el único intento del atleta y **no hay endpoint de reset/borrado/re-apertura**. Desde el Gap 36 (`competencias-ruta-intentos-multiples`) el atleta puede reintentar mientras no agote `max_attempts` — pero el intento trunco igual **consume uno de los turnos** y sigue sin existir reset ni borrado de intentos. Rediseñar borrado/edición de intentos (p. ej. cuando el límite se agota con intentos fallidos) toca guards + spec — propio change futuro.

### Leaderboard en vivo mid-attempt

Durante el intento en curso (`wip`) no hay broadcast WS de nada (ni ranking ni traza GPS); los frames WS son solo post-finish (`update:competition_progress`) y post-close (`control:competition_finished`). Progreso intermedio on-demand vía `GET /competitions/{id}`. Escenario declarado en el spec delta y al front en §17.5. **Sigue planteado con intentos múltiples** (Gap 36): ni ranking ni traza por intento en vivo; el acceso WS de las instancias de intento 2+ (D3) no agrega frames.

### Microventana race del pre-check anti-doble

**RESUELTO como efecto del Gap 36** (`competencias-ruta-intentos-multiples`, 2026-10-22): el guard de límite vivió dentro de `CreateAttemptSession` con `SELECT ... FOR UPDATE` de la fila de competencia, que serializa los intentos concurrentes; el único `(session_instance_id, athlete_user_id)` de runner_session queda como respaldo físico del intento 1.

### Menores del Gap 36 (`competencias-ruta-intentos-multiples`, 2026-10-22)

- **`ExistsAttemptByCompetitionAndAthlete` sin caller en producción:** el guard "doble intento" que la usaba fue reemplazado por el COUNT dentro de `CreateAttemptSession`. La función quedó viva con tests y sin call sites de prod — candidata a borrarse en una limpieza futura o a reusarse si algún guard vuelve a necesitar el check puntual (decisión documentada: NO se borró en el change).
- **Empate exacto intra-atleta en `progress` sin desempate definido:** `bestAttemptByAthlete` (progreso del detalle) consume `ListAttemptSessions`, que **no trae ORDER BY** — dos intentos finished del mismo atleta con pct y duración idénticas pueden alternar cuál sale como "mejor" entre GETs (enums no determinista, inofensivo: el valor mostrado es igual). Los winners no sufren (empate exacto = todos ganan) y el GET de intentos sí es determinista (ORDER BY id ASC). Fix cosmético si alguna vez molesta: agregar ORDER BY al DAO.

### Default de `acceptance_radius_meters` solo sugerido por el front

Backend NO aplica default: el campo es requerido en [5, 500] metros (`400` "el radio de aceptación debe estar entre 5 y 500 metros"). El frontend debe **sugerir 50 m** en su UI de creación de competencia de ruta.

### Memoización del matching de ruta (ronda seguridad 2026-10-14)

Dos recomputos que un memo por request/bundle ahorraría, documentados como mejora futura (no afectan correncta DIR): (a) `Close` de route corre `routeAttempts`/matching **2×** y `ListAttemptSessions` 3× (para canales WS + winners + respuesta final) — un campo memo en el bundle del request lo reduciría 1 query + 1 matching completo; (b) el progreso route del `GET /competitions/{id}` recomputa todo el matching O(samples×points) por GET aunque la ruta es inmutable — los samples son cacheables por competencia indefinidamente (hoy ~2500 allocs por GET). Bound actual aceptable (≤500 vértices / ≤100 km / ≤5000 puntos por bulk).

### Sin rate-limit en los POST de competencias (ronda seguridad 2026-10-14)

**MaxBytesReader: resuelto** (change `optimizaciones-y-seguridad-api`, S9): el límite global de 10 MB (`MaxBodySize()` en `middleware.go`) cubre todos los routes incluidos los POST de competencias; el 413 de gin corta el parseo antes de las validaciones. **Rate-limit: sigue ausente** en esta ruta — el `IPRateLimiter` solo cubre las 6 rutas públicas de usuario (register/login/refresh/auth-user/forgot/reset; logout queda sin limiter); las rutas autenticadas (entre ellas `POST /teams/{id}/competitions`) no tienen cuota.

## Resueltos (change `competencias-ruta-intake`, 2026-10-13)

- **Guard de status de cancel** (ronda seguridad 2026-10-14): `DELETE cancel` tenía el DELETE sin condición de status en el SQL (race con approve podía borrar una competencia ya `active`). Ahora el DELETE exige `status = 'pending_approval'` en el WHERE y `RowsAffected==0` → `400` (patrón Approve/Reject/Finish), con test `TestCompetitionDAO_CancelVsApproveRace`. Resuelto en `5aed0e4`.
- **Exclusión del owner como participante** (ronda seguridad 2026-10-14): solo se bloqueaba cuando el caller era owner; un corredor creador podía incluir al owner en participants. Ahora el owner se excluye SIEMPRE (resolución `TeamOwnerID` + guard incondicional), con test del 400 "el entrenador no compite". Resuelto en `5aed0e4` (mezcla: commit `f71c713` cerró antes el I1 de competencia rota tagueada sobre instancia ajena, guard bidireccional con `FindByRouteSessionInstance`)

- **Validación de `route_geojson` en Create solo estructural** (deuda de `gamificacion-core`, entry eliminada de las Gamificación): Create ahora parsea el LineString y rechaza con `400` inválido / >500 vértices / >100 km Haversine (`routematch.ParseLineString` + `LineStringLength`) — el passthrough al `500` fail-safe en el matching ya no aplica en el alta (el matching sobre una competencia creada siempre tiene ruta confiable). Resuelto en `3e6d0c3`.

## Seguridad (change `optimizaciones-y-seguridad-api`, 2026-10-19)

Limitaciones conscientes y pendientes de la ronda de endurecimiento. Ownership de pagos y firma HMAC de webhooks quedaron implementados (mecánica en `docs/CATALOGO_Y_CALENDARIO.md` §8.15); lo que sigue quedó a propósito o deferido.

### Rate limiter en memoria, single-instance, sin cap duro

El `IPRateLimiter` acumula un bucket por IP en un `map` en memoria del proceso (con `sync.Mutex`): suficiente mientras Render corra **una sola instancia** — escalar a multi-instancia lo invalida (cada réplica contaría su propio bucket; necesitaría Redis o similar). La **poda** del map corre cada 256 requests y borra entradas inactivas hace más de 1 hora, **sin cap duro de entradas**: un ataque con IPs espúreas puede inflar el map entre podas (cada entrada es ~un puntero a `rate.Limiter`, acotado en la práctica por el TTL de 1 hora, pero no hay tope explícito).

### El access token sobrevive la revocación de sesiones (limitación estructural)

El access token es JWT stateless sin chequeo de DB: revocar refresh tokens (logout, cambio/reset de contraseña — Task 10) mata la **renovación**, pero un access token ya emitido sigue válido hasta expirar en los endpoints que solo miran el JWT. Es estructural al diseño stateless (no hay denylist); la ventana es la TTL del access token. Si algún día hiciera falta revocación inmediata, es su propio change (denylist por `auth_session_id` o tokens de corta vida).

### Replay de webhook dentro de la tolerancia no bloqueado

La validación HMAC del SDK de MP corre **sin `WithTolerance`**: la firma de una notificación vieja (capturada/reenviada) sigue verificando — el ts del header no se compara contra el reloj. El SDK lo soporta (`webhook.WithTolerance(d)` como option de `ValidateSignature`); configurar la ventana es un one-liner cuando se decida el valor (los webhooks son idempotentes, por eso el riesgo es bajo).

### `GET /groups` sin scope + `test-card-token` vivo — limpieza futura

Ambos se dejaron a propósito (constraint del change): `GET /api/v1/groups` sigue sin scope (devuelve todos los grupos a cualquier autenticado) y `POST /api/v1/payments/test-card-token` sigue abierto (sandbox). Limpieza que toca contratos — propio change cuando se defina.

### `dataID` del webhook de deauth usa `user_id`

El manifest firmado del deauth lleva `fmt.Sprintf("%d", req.UserID)` del payload — MP firma el id del **user** conectado, no hay `data.id` de pago ahí. Funciona, pero si MP agrega formato de notificación con `data.id`, el fallback a ese campo conviene a futuro (hoy el binding exige `user_id != 0`, payload sin él → 400).

### Posible degradación al bucket del LB si el peer de Render no fuera RFC1918

`trustedProxies` fija los peers de confianza a los rangos RFC1918 (`10/8`, `172.16/12`, `192.168/16`): `c.ClientIP()` camina el `X-Forwarded-For` desde la derecha solo si el peer directo es un IP privado (el LB interno de Render). Si Render cambiara a un peer de egress **público**, gin lo trataría como cliente final y todos los requests compartirían el bucket de ese IP — degradaría a rate limit global. No verificado contra producción: **chequear con un smoke post-deploy** (un login sano desde el front no debe dar 429).
