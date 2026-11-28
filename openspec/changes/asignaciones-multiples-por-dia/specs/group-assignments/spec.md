# Spec Delta

## Purpose

Define el modelo de asignaciones del calendario de un grupo y de las actividades de un día de un
plan del catálogo, pasando de uno-por-día/slot a N, direccionadas por id en vez de por fecha, sin
el valor `rest`, con horario opcional desacoplado de la presencialidad, y con el rechazo de
superposición presencial dentro del mismo grupo.

## ADDED Requirements

### Requirement: Un grupo SHALL admitir N asignaciones en una misma fecha

El calendario de un grupo SHALL dejar de exigir que exista como máximo una asignación por
`(group_id, date)`. Una fecha SHALL poder tener cero, una o varias asignaciones, de tipos
distintos.

#### Scenario: Tres asignaciones el mismo día

Dado un grupo sin ninguna asignación en una fecha, cuando se crean tres asignaciones distintas
para esa misma fecha, entonces las tres SHALL persistir con `id` propio y SHALL aparecer juntas
al listar el calendario de ese rango.

#### Scenario: El listado devuelve varias entradas por fecha

Dado un grupo con tres asignaciones en una misma fecha, cuando se consulta el calendario de ese
rango, entonces la respuesta SHALL incluir las tres entradas con esa misma fecha, ordenadas por
horario (las sin horario primero) y por `position` a igualdad de horario.

### Requirement: Las asignaciones SHALL direccionarse por id, no por fecha

Crear una asignación SHALL ser una operación independiente que no requiere que la fecha esté
vacía. Editar o borrar una asignación puntual SHALL identificarse por su propio `id`, no por la
fecha a la que pertenece. Vaciar una fecha completa SHALL seguir siendo una operación válida y
distinta de editar/borrar una asignación puntual.

#### Scenario: Crear no pisa lo que ya existe

Dado un grupo con dos asignaciones ya creadas en una fecha, cuando se crea una tercera asignación
para esa misma fecha, entonces las dos anteriores SHALL permanecer sin cambios y la nueva SHALL
sumarse con su propio `id`.

#### Scenario: Editar una no afecta a las demás

Dado un grupo con tres asignaciones en una misma fecha, cuando se edita una de ellas por su `id`,
entonces las otras dos SHALL permanecer sin cambios, con el mismo `id` y la misma `position`.

#### Scenario: Borrar una deja las demás intactas

Dado un grupo con tres asignaciones en una misma fecha, cuando se borra una de ellas por su `id`,
entonces las otras dos SHALL permanecer en el calendario sin cambios.

#### Scenario: Vaciar la fecha borra todas las asignaciones de ese día

Dado un grupo con varias asignaciones en una misma fecha, cuando se vacía esa fecha, entonces
todas las asignaciones de ese día SHALL eliminarse y ninguna otra fecha del grupo SHALL verse
afectada.

#### Scenario: Editar una asignación de otro grupo SHALL rechazarse

Dado un entrenador dueño de un grupo, cuando intenta editar una asignación que pertenece a un
grupo que no administra, entonces la operación SHALL rechazarse como no autorizada.

#### Scenario: Editar o borrar un id inexistente SHALL rechazarse

Cuando se intenta editar o borrar una asignación cuyo `id` no existe, entonces la operación SHALL
rechazarse como recurso no encontrado.

### Requirement: El valor `rest` SHALL eliminarse como tipo de asignación y de actividad de plan

Ni una asignación de calendario de grupo ni una actividad de un día de plan SHALL admitir el tipo
`rest`. Un día o un slot sin ninguna fila asociada SHALL ser la única representación válida de un
día de descanso.

#### Scenario: Crear con `kind='rest'` SHALL rechazarse

Cuando se intenta crear una asignación o una actividad de plan con `kind: "rest"`, entonces la
operación SHALL rechazarse por validación.

#### Scenario: Un día sin asignaciones es un día de descanso

Dado un grupo, cuando se consulta una fecha sin ninguna asignación creada, entonces el calendario
SHALL devolver esa fecha sin entradas, sin que exista ninguna fila que la represente como
"descanso".

### Requirement: Un día de un plan del catálogo SHALL admitir N actividades

Un `sequence_no` de un plan SHALL dejar de ser único: SHALL poder tener cero, una o varias
actividades asociadas, cada una con su propio `position` dentro del slot.

#### Scenario: Dos actividades en el mismo `sequence_no`

Dado un plan sin actividades en un `sequence_no`, cuando se crean dos actividades para ese mismo
`sequence_no`, entonces las dos SHALL persistir y SHALL leerse juntas al consultar el plan.

#### Scenario: `sequence_no` con huecos

Dado un plan con `day_count` mayor que la cantidad de `sequence_no` usados, cuando se consulta el
plan, entonces los `sequence_no` sin actividades SHALL devolverse sin filas (lista vacía u
omitidos, equivalentes por contrato), y el plan SHALL seguir reportando el `day_count` original.

