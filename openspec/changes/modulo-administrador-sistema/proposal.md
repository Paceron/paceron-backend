# Propuesta: Módulo de administración del sistema

## Why

El modelo de roles ya fue diseñado previendo un rol de plataforma que todavía no existe (`domains/dbs/role.go:7`: *"Ejemplo: corredor, entrenador, admin"*), y varias piezas del código tienen TODOs/deuda explícita esperándolo:

- `services/platform_setting_service.go:57-59`: `UpdateMarketplaceFee` tiene un TODO literal — *"cuando exista el rol de sistema admin, validar aquí... por ahora permite cualquier usuario autenticado para no bloquear desarrollo"*. Hoy **cualquier usuario logueado** puede cambiar la comisión de la plataforma.
- `docs/DEUDA_TECNICA_Y_PENDIENTES.md` ("Rol admin global (post-MVP)") y `docs/AUTH_MIGRATION.md` (sección 10) documentan que `GET/PUT /api/v1/roles`, `/api/v1/tiers`, `/api/v1/permissions`, `/api/v1/auth/permissions` y `/api/v1/platform-settings/marketplace-fee` solo exigen estar logueado, sin ningún chequeo de rol — re-auditado en `optimizaciones-y-seguridad-api` (2026-10-16) con la nota explícita: **"esperan el módulo admin, no se tapan ad-hoc"**.
- `domains/constants/error_code.go:14` ya reserva `ErrorCodeNotAppOwner = "NOT_APP_OWNER"` y `controllers/platform_setting_controller.go:109` ya lo mapea a `403` — el pipeline de error está listo, falta el chequeo real.
- El modelo de estado de cuenta (`domains/constants/user_status.go`: `active`/`inactive`/`pause`/`blocked`/`suspended`) ya se enforcea en login (`services/auth_service.go:143,229`), pero **ningún endpoint permite que un tercero lo cambie** — `PATCH /users/:id/status` es self-only, con un `403` explícito si `authUserID != userID` (`controllers/user_controller.go:164-171`). El modelo de moderación de cuentas existe; falta quién lo pueda accionar sobre la cuenta de otro.

El frontend (`paceron-frontend`) va a construir un panel de administración completo (gestión de usuarios, accesos/permisos por rol-plan, supervisión operativa, precios de planes, versionado de ToS, soporte al usuario, finanzas globales) — este change es la contraparte de backend, coordinada con la spec de diseño `paceron-frontend/docs/superpowers/specs/2026-12-19-system-admin-module-design.md`.

## Objetivo

1. Crear el rol `admin` reusando el modelo existente (`roles`/`user_roles`/`tiers`), sin tablas paralelas.
2. Cerrar el role-gating pendiente en los endpoints ya identificados como deuda técnica (roles/tiers/permissions/auth-permissions/platform-settings-fee), hoy abiertos a cualquier usuario logueado.
3. Abrir un camino administrativo para moderar cuentas de terceros (cambiar estado), sin debilitar el guard self-only que ya protege el endpoint actual.
4. Exponer los endpoints nuevos que el frontend necesita para cada submódulo (listado administrativo de usuarios, supervisión operativa, finanzas globales sin scope de un solo vendedor, versionado de ToS, soporte al usuario).
5. Dejar un audit trail persistente de toda acción administrativa — no existe ninguna infraestructura de este tipo hoy (el único precedente es el campo suelto `platform_settings.updated_by`).

## Alcance

- Rol `admin` nuevo en `roles`, otorgable/revocable vía `user_roles` con el mismo mecanismo que `assignRole`/`DELETE` de entrenador.
- Middleware/helper de autorización `RequireAdminRole` (o equivalente), aplicado a los endpoints de catálogo ya identificados como deuda (roles/tiers/permissions/auth-permissions/platform-settings-fee) y a todos los endpoints nuevos de este change.
- `IsAppOwner()` (o su reemplazo funcional) implementado y conectado en `platform_setting_service.go`, cerrando el TODO existente.
- Endpoint administrativo nuevo para cambiar el estado de la cuenta de un tercero, separado del `PATCH /users/:id/status` self-only actual (que no se toca).
- Endpoint de listado administrativo de usuarios (filtros: estado, rol, texto libre, paginado) — `/users/search` y el batch lookup actuales quedan igual, son para autocompletar, no para esto.
- `users.last_seen_at`, actualizado con throttle en requests autenticados — base de "supervisión operativa".
- Endpoint de finanzas globales: nuevo método DAO sin el `WHERE seller_user_id = ?` hardcodeado de `payment_history_dao.go:161-173`, reusando la lógica de agregación/neto ya existente en `payment_history_service.go`.
- Dominio nuevo: versionado de ToS (`tos_versions` + aceptación por usuario), **bloqueante** del lado del usuario común — endpoint para que CUALQUIER usuario (no solo admin) resuelva si tiene que (re)aceptar y acepte.
- Dominio nuevo: soporte al usuario (tickets + mensajes, v1 sin prioridades/SLA).
- Dominio nuevo: segundo factor (TOTP, RFC 6238) para entrar al modo admin del frontend — secreto por usuario cifrado server-side (mismo criterio que `infrastructure/crypto`, ya usado en `mp_connect_service.go`/`payment_service.go`), endpoints de alta y verificación. Decisión explícita del usuario (2026-12-19): nada de un proveedor de MFA hosteado con su propia marca — TOTP evita ese problema de raíz porque no hay ningún proveedor externo, solo un algoritmo estándar que cualquier app autenticadora ya instalada sabe generar.
- Tabla nueva `admin_audit_log` (actor, acción, entidad afectada, antes/después, timestamp), escrita en toda mutación administrativa de este change.
- DAO/service/controller/swagger/tests/documentación para todo lo de arriba, siguiendo la arquitectura en capas existente.

## No alcance

- Presencia en tiempo real vía WebSocket para "usuarios conectados ahora" — se resuelve con `last_seen_at` + ventana, no extendiendo `realtime/hub.go` a un registro global. Queda como posible iteración futura, no de este change.
- Prioridades, SLA, respuestas predefinidas o adjuntos en el módulo de soporte — v1 es: ticket + hilo de mensajes + estado + asignación.
- Modificar el `PATCH /users/:id/status` self-only existente — se agrega un endpoint administrativo nuevo en paralelo, no se toca el actual.
- Export masivo (CSV/PDF) de ningún listado nuevo.

## Métrica de éxito

- 0 endpoints de los ya identificados como deuda técnica (roles/tiers/permissions/auth-permissions/platform-settings-fee) responden 200 a un usuario sin rol `admin` tras este change.
- Toda fila nueva en `admin_audit_log` corresponde 1:1 a una mutación administrativa real (cambio de estado de usuario, otorgamiento/revocación de rol admin, edición de tier/permiso, publicación de ToS, cambio de estado de ticket) — ninguna mutación de las listadas queda sin registrar.
- El listado administrativo de usuarios devuelve estado de cuenta, roles asignados y fecha de alta — campos que `/users/search` y el batch lookup nunca expusieron a propósito.
- El resumen financiero global reproduce, sumado sobre TODOS los entrenadores, el mismo total que la suma manual de los resúmenes individuales de cada entrenador para un mismo período (verificación de consistencia del nuevo query sin scope).
