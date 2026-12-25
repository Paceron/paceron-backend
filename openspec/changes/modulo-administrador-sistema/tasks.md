# Tareas: Módulo de administración del sistema

## 1. Change de OpenSpec

- [x] 1.1 Escribir proposal, design, spec y tasks. `openspec validate --strict` no se corrió (el CLI de OpenCode no está disponible en este entorno) — revisión manual contra el formato de `cobros-pendientes-y-vencimientos` en su lugar.

## 2. Rol admin y autorización base

- [x] 2.1 Seed de la fila `admin` en `roles` + tier base (`scripts/seed_admin_role.sql`) — escrito, **no corrido todavía contra ninguna base** (ni local ni testing); hace falta ejecutarlo antes de que el endpoint de grant funcione en cualquier ambiente.
- [x] 2.2 `IsPlatformAdmin` (función de paquete en `services/admin_authz.go`, no middleware — mismo patrón que `isEntrenadorOfTeam`/`sendPushToUser`, ver D1).
- [x] 2.3 Endpoint `POST /admin/roles/grant` / `DELETE /admin/roles/:target_user_id` (`AdminRoleService`), protegido por `IsPlatformAdmin` dentro del propio service, sin auto-otorgamiento/auto-revocación.
- [x] 2.4 Tests (service + controller): no-admin → 403, self-grant/self-revoke → 400, éxito, ya-tiene-el-rol → 409, no-tiene-el-rol → 404.

## 3. Audit trail

- [x] 3.1 Tabla `admin_audit_log` (`dbs.AdminAuditLog`, AutoMigrate la crea sola al arrancar) + `AdminAuditLogDaoInterface` (Create + List).
- [x] 3.2 `WriteAdminAuditLog` (función de paquete, best-effort) — conectado en `AdminRoleService.GrantAdminRole`/`RevokeAdminRole`.
- [ ] 3.3 Endpoint de consulta del audit log (filtros: actor, acción, entidad, rango de fechas), admin-only — el DAO ya tiene `List`, falta el controller/ruta.
- [ ] 3.4 El resto de las mutaciones de las secciones 4-9 (cuando se construyan) tienen que llamar a `WriteAdminAuditLog` igual — pendiente de esas secciones, no de esta.

## 4. Role-gating retroactivo (deuda técnica ya documentada)

- [x] 4.1 `POST/PUT/DELETE /roles`, `/tiers`, `/tiers/:id/permissions` → `RequireAdminRole` (nuevo middleware, `app/middleware.go`, no un chequeo agregado dentro de `RoleService`/`TierService`/`TierPermissionService` — ver 4.2 para el motivo). Los GET correspondientes (incluido `GET /tiers/:id/permissions`) quedaron abiertos, confirmado necesario (D2): pantallas no administrativas resuelven nombres de tier/rol contra ellos.
- [x] 4.2 `POST/PUT/DELETE /permissions` → ídem. **Corrección sobre el texto original de esta tarea:** `GET /auth/permissions` NO se gatea — es una consulta self-service (cualquier usuario autenticado consulta SUS PROPIOS roles/permisos, no un recurso de terceros) que usa toda la app para decisiones de UI (`hasPlatformAdminRole` incluido); gatearlo admin-only habría roto la resolución de roles para todo el mundo. El middleware (`RequireAdminRole(roleDao, userRoleDao) gin.HandlerFunc`, construido una vez en `app.go` y guardado como `app.requireAdminRole`) se eligió en vez de tocar las 4 services CRUD existentes (`RoleService`/`TierService`/`PermissionService`/`TierPermissionService`) porque esos 4 tienen ~3800 líneas de tests ya escritos contra su constructor actual — cambiar su firma para sumar roleDao/userRoleDao + actorID por método era cirugía grande sobre código estable sin necesidad real, ya que `IsPlatformAdmin` (el helper que pide D2) no necesita vivir DENTRO del service para cumplir su función.
- [x] 4.3 `PUT /platform-settings/marketplace-fee` → conectado `IsPlatformAdmin` en `platform_setting_service.go`, TODO cerrado, el pipeline de error `NOT_APP_OWNER` existente no cambió (mismo string de error, el controller lo mapea igual que antes).
- [x] 4.4 Tests de regresión del punto 4.3 (`TestUpdateMarketplaceFee_NotAdmin`/`_Success`) + tests nuevos de 4.1/4.2: `cmd/api/app/require_admin_role_test.go` (sin contexto de auth → 401, no-admin → 403, admin → deja pasar, rol todavía no seedeado → 403) — cero tests existentes de `role_service_test.go`/`tier_service_test.go`/`permission_service_test.go`/`tier_permission_service_test.go` tocados, por ser un middleware nuevo y no un cambio de firma.

## 5. Moderación de cuentas de terceros

