# Propuesta: Nombre propio para las competencias

## Why

Una competencia no tiene nombre: el front arma un título con la métrica o el largo
del trazado. Dos competencias de la misma métrica solo se distinguen por la fecha, y
las notificaciones y el trofeo dicen "La competencia" o "Competencia 9".

El cambio se hace junto con el rediseño del front (`feature/paceron-redesign`), por eso
se escribe desde Claude Code.

## What Changes

- `competition` suma `name VARCHAR(60) NULL`. AutoMigrate agrega la columna; no hay
  backfill: las existentes quedan en NULL.
- `POST /teams/{id}/competitions` acepta `name`. Se recortan los espacios; más de 60
  caracteres responde `400`.
- El detalle y el listado devuelven `name` (`null` si no tiene).
- Los avisos de aprobación, rechazo y cierre, y el `source_name` del trofeo, usan el
  nombre. Sin nombre, conservan el texto anterior.

**No rompe la API.** `name` es opcional en el contrato porque hay versiones de la app
instaladas que no lo mandan. Quien lo exige es el formulario nuevo.

## Fuera de alcance

- Editar el nombre después de crear: hoy ninguna competencia se edita.
- Nombres únicos por equipo.
