# competencias-nombre

## ADDED Requirements

### Requirement: Nombre opcional al crear una competencia

El sistema MUST aceptar `name` al crear una competencia, recortar sus espacios y
rechazar los que superen 60 caracteres.

#### Scenario: Nombre válido
- **WHEN** se crea una competencia con `name: " Desafío de diciembre "`
- **THEN** se guarda y se devuelve `"Desafío de diciembre"`

#### Scenario: Sin nombre
- **WHEN** se crea una competencia sin `name`, o con solo espacios
- **THEN** se crea igual y `name` se devuelve en `null`

#### Scenario: Nombre demasiado largo
- **WHEN** `name` tiene más de 60 caracteres
- **THEN** responde `400` y no crea nada

### Requirement: Avisos y trofeo con el nombre

El sistema MUST usar el nombre de la competencia en los avisos de aprobación, rechazo y
cierre, y en el nombre del trofeo del ganador. Si no tiene, MUST usar el texto genérico.

#### Scenario: Cierre de una competencia con nombre
- **WHEN** se cierra "Vuelta al parque"
- **THEN** el aviso dice "Vuelta al parque cerró y ya podés ver el resultado."
- **AND** el trofeo del ganador se llama "Vuelta al parque"