- [x] 5.1 Endpoint nuevo `PATCH /admin/users/:id/status` (D3) — no tocó el `PATCH /users/:id/status` self-only existente (`AdminUserService.ChangeStatus`, reusa `user.StatusChangeRequest`/`user.UserUpdateResponse`).
- [x] 5.2 Endpoint de listado administrativo `GET /admin/users` (filtros: estado, rol, texto libre; paginado, page size fijo 20) con más campos que `/users/search` (estado de cuenta, roles asignados, fecha de alta) — `AdminUserDao.List` (join con `user_roles`/`roles` sin `array_agg`, ver comentario en el archivo sobre el driver pgx).
- [x] 5.3 Tests: no-admin recibe 403 en ambos; admin puede cambiar el estado de cualquier usuario y queda auditado (service + controller + DAO).

## 6. Supervisión operativa

- [x] 6.1 `users.last_seen_at` (`dbs.User.LastSeenAt *time.Time`, AutoMigrate la agrega sola). Throttle en MEMORIA de proceso (no en la query SQL, D4 solo pedía "con throttle" sin especificar mecanismo) — `TouchLastSeenMiddleware` (nuevo, `app/middleware.go`), registrado con `r.Use(...)` después de `AuthMiddleware()` sin tocar su firma ni sus 5 tests existentes. `PresenceDaoInterface` separado de `UserDaoInterface` por el mismo motivo que `RequireAdminRole`: evitar tocar un DAO con mocks en todo el repo.
- [x] 6.2 `GET /admin/online-users` (`last_seen_at` dentro de los últimos 5 minutos — `onlineWindow`, un solo lugar, compartido con 6.4 —, paginado).
- [x] 6.3 `Hub.CountChannelsWithPrefix(prefix)` — cuenta canales ACTIVOS con ese prefijo (`"session:"` para sesiones en vivo), no uno por uno desde afuera del paquete.
- [x] 6.4 `GET /admin/operational-summary`: `users_online`, `signups_today`, `signups_this_week` (hora argentina vía `gametime.Location`, reusado de `calendar_service.go` — lunes como inicio de semana, mismo cálculo que `leaderboard_service.go`), `live_sessions`. **"Tickets abiertos" y "cobrado del mes" quedan fuera a propósito** — dependen de Soporte (Fase 8) y Finanzas globales (Fase 6 del plan de frontend), que todavía no existen; se suman cuando esos módulos existan.
- [x] 6.5 Tests: `realtime/hub_test.go` (2 nuevos), `daos/presence_dao_test.go`/`admin_operations_dao_test.go` (DB real, `TEST_DB_HOST`), `services/admin_operations_service_test.go` (9 casos), `controllers/admin_operations_controller_test.go` (5 casos), `app/touch_last_seen_test.go` (5 casos: sin auth no toca, primera vez toca, throttle dentro de la ventana, no throttlea entre usuarios distintos, error del DAO no aborta el request).

## 7. Finanzas globales

- [x] 7.1 `AdminFinanceDaoInterface`/`adminFinanceDao` nuevo (`admin_finance_dao.go`), separado de `PaymentHistoryDaoInterface` (mismo criterio que `PresenceDaoInterface` en Fase 5: no tocar una interfaz con mocks ya extensos). `receivedBaseQuery`/`feeMembershipsQuery` (antes métodos del DAO existente) se convirtieron en funciones libres `receivedPaymentsBaseQuery(db)`/`feeMembershipsQuery(db)` en `payment_history_dao.go`, reusadas tal cual por el DAO nuevo — sin duplicar texto de query. `ListReceivedAllAllSellers`/`ListAllFeeMemberships` no filtran por `seller_user_id` y además resuelven `trainer_id`/`trainer_name`/`trainer_surname` (nuevos campos nullable en `ReceivedPaymentRow`, vía `LEFT JOIN users s ON s.id = p.seller_user_id`).
- [x] 7.2 `AdminFinanceServiceInterface`/`adminFinanceService` nuevo (`admin_finance_service.go`). En vez de duplicar la agregación de `payment_history_service.go#GetReceivedSummary`, se extrajeron de ahí dos funciones puras reusadas por los dos services: `filterReceivedWindow` (filtra por ventana + mes más antiguo) y `aggregateReceivedWindow` (el loop de agregación completo, con dos campos nuevos agregados sin tocar el comportamiento existente: `teamTrainerID`/`trainerName`, para poder agrupar por entrenador después). `addPendingObligations` pasó de método (`sellerID int64`) a función libre que recibe `feePercent`+`memberships` ya resueltos — cada caller (el service por-entrenador y el global) resuelve sus propias memberships antes de llamarla. Verificado behavior-preserving: los 27 tests preexistentes de `payment_history_service_test.go` + los de `payment_obligations_service_test.go` quedaron en verde sin cambios tras el refactor.
- [x] 7.3 Un solo endpoint `GET /admin/finance/summary` — **no se construyó `GET /admin/finance/by-trainer` aparte**: decisión explícita del usuario (2026-12-19, "ambos niveles... una sola respuesta, no dos requests separados") de anidar `byTrainer[].teams[]` en la misma respuesta (`adminfinance.GlobalReceivedSummaryResponse`), reemplazando el texto original de esta tarea. Corrige la redacción original de 7.3.
- [x] 7.4 `TestAdminFinanceService_GetGlobalSummary_ConsistentWithPerTrainerSummary`: confirma que la porción de un entrenador dentro de `ByTrainer` del resumen global (gross/net/cantidad de equipos) coincide exactamente con lo que devuelve `GetReceivedSummary` llamado para ese entrenador solo, en el mismo período.

