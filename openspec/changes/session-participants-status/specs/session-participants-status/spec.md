# Spec Delta

## Purpose

Expone el estado batch de los participantes de una sesión en vivo para que un entrenador autorizado consulte en una sola respuesta el estado de cada corredor, su progreso de series y los eventos mínimos de feedback.

## ADDED Requirements

### Requirement: Endpoint batch autorizado para owner o entrenador

El sistema SHALL exponer `GET /api/v1/session-instances/{id}/participants-status` como endpoint autenticado. El caller MUST ser el owner del equipo de la sesión o un miembro no eliminado con rol efectivo `entrenador`. El rol efectivo conserva la convención de `EffectiveTeamRole`: una membresía con `status='inactive'` pero `deleted_at IS NULL` mantiene el rol, igual que en el acceso existente a instancias. Un corredor, un miembro común o un usuario ajeno MUST recibir `403`. Si la instancia no tiene asignación de calendario, o su grupo o equipo están soft-deleted, el sistema MUST responder `404`; `teams.status` no es un gate de acceso, consistente con el resto de las lecturas de instancias.

#### Scenario: Owner obtiene el estado batch

- **WHEN** el owner del equipo llama al endpoint para una sesión de su calendario
- **THEN** el sistema responde `200` con el estado de los participantes
- **AND** no se exige que el owner pertenezca al grupo

#### Scenario: Entrenador miembro obtiene el estado batch

- **WHEN** un miembro no eliminado con rol efectivo `entrenador` llama al endpoint para una sesión del equipo
- **THEN** el sistema responde `200` con el estado de los participantes

#### Scenario: Corredor no autorizado

- **WHEN** un miembro con rol `corredor` llama al endpoint
- **THEN** el sistema responde `403`

#### Scenario: Sesión sin asignación de calendario

- **WHEN** el caller autorizado consulta una instancia que no tiene asignación de calendario activa
- **THEN** el sistema responde `404`

### Requirement: Estado y progreso por atleta del roster

La respuesta SHALL incluir un elemento por cada miembro activo del grupo de la asignación, ordenados de forma ascendente por `athlete_user_id`. Cada elemento MUST contener `athlete_user_id` y `runner_session`. `runner_session` MUST ser `null` cuando el atleta no tiene estado de sesión y, cuando existe, MUST incluir `status`, `start_date`, `end_date` y `competition_id`. El progreso de series MUST derivarse de los eventos de feedback incluidos para ese atleta; la respuesta no MUST incluir un contador redundante. Los arrays MUST serializarse como `[]`, nunca como `null`.

#### Scenario: Atleta con sesión en curso

- **WHEN** un atleta del roster tiene un `runner_session` en `wip` y dos series registradas
- **THEN** su elemento incluye el estado `wip` y los timestamps
- **AND** la respuesta incluye los dos eventos de feedback correspondientes

#### Scenario: Atleta sin estado de sesión

- **WHEN** un atleta del roster todavía no inició la sesión
- **THEN** su elemento incluye `runner_session: null`
- **AND** sigue apareciendo en `participants`

#### Scenario: Roster vacío

- **WHEN** el grupo de la asignación no tiene miembros activos
- **THEN** la respuesta incluye `participants: []` y `feedback: []`

### Requirement: Eventos mínimos de feedback

La respuesta SHALL incluir un array `feedback` con un resumen de los feedbacks activos de la sesión de los atletas que pertenecen al roster, ordenado de forma determinista por `athlete_user_id`, `assigned_exercise_id`, `set_number` e `id`. Cada evento MUST incluir `id`, `assigned_session_id`, `assigned_exercise_id`, `athlete_user_id`, `set_number`, `completion_status`, `updated_at` y `ended_at`. `assigned_exercise_id` MUST ser el `exercise_instance_id` de la sesión, con la misma semántica que en el feedback actual. Este array MUST ser un resumen para la pantalla en vivo y no reemplaza el DTO completo de revisión, que sigue disponible en `GET /session-instances/{id}/feedback?athlete_user_id=...`. La respuesta MUST NOT incluir nombre, email, foto ni otros datos de perfil.

#### Scenario: Feed reconstruible con eventos mínimos

- **WHEN** la sesión tiene feedback de varios atletas
- **THEN** cada evento permite identificar atleta, ejercicio, serie, estado y momento de actualización
- **AND** la respuesta no contiene datos de perfil

#### Scenario: Revisión detallada existente

- **WHEN** el frontend necesita el DTO completo de revisión de un atleta
- **THEN** sigue usando el endpoint de feedback existente sin cambios

#### Scenario: Sin feedback

- **WHEN** la sesión no tiene feedback activo
- **THEN** el array `feedback` es `[]`

### Requirement: Costo de lectura independiente del tamaño del roster

El endpoint SHALL resolver la respuesta con un número constante de lecturas de base de datos, independientemente de la cantidad de atletas del roster. El sistema MUST NOT ejecutar una consulta por atleta para obtener `runner_session` ni feedback.

#### Scenario: Roster grande

- **WHEN** un entrenador consulta una sesión con 50 atletas
- **THEN** el número de consultas de la operación no crece con la cantidad de atletas

### Requirement: Compatibilidad con endpoints existentes

El nuevo endpoint MUST ser aditivo. El contrato y el comportamiento de `GET /session-instances/{id}/runner`, `GET /session-instances/{id}/feedback` y del resto de los endpoints existentes MUST permanecer sin cambios.

#### Scenario: Consulta individual existente

- **WHEN** un atleta consulta su propio estado con el endpoint existente
- **THEN** la respuesta y la autorización se mantienen iguales que antes de este cambio