### Requirement: `training_plans.day_count` SHALL ser autoritativo y no derivado de las filas

La cantidad de días de un plan SHALL almacenarse explícitamente y SHALL ser la que el cliente
mandó al crear o editar el plan, validada en el rango `2..31`. SHALL NOT derivarse del máximo
`sequence_no` presente entre las actividades.

#### Scenario: Vaciar el último día no acorta el plan

Dado un plan con `day_count: 7` y actividades solo hasta `sequence_no: 5`, cuando se consulta el
plan, entonces `day_count` SHALL seguir siendo `7`, no `5`.

#### Scenario: `day_count` fuera de rango SHALL rechazarse

Cuando se crea o edita un plan con `day_count` menor que `2` o mayor que `31`, entonces la
operación SHALL rechazarse por validación.

#### Scenario: Un `sequence_no` mayor que `day_count` SHALL rechazarse

Cuando se manda una actividad con `sequence_no` mayor que el `day_count` del plan, entonces la
operación SHALL rechazarse por validación.

### Requirement: El horario SHALL ser válido para cualquier tipo de asignación y cualquier presencialidad

`time_from`/`time_to` SHALL poder especificarse en una asignación sin importar su `kind` ni el
valor de `is_presencial`. `is_presencial` SHALL NOT estar restringido a un `kind` en particular.

#### Scenario: Asíncrona con ventana horaria

Dado `kind: "training"` e `is_presencial: false`, cuando se crea una asignación con `time_from` y
`time_to` dentro del mismo día, entonces la asignación SHALL persistir con esa ventana.

#### Scenario: Actividad presencial que no es un entrenamiento

Dado `kind: "other"` e `is_presencial: true`, cuando se crea la asignación con horario y
ubicación, entonces SHALL persistir igual que una presencial de tipo `training`.

#### Scenario: Solo uno de los dos horarios SHALL rechazarse

Cuando se manda `time_from` sin `time_to`, o `time_to` sin `time_from`, entonces la operación
SHALL rechazarse por validación.

#### Scenario: El horario invertido o igual SHALL rechazarse

Cuando `time_to` no es estrictamente posterior a `time_from`, entonces la operación SHALL
rechazarse por validación.

#### Scenario: Presencial sin horario SHALL rechazarse

Cuando `is_presencial: true` y falta `time_from` o `time_to`, entonces la operación SHALL
rechazarse por validación.

#### Scenario: Presencial sin ubicación SHALL rechazarse

Cuando `is_presencial: true` y falta `location`, entonces la operación SHALL rechazarse por
validación.

#### Scenario: Asíncrona sin ventana es válida

Cuando una asignación no es presencial y no manda `time_from` ni `time_to`, entonces SHALL
persistir como una asignación sin horario.

### Requirement: Dos asignaciones presenciales del mismo grupo y fecha SHALL NOT superponerse en horario

Dentro de un mismo grupo y una misma fecha, si dos asignaciones tienen `is_presencial: true`, sus
ventanas horarias SHALL NOT superponerse. La comparación SHALL usar intervalos medio abiertos
`[time_from, time_to)`. Una asignación con `kind: "cancelled"` SHALL NOT participar de esta
validación, ni como origen ni como víctima. El rechazo SHALL aplicarse sin importar si las
asignaciones involucradas son del mismo `kind` o de tipos distintos.

#### Scenario: Dos presenciales que se superponen SHALL rechazarse

Dado un grupo con una asignación presencial `18:00–19:30` en una fecha, cuando se intenta crear
otra asignación presencial `18:30–19:30` del mismo grupo y fecha, entonces la operación SHALL
rechazarse con un error que identifica el conflicto.

#### Scenario: Bordes que se tocan no colisionan

Dado un grupo con una asignación presencial `18:00–19:00` en una fecha, cuando se crea otra
presencial `19:00–20:00` del mismo grupo y fecha, entonces ambas SHALL persistir.

#### Scenario: Una ventana contenida en otra SHALL rechazarse

Dado un grupo con una asignación presencial `08:00–12:00` en una fecha, cuando se intenta crear
otra presencial `09:00–10:00` del mismo grupo y fecha, entonces la operación SHALL rechazarse.

#### Scenario: Editar una presencial sin tocar su horario no colisiona consigo misma

Dado un grupo con una asignación presencial ya creada, cuando se edita esa misma asignación
cambiando un campo que no es el horario, entonces la operación SHALL aceptarse sin reportar
colisión contra sí misma.

#### Scenario: Una asíncrona nunca colisiona

Dado un grupo con una asignación presencial `18:00–19:30` en una fecha, cuando se crea una
asignación no presencial `18:00–19:00` del mismo grupo y fecha, entonces ambas SHALL persistir
sin rechazo.

#### Scenario: Una asignación cancelada no bloquea ni es bloqueada

Dado un grupo con una asignación cancelada que ocupaba un horario presencial, cuando se crea una
nueva asignación presencial del mismo grupo y fecha que se superpone con ese horario, entonces la
operación SHALL aceptarse.

