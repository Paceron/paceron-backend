## ADDED Requirements

### Requirement: Rol de administrador de plataforma

El sistema MUST modelar la administración de plataforma como un rol más (`admin`) dentro del esquema existente de `roles`/`user_roles`, sin una tabla o flag paralelo. El sistema MUST permitir que un usuario con rol `admin` otorgue o revoque ese mismo rol a otro usuario. El sistema MUST NOT permitir que un usuario se otorgue o revoque el rol `admin` a sí mismo.

#### Scenario: Otorgar el rol admin

- **WHEN** un usuario con rol `admin` otorga el rol `admin` a otro usuario
- **THEN** el sistema crea una fila `active` en `user_roles` para ese usuario y ese rol
- **AND** queda registrado en el audit trail

#### Scenario: Un admin no puede auto-otorgarse ni auto-revocarse

- **WHEN** un usuario con rol `admin` intenta otorgarse o revocarse el rol `admin` a sí mismo
- **THEN** el sistema responde `400` sin hacer ningún cambio

#### Scenario: Usuario sin rol admin

- **WHEN** un usuario sin rol `admin` intenta otorgar o revocar el rol `admin` a cualquier usuario
- **THEN** el sistema responde `403`

### Requirement: Autorización administrativa centralizada

El sistema MUST exigir el rol `admin` para toda operación de escritura sobre `roles`, `tiers`, `permissions` y `platform-settings/marketplace-fee`. El sistema MUST exigir el rol `admin` para todo endpoint nuevo de este change (gestión de usuarios, finanzas globales, supervisión operativa, ToS, soporte).

#### Scenario: Escritura sobre catálogo sin rol admin

- **WHEN** un usuario autenticado sin rol `admin` intenta un `PUT`/`POST`/`DELETE` sobre `/roles`, `/tiers`, `/permissions` o `/platform-settings/marketplace-fee`
- **THEN** el sistema responde `403` con `NOT_APP_OWNER`

#### Scenario: Escritura sobre catálogo con rol admin

- **WHEN** un usuario con rol `admin` hace la misma operación
- **THEN** el sistema la procesa normalmente

### Requirement: Moderación de cuentas de terceros

El sistema MUST exponer un camino administrativo para cambiar el estado de cuenta de cualquier usuario, separado del endpoint de autoservicio existente. El sistema MUST NOT modificar el comportamiento self-only del endpoint de autoservicio existente.

#### Scenario: Admin cambia el estado de un tercero

- **WHEN** un usuario con rol `admin` cambia el estado de la cuenta de otro usuario a `blocked` o `suspended`
- **THEN** el sistema actualiza el estado de ese usuario
- **AND** ese usuario no puede volver a loguearse mientras el estado no sea `active`
- **AND** queda registrado en el audit trail con el estado anterior y el nuevo

#### Scenario: El endpoint de autoservicio sigue siendo self-only

- **WHEN** cualquier usuario (admin o no) llama al endpoint de autoservicio existente sobre el `id` de otro usuario
- **THEN** el sistema sigue respondiendo `403`, igual que antes de este change

### Requirement: Listado administrativo de usuarios

El sistema MUST exponer un listado paginado de usuarios con filtros por estado de cuenta, rol asignado y texto libre, incluyendo estado de cuenta, roles asignados y fecha de alta en cada resultado — datos que el endpoint de búsqueda existente (`/users/search`) deliberadamente no expone.

#### Scenario: Filtrar por estado

- **WHEN** un admin pide el listado filtrando por estado `suspended`
- **THEN** el sistema devuelve solo usuarios con ese estado, paginados

### Requirement: Audit trail de acciones administrativas

El sistema MUST registrar en un audit trail persistente toda mutación realizada a través de un endpoint admin-only de este change: actor, acción, entidad afectada, estado anterior y nuevo cuando aplique, y fecha/hora.

#### Scenario: Toda mutación queda registrada

