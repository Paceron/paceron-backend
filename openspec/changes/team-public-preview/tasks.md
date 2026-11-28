## 1. DTOs

- [x] 1.1 `domains/team/team_preview.go`: `TeamPreviewMember` (sin email/rol/estado) y `TeamPreviewResponse` (team + groups + members)

## 2. DAO

- [x] 2.1 `TeamUserDaoInterface.FindActiveByTeamID`: `deleted_at IS NULL AND status = 'active'`, sin filtrar `subscription_status` (preserva `first_payment_pending`)
- [x] 2.2 `FindByTeamID` (roster member-only) queda sin cambios
- [x] 2.3 Test de DAO: activo + pending incluidos; inactivo y soft-deleted excluidos

## 3. Service

- [x] 3.1 `TeamUserServiceInterface.GetPublicRoster(teamID, groupIDs)`: usa `FindActiveByTeamID`, `group_ids` activos deduplicados y ordenados, perfiles resueltos con `userDao.FindByIDs`
- [x] 3.2 Tests del roster: mapeo de campos públicos, foto, `joined_at`, grupos vacíos, roster vacío (`[]`, no `null`), no filtración de email en JSON, errores de cada DAO
- [x] 3.3 Test de solo activos (incluye `first_payment_pending`, excluye inactivo/eliminado)
- [x] 3.4 Test de conteo constante de queries (2 miembros vs 7 miembros → 3 queries del roster)

## 4. Delegate

- [x] 4.1 `TeamDelegate.GetPublicPreview`: corta con `"equipo no encontrado"` si `!teamResp.Visible`, antes de leer grupos o roster
- [x] 4.2 Compone `teamSvc.GetByID` + `groupSvc.GetAll(teamID, nil)` (solo si `show_groups_to_runners`) + `teamUserSvc.GetPublicRoster` pasando los IDs de grupo ya resueltos
- [x] 4.3 Con `show_groups_to_runners=false`: `groups=[]`, `groupIDs` vacío y no se leen grupos; se normalizan `groups`/`members` a `[]` aunque los services devuelvan `nil`
- [x] 4.4 `NewTeamDelegate` recibe `TeamUserServiceInterface`; wiring actualizado en `app.go`
- [x] 4.5 Tests del delegate: composición, equipo inexistente, equipo no visible, flag de grupos apagado, slices vacíos serializados como `[]`, error de grupos, error de roster

## 5. Controller y ruta

- [x] 5.1 `TeamController.GetPublicPreview` con mapeo `400`/`404`/`500`
- [x] 5.2 Ruta autenticada `GET /api/v1/teams/:id/preview` en `url_mappings.go`
- [x] 5.3 Tests del controller: no-miembro `200`, ID inválido `400`, no encontrado `404`, error interno `500`, JSON sin email/rol/estado, `groups`/`members` vacíos como `[]`

## 6. No regresión

- [x] 6.1 Tests existentes de `GET /teams/{id}/users` (no-miembro `403`, miembro `200`) siguen verdes sin cambios de contrato
- [x] 6.2 `GET /groups?team_id&user_id` sin cambios de autorización ni de respuesta

## 7. Documentación

- [x] 7.1 Swagger regenerado con el endpoint y los DTOs nuevos (`cmd/api/docs`, package `docs`)
- [x] 7.2 Spec delta `team-public-preview` validada con `openspec validate --strict`

## 8. Verificación

- [x] 8.1 `gofmt`, `go vet ./...`, `go build ./...`
- [x] 8.2 `TEST_DB_* go test -count=1 ./...`
- [x] 8.3 Coverage CI-equivalente: gate `go-test-coverage` **PASS** con `89.8%` (umbral 85% sin cambios) al excluir `cmd/api/scripts/` por ser tooling; `git diff --check` sin errores