#### Scenario: El tipo de actividad no exime de la colisión

Dado un grupo con una actividad presencial de tipo `other` en una fecha y horario, cuando se
intenta crear un entrenamiento presencial del mismo grupo y fecha que se superpone con ese
horario, entonces la operación SHALL rechazarse.

#### Scenario: Una operación de lote con un conflicto no escribe ninguna fecha

Dado un lote de varias fechas donde al menos una produce una colisión presencial intra-grupo,
cuando se ejecuta el lote, entonces ninguna de las fechas del lote SHALL escribirse y la respuesta
SHALL listar todas las fechas conflictivas.

### Requirement: El corredor SHALL recibir un aviso de lectura ante colisiones presenciales entre sus grupos

Cuando un corredor es miembro de dos grupos de dueños distintos que tienen asignaciones
presenciales superpuestas en horario, la consulta de su calendario agregado SHALL informar la
colisión en cada asignación afectada, sin rechazar la consulta ni bloquear ninguna escritura.

#### Scenario: Colisión entre grupos de dueños distintos

Dado un corredor miembro de dos grupos de equipos distintos con presenciales que se superponen en
la misma fecha, cuando consulta su calendario agregado, entonces ambas asignaciones SHALL incluir
la información de la colisión.

#### Scenario: Sin superposición no hay aviso

Dado un corredor sin ninguna superposición entre sus grupos, cuando consulta su calendario
agregado, entonces ninguna asignación SHALL incluir información de colisión.

#### Scenario: El aviso nunca bloquea la lectura

Dado un corredor con asignaciones que colisionan entre grupos, cuando consulta su calendario
agregado, entonces la consulta SHALL responder con éxito, nunca con un error de conflicto.

#### Scenario: Dos presenciales del mismo grupo no generan este aviso

Dado que dos presenciales del mismo grupo no pueden superponerse por la validación de escritura,
cuando se consulta el calendario agregado de un corredor de ese grupo, entonces no SHALL
reportarse colisión entre dos asignaciones del mismo grupo.

### Requirement: Las operaciones de lote y de lote-inverso SHALL ser aditivas, no destructivas

Una operación de lote sobre varias fechas SHALL agregar una asignación a cada fecha listada, sin
eliminar ni modificar las asignaciones que ya existían en esas fechas. Reemplazar el contenido de
un conjunto de fechas SHALL requerir una operación explícita de vaciado seguida de una de carga.

#### Scenario: El lote agrega sin pisar

Dado un grupo con dos asignaciones ya existentes en una fecha, cuando se ejecuta una operación de
lote que incluye esa fecha, entonces las dos asignaciones existentes SHALL permanecer sin cambios
y la nueva del lote SHALL sumarse.

### Requirement: El estampado de un plan con reemplazo forzado SHALL vaciar y reescribir el día, no fusionar

Cuando el estampado de un plan se ejecuta con reemplazo forzado sobre una fecha que ya tiene
contenido, el día SHALL vaciarse por completo antes de escribir las actividades del plan para esa
fecha. Un `sequence_no` del plan sin actividades SHALL NOT contarse como conflicto al estampar sin
forzar, y SHALL NOT vaciar la fecha correspondiente del grupo al estampar con reemplazo forzado.

#### Scenario: Reemplazo forzado vacía y reescribe

Dado un grupo con dos asignaciones propias en una fecha que el plan también cubre, cuando se
estampa ese plan con reemplazo forzado, entonces las dos asignaciones propias SHALL eliminarse y
el día SHALL quedar solo con las actividades del plan.

#### Scenario: Sin reemplazo forzado, una fecha con contenido es un conflicto

Dado un grupo con al menos una asignación en una fecha que el plan también cubre, cuando se
estampa ese plan sin reemplazo forzado, entonces la operación SHALL rechazarse identificando esa
fecha como conflicto.

#### Scenario: Un día vacío del plan no toca el grupo

Dado un plan cuyo `sequence_no` correspondiente a una fecha no tiene actividades, cuando se
estampa ese plan con reemplazo forzado, entonces el contenido que el grupo ya tenía en esa fecha
SHALL permanecer intacto, y esa fecha SHALL NOT contarse como conflicto al estampar sin forzar.

### Requirement: Las asignaciones sin horario SHALL ordenarse antes que las que sí tienen horario

Al listar las asignaciones de una fecha o al determinar la próxima sesión de un grupo o de un
corredor, las asignaciones sin `time_from` SHALL considerarse anteriores a cualquier asignación
con horario del mismo día.

#### Scenario: La sin horario es la próxima sesión

Dado un día con una asignación sin horario y otra con horario `18:00`, cuando se determina cuál
es la próxima sesión, entonces la asignación sin horario SHALL elegirse.

#### Scenario: Entre dos presenciales del mismo día, gana la de horario menor

Dado un día con dos asignaciones presenciales en horarios distintos, cuando se determina cuál es
la próxima sesión presencial, entonces la de `time_from` menor SHALL elegirse.