- **WHEN** un admin cambia el estado de un usuario, edita un tier, otorga el rol admin, publica una versión de ToS, o cambia el estado de un ticket de soporte
- **THEN** el sistema crea una fila nueva en el audit trail con el actor y la acción correspondiente

### Requirement: Supervisión operativa — usuarios activos

El sistema MUST registrar la última actividad de cada usuario autenticado y exponer un listado de usuarios activos dentro de una ventana de tiempo configurable.

#### Scenario: Usuario activo recientemente

- **WHEN** un usuario hizo una request autenticada hace menos de la ventana configurada (ej. 5 minutos)
- **THEN** ese usuario aparece en el listado de "usuarios conectados ahora"

#### Scenario: Usuario inactivo

- **WHEN** la última actividad de un usuario es anterior a la ventana configurada
- **THEN** ese usuario no aparece en el listado

### Requirement: Finanzas globales sin scope de un solo vendedor

El sistema MUST exponer un resumen financiero agregado sobre todos los cobros de `concept = team_subscription` de la plataforma, sin el filtro por vendedor que aplican los endpoints existentes de historial de pagos de un entrenador. El sistema MUST agrupar el resultado en dos niveles: por entrenador, y por equipo dentro de cada entrenador.

#### Scenario: Consistencia del total global

- **WHEN** se suma el resumen financiero global de un período
- **THEN** el total coincide con la suma de los resúmenes individuales de cada entrenador para ese mismo período

#### Scenario: Ambos niveles en una sola respuesta

- **WHEN** un admin pide el resumen financiero global
- **THEN** la respuesta trae el monto por entrenador
- **AND** cada entrenador trae anidado el monto de cada uno de sus equipos

### Requirement: Versionado de Términos y Condiciones con reaceptación bloqueante

El sistema MUST permitir publicar nuevas versiones de los Términos y Condiciones y consultar estadísticas de aceptación por versión. El sistema MUST exponer a cualquier usuario autenticado si aceptó la versión vigente, y MUST permitir que la acepte.

#### Scenario: Publicar una versión nueva

- **WHEN** un admin publica una versión nueva del ToS
- **THEN** el sistema la registra con fecha de publicación y autor
- **AND** queda disponible para consulta de estadísticas de aceptación (inicialmente 0 usuarios aceptados)

#### Scenario: Usuario con una versión vieja aceptada

- **WHEN** se publica una versión nueva del ToS
- **THEN** un usuario que había aceptado la versión anterior ve `accepted: false` al consultar la versión vigente
- **AND** pasa a `accepted: true` recién después de aceptar la nueva

### Requirement: Segundo factor (TOTP) para el modo admin

El sistema MUST soportar TOTP (RFC 6238) como segundo factor, sin depender de ningún proveedor externo. El sistema MUST cifrar el secreto de cada usuario. El sistema MUST NOT activar un secreto nuevo hasta que el usuario verifique un código válido contra él.

#### Scenario: Alta sin verificar

- **WHEN** un usuario genera un secreto TOTP nuevo pero todavía no envió ningún código
- **THEN** el secreto queda en estado pendiente, no activo

#### Scenario: Verificación exitosa activa el secreto

- **WHEN** el usuario envía un código válido contra un secreto pendiente
- **THEN** el secreto pasa a activo

#### Scenario: Código inválido

- **WHEN** se envía un código que no corresponde al secreto (pendiente o activo)
- **THEN** el sistema lo rechaza sin activar ni autorizar nada

### Requirement: Tickets de soporte al usuario

El sistema MUST permitir que un usuario cree un ticket de soporte y que un admin lo liste, filtre por estado, responda y cambie su estado (`open`/`in_progress`/`resolved`/`closed`).

#### Scenario: Ciclo de vida de un ticket

- **WHEN** un usuario crea un ticket
- **THEN** el ticket nace en estado `open`
- **AND** un admin puede asignárselo, responderlo y cerrarlo, quedando cada cambio de estado en el audit trail
