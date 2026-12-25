# Diseño: Módulo de administración del sistema

## Context

Relevado en develop el 2026-12-19:

- **Modelo de roles ya genérico.** `domains/dbs/role.go` (tabla `roles`: id, name único, description), `domains/dbs/user_role.go` (tabla `user_roles`: user_id + role_id + tier_id + status active/inactive + date_since/date_to, mismo mecanismo que activa entrenador hoy), `domains/dbs/tier.go` (tabla `tiers`: tiers por rol con `Hierarchy` y `PaymentRequired`/`TierAmount`). Un rol `admin` nuevo encaja sin ninguna tabla paralela.
- **Permisos hoy son planos, sin jerarquía de scopes.** `domains/dbs/permission.go` (tabla `permissions`: solo `name` string + `description`, sin separar recurso/acción), `domains/dbs/tier_permission.go` (many-to-many tier↔permission). `services/tier_permission_service.go:45-51` (`tierBelongsToProtectedRole`) ya blinda el tier base de corredor contra asignación de permisos, resolviendo el Role por `RoleID` (no por el `RoleName` denormalizado, que podría estar desactualizado).
- **El TODO de `platform_setting_service.go`.** Líneas 57-59: comentario explícito de que el check real es `if !user.IsAppOwner() { ... }`, hoy comentado. El error code `NOT_APP_OWNER` (`domains/constants/error_code.go:14`) y su mapeo a `403` en el controller (`controllers/platform_setting_controller.go:109`) ya existen — conectar el chequeo real no toca el controller.
- **Estado de cuenta ya modelado, pero self-only.** `domains/constants/user_status.go`: `active`, `inactive`, `pause`, `blocked`, `suspended`. Enforced en login (`services/auth_service.go:143,229`: cualquier status ≠ `active` rechaza el login). `controllers/user_controller.go:152-171` (`PATCH /users/:id/status`): el controller compara `authUserID != userID` y devuelve `403` explícito — es una restricción deliberada del endpoint actual, no un bug. El change `agregar-status-usuario-y-modificaciones` (ya mergeado) es el origen de este modelo.
- **No hay presence tracking reusable.** `realtime/hub.go` (`Hub`, líneas 80-163) es un registro **channel → set de clients**, en memoria, sin índice global de "todos los userID conectados" — solo permite `Count(channel)` de un canal puntual (ej. `session:{id}`), pensado para mensajería en vivo durante un entrenamiento. `realtime/connection.go` guarda `userID` por cliente pero no hay mapa inverso global. No hay columna `last_seen_at`/`last_login_at` en `users` hoy.
- **Pagos: el scope de un solo vendedor está en el DAO, no en el service.** `daos/payment_history_dao.go:161-173` (`receivedBaseQuery`): TODA consulta de cobros recibidos lleva `WHERE p.seller_user_id = ? AND p.concept = ?` hardcodeado en la base query — `ListReceived`, `ListReceivedBetween`, `ListReceivedAll`, `EarliestReceivedAt` dependen de ella. La agregación por equipo/mes y el cálculo de neto/comisión en `services/payment_history_service.go` (`byTeam` líneas 182-265, `feePercentOf` línea 313, `knownNet` línea 320) son funciones puras sobre filas ya traídas — reusables sin cambios si se les da un dataset sin el filtro de seller. La comisión global (`marketplace_fee_percent`, `platform_settings`, default 5.0) ya es plataforma-wide, no por equipo.
- **ToS: confirmado que no existe nada.** Sin tabla, servicio, endpoint ni mención real de Términos y Condiciones/versionado/aceptación en todo el repo (dos rondas de grep sobre `.go`/`.md`, todos los hits fueron falsos positivos de substring).
- **Soporte al usuario: confirmado que no existe nada.** Sin tabla, DAO, service ni controller de tickets/mensajes de soporte/contacto/reportes. Lo más cercano conceptualmente (`invitation`/`joinrequest`) es un flujo de negocio distinto, sin patrón de estados de ticket para copiar.
- **Auditoría: confirmado que no existe nada persistente.** `infrastructure/customlogger` escribe a stdout (logging operacional efímero, no consultable como historial). El único precedente de "quién hizo este cambio" a nivel de dato persistido es `platform_settings.UpdatedBy *int64` (`domains/dbs/platform_setting.go:12`) — un campo suelto, sin historial de cambios anteriores ni motivo.

## Decisions

### D1. El rol `admin` se otorga con el mecanismo existente, sin modelo paralelo