## 8. Versionado de ToS (reaceptación bloqueante)

- [x] 8.1 Tablas `tos_versions` (`version_label`, `content`, `published_by`, `published_at`) + `user_tos_acceptances` (`user_id`+`tos_version_id` con índice único, idempotente vía `ON CONFLICT DO NOTHING` — aceptar dos veces la misma versión no duplica fila ni falla).
- [x] 8.2 `AdminFinanceDaoInterface`-style: `TosVersionDaoInterface`/`TosServiceInterface`/`TosController` nuevos, dominio 100% propio. `POST /admin/tos-versions` (publicar), `GET /admin/tos-versions` (lista con `accepted_count`/`total_users` por versión embebido, sin N+1), `GET /admin/tos-versions/:id/acceptance-stats` (una versión sola). Las tres admin-only vía `IsPlatformAdmin` dentro del service (mismo criterio que Finanzas globales/Supervisión operativa: el check vive en el service, no en un middleware de ruta). Publicar deja audit log (`tos.version_published`); aceptar NO (no es una acción administrativa, según el spec).
- [x] 8.3 `GET /tos-versions/current` (versión vigente + `accepted` del usuario; `version: null, accepted: true` si todavía no se publicó ninguna) y `POST /tos-versions/:id/accept`, para CUALQUIER usuario autenticado — sin check de admin.
- [x] 8.4 **Conviven.** `tos_versions.content` es la fuente de verdad para la reaceptación bloqueante de usuarios ya logueados; `data/legal/terms-and-conditions.md` (frontend) sigue existiendo aparte para la vista previa del registro (usuario todavía sin sesión, sin ninguna versión contra la cual comparar) — no se tocó ese archivo ni `TermsModal`.
- [x] 8.5 Tests cubren el caso pedido: `TestTosService_GetCurrent_OldAcceptedVersionShowsNotAccepted` (aceptó v1, `/current` de la v2 da `accepted:false`) + `TestTosService_GetCurrent_AcceptedLatest`. `go build`/`go vet`/`go test ./...` en verde (incluye DAO tests contra Postgres real).

## 9. Soporte al usuario (v1)

- [ ] 9.1 Tablas `support_tickets` + `support_ticket_messages` (D7).
- [ ] 9.2 Endpoints: crear ticket (usuario común), listar/filtrar (admin), ver detalle + hilo, responder, cambiar estado, asignar a un admin.
- [ ] 9.3 Tests.

## 10. Segundo factor (TOTP) para el modo admin

- [x] 10.1 Tabla nueva `user_totp_secrets` (una fila por usuario) para el secreto TOTP, cifrado con `infrastructure/crypto` (D9).
- [x] 10.2 `POST /users/:id/totp/enroll` (genera secreto + URL `otpauth://`, no activa todavía). Self-only, igual que `ChangeStatus`/`ChangePassword`.
- [x] 10.3 `POST /users/:id/totp/verify` (primera vez: activa el secreto pendiente; con el secreto ya activo: valida el código para gatear la entrada al modo admin).
- [x] 10.4 Librería `pquerna/otp` para la validación — no reinventar el algoritmo.
- [x] 10.5 Tests: código válido activa/verifica, código inválido rechaza sin activar, un secreto ya activo no se reactiva, un re-enroll siempre vuelve a dejarlo pendiente, el secreto nunca se expone en texto plano en ninguna respuesta después del enroll inicial (las respuestas de `verify`/`status` solo devuelven `active: bool`).
- [x] 10.6 (no estaba en el plan original, agregado al implementar) `GET /users/:id/totp/status` self-only — el frontend lo necesita para decidir si interpone la pantalla de verificación o la de alta al entrar al modo admin.

## 11. Verificación y documentación

- [ ] 11.1 `go build ./...`, `go vet ./...`, `go test ./...` en verde.
- [ ] 11.2 Swagger regenerado para todos los endpoints nuevos.
- [ ] 11.3 Actualizar `docs/DEUDA_TECNICA_Y_PENDIENTES.md` (sacar la sección "Rol admin global (post-MVP)", ya no es deuda) y `docs/AUTH_MIGRATION.md` sección 10 (el role-gating ya no es una limitación conocida).
- [ ] 11.4 `openspec archive modulo-administrador-sistema` al mergear, sincronizando `openspec/specs/` (ver §6/§7 de este mismo repo sobre `/opsx-sync`).