Una fila nueva en `roles` (`name = 'admin'`), asignada vía `user_roles` — mismo flujo que `POST/DELETE /users/:id/entrenador-role`. No se agrega un campo `is_admin` booleano en `users` ni ninguna tabla de roles de plataforma separada: el modelo ya soporta N roles por usuario, y moderación de plataforma es conceptualmente un rol más, solo que no forma parte del toggle `activeRole` del frontend (eso es una decisión de UI, no de datos — el backend no necesita saberlo).

**Alternativa descartada**: un flag `IsAppOwner()` real como método de `User` resolviendo contra un ID hardcodeado (lo que insinúa el nombre del método ya reservado) — se descarta porque no escala a "varios administradores" y no se integra con el modelo de roles/auditoría que ya existe. Se mantiene el NOMBRE del error code (`NOT_APP_OWNER`) por compatibilidad con lo ya cableado en el controller, pero el chequeo real resuelve contra el rol `admin` vía `user_roles`, no contra un owner hardcodeado.

### D2. Role-gating retroactivo en los endpoints ya identificados como deuda

`GET/PUT /roles`, `/tiers`, `/permissions`, `/auth/permissions`, `/platform-settings/marketplace-fee` (GET y PUT) pasan a exigir el rol `admin` para las operaciones de **escritura** (PUT/mutaciones) — las de lectura (GET) se evalúan caso por caso en tasks (algunas pueden necesitar seguir abiertas para que el frontend resuelva nombres de tier/rol en pantallas no administrativas, ej. "Mi Perfil" mostrando el tier actual). No se improvisa un check ad-hoc por endpoint: se centraliza en un middleware/helper reusable (`RequireAdminRole` o equivalente, mismo patrón de capas que ya usa el resto del repo — Controllers → Delegates → Services).

**Implementado (sección 4 de tasks.md):** `RequireAdminRole(roleDao, userRoleDao) gin.HandlerFunc` en `app/middleware.go`, construido una vez en `app.go` (`app.requireAdminRole`) y aplicado por ruta en `url_mappings.go` a las mutaciones de `/roles`, `/tiers`, `/tiers/:id/permissions` y `/permissions` — un middleware, no un chequeo agregado dentro de los 4 services CRUD (`RoleService`/`TierService`/`PermissionService`/`TierPermissionService`): esos services ya tenían ~3800 líneas de tests contra su constructor actual, y cambiarles la firma para sumar `roleDao`/`userRoleDao`/`actorID` no aportaba nada que el middleware no resuelva igual, sin tocar ese código estable. **`GET /auth/permissions` NO se gatea** — a diferencia de lo que sugiere la lista de endpoints de arriba, es una consulta self-service (cada usuario consulta sus propios roles) de la que depende toda la app (incluido `hasPlatformAdminRole` en los shells) — gatearla admin-only habría roto la resolución de roles para cualquier usuario no-admin.

### D3. Moderación de cuenta de terceros: endpoint nuevo, no se toca el existente

`PATCH /users/:id/status` queda exactamente como está (self-only, 403 si `authUserID != userID`) — es una pieza ya probada y con su propio contrato documentado. Se agrega un endpoint administrativo **paralelo** (ej. `PATCH /admin/users/:id/status`) que sí permite moderar la cuenta de un tercero, protegido por `RequireAdminRole`, y que escribe en `admin_audit_log`. Mantener los dos caminos separados evita que un cambio de autorización en el endpoint de autoservicio introduzca una regresión de seguridad ahí.

### D4. Supervisión operativa: `last_seen_at` con ventana, no presencia real por WebSocket

Columna nueva `users.last_seen_at`, actualizada con throttle (ej. máximo una escritura por usuario por minuto, para no agregar una escritura en cada request autenticado) desde el middleware de auth ya existente. "Conectado ahora" = `last_seen_at` dentro de una ventana configurable (candidato: 5 minutos). Se descarta extender `realtime/hub.go` a un registro global de presencia por ser un cambio de arquitectura mayor (hoy es por canal, pensado para sesiones de entrenamiento puntuales) fuera de proporción para lo que pide el módulo — si en el futuro se necesita presencia real (ej. "typing now"), es su propio change.

Para "sesiones de entrenamiento en vivo activas ahora" (dato para el panel principal del admin), se extiende `Hub` con un método de **enumeración** de canales activos (hoy solo expone `Count(channel)` puntual) — cambio menor, acotado, sin tocar el modelo de conexión.

### D5. Audit trail: tabla nueva `admin_audit_log`

Columnas candidatas: `id`, `actor_user_id`, `action` (string, ej. `"user.status_changed"`, `"role.admin_granted"`, `"tier.updated"`, `"tos.published"`, `"ticket.closed"`), `entity_type`, `entity_id`, `before` (jsonb, nullable), `after` (jsonb, nullable), `created_at`. Se escribe en cada mutación de este change (D2, D3, y las de ToS/soporte/tiers más abajo) desde el service correspondiente, no desde el controller — mismo patrón de capas que el resto del repo. No se reusa ni se extiende `platform_settings.updated_by`: ese campo queda igual, es un precedente conceptual, no la implementación final.

### D6. Versionado de ToS: dominio nuevo

Tablas nuevas: `tos_versions` (id, version_label, content o referencia a dónde vive el contenido, published_at, published_by) y `user_tos_acceptances` (user_id, tos_version_id, accepted_at). El contenido del ToS en sí puede seguir viviendo como texto/markdown gestionado desde este módulo (reemplazando al archivo estático del frontend como fuente de verdad, o conviviendo con él — a definir en tasks si el frontend sigue bundleando una copia local para el caso sin conexión, o pasa a pedirlo siempre al backend).

**Reaceptación bloqueante (decisión del usuario, 2026-12-19).** `GET /tos-versions/current` (no admin-only, cualquier usuario autenticado) devuelve la versión vigente y si el usuario ya la aceptó; `POST /tos-versions/{id}/accept` registra la aceptación. El frontend bloquea TODA la app (ninguna pantalla autenticada, ni siquiera el modo admin) hasta que el usuario acepte — no hay "recordar más tarde". No hace falta nada más de este lado: el bloqueo en sí es responsabilidad del frontend (ver su spec, sección "Versionado de Términos y Condiciones"), el backend solo necesita exponer el estado y aceptar.

### D9. Segundo factor (TOTP) para el modo admin del frontend

Decisión del usuario (2026-12-19): 2FA de la menor fricción posible, pero **sin ningún proveedor externo con marca propia visible** — descarta de raíz cualquier MFA-as-a-service hosteado (Auth0 Guard, Duo, Twilio Verify), que típicamente redirige a una pantalla ajena (mismo problema ya documentado con el OAuth de Mercado Pago, que tampoco se puede hacer en WebView). TOTP (RFC 6238) resuelve esto de raíz: no hay ningún proveedor que mostrar, el algoritmo es estándar y cualquier app autenticadora que el usuario ya tenga instalada (Google Authenticator, Authy, 1Password, etc.) lo genera sin conexión a ningún servicio nuestro.

- Columna/tabla nueva para el secreto TOTP por usuario, **cifrado** con el mismo mecanismo ya usado en `mp_connect_service.go`/`payment_service.go` (`infrastructure/crypto`) — nunca en texto plano.
- `POST /users/:id/totp/enroll`: genera el secreto, lo devuelve para armar el QR del lado del frontend (o devuelve directamente la URL `otpauth://` estándar), **no lo activa todavía**.
- `POST /users/:id/totp/verify`: valida un código contra el secreto pendiente y recién ahí lo marca activo (para no dejar a un usuario con 2FA "medio configurado" si no llegó a probarlo).
- Un segundo uso del mismo endpoint `verify` (o uno separado, a definir en tasks), ya con el secreto activo, es el que gatea la entrada al modo admin del frontend — librería estándar de Go para la validación (ej. `pquerna/otp`), sin reinventar el algoritmo.

### D7. Soporte al usuario: dominio nuevo, v1 acotado

Tablas nuevas: `support_tickets` (id, user_id, subject, status enum `open`/`in_progress`/`resolved`/`closed`, assigned_admin_id nullable, created_at, updated_at) y `support_ticket_messages` (id, ticket_id, author_user_id, body, created_at). Sin prioridad, sin SLA, sin adjuntos en v1 (ver proposal.md "No alcance") — agregar esos campos después es un ALTER TABLE aditivo, no rompe nada de lo construido acá.

### D8. Finanzas globales: DAO nuevo sin scope de seller

Nuevo método en `payment_history_dao.go` (ej. `ListReceivedAllSellers`/`ListReceivedBetweenAllSellers`) que remueve el `AND p.seller_user_id = ?` de `receivedBaseQuery`, dejando `AND p.concept = ?` — reusa el resto de la query tal cual. El service nuevo (o una rama del existente) pasa el dataset ampliado a las MISMAS funciones puras de agregación (`byTeam`, `feePercentOf`, `knownNet`) que ya existen, sin reescribirlas.

**Agrupación: ambos niveles (decisión del usuario, 2026-12-19).** La respuesta agrega primero por entrenador y anida sus equipos adentro (`byTrainer: [{trainerId, trainerName, amount, teams: [{teamId, teamName, amount}]}]`) — una sola consulta/respuesta, no dos requests separados para "por entrenador" y "por equipo". `byTeam` (agrupación plana existente) se puede derivar del mismo dataset sin otra query a la base si algún consumidor la sigue necesitando suelta.
