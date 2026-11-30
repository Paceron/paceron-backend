package daos

import (
	"fmt"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"simple-arq-golang/cmd/api/domains/constants"
	"simple-arq-golang/cmd/api/domains/dbs"
)

type GroupAssignmentDaoInterface interface {
	// GetByID devuelve la asignación por su id — la forma en que el servicio
	// direcciona UNA de las N que puede tener un (group_id, date). nil, nil
	// cuando el id no existe (el 404 lo decide el servicio, no un error de DB).
	GetByID(ctx *gin.Context, id int64) (*dbs.GroupAssignment, error)
	// MaxPosition devuelve la position más alta usada en ese (group_id, date),
	// o 0 si el día está vacío: el POST escribe MaxPosition+1.
	MaxPosition(ctx *gin.Context, groupID int64, date time.Time) (int, error)
	// UpdateByID reescribe el contenido de UNA asignación ya existente
	// (row.ID) con la misma limpieza presencial Gap-26 que hacía el viejo
	// Upsert en su rama de UPDATE.
	UpdateByID(ctx *gin.Context, row *dbs.GroupAssignment) error
	// DeleteByID borra UNA asignación (sin soft-delete, igual que Delete).
	DeleteByID(ctx *gin.Context, id int64) error
	// FindByGroupAndDate devuelve la PRIMERA asignación de ese día. Con N por
	// fecha ya no identifica "el día": sirve para preguntar si el día tiene
	// contenido (conflicto del stamp, guard de día cerrado), no para
	// direccionar una asignación — eso es GetByID.
	FindByGroupAndDate(ctx *gin.Context, groupID int64, date time.Time) (*dbs.GroupAssignment, error)
	// FindByGroupAndDates trae los días existentes para las fechas indicadas
	// en UN solo query (design.md D7, bulk-clear). Espejo en lote de
	// FindByGroupAndDate: devuelve solo las fechas con fila (las ausentes ni
	// aparecen). Sin fechas no toca la DB.
	FindByGroupAndDates(ctx *gin.Context, groupID int64, dates []time.Time) ([]dbs.GroupAssignment, error)
	FindByGroupAndRange(ctx *gin.Context, groupID int64, from, to time.Time) ([]dbs.GroupAssignment, error)
	// FindPresencialForGroupsInRange devuelve los días presenciales (is_presencial
	// = true, cualquier kind salvo cancelled) de los grupos indicados en las
	// fechas indicadas (base de la detección de colisiones presenciales,
	// design.md D3/D5).
	FindPresencialForGroupsInRange(ctx *gin.Context, groupIDs []int64, dates []time.Time) ([]dbs.GroupAssignment, error)
	// FindForGroupsInRange devuelve todos los días de calendario de los
	// grupos indicados en el rango de fechas, ordenados por fecha (base del
	// calendario agregado, design.md D8).
	FindForGroupsInRange(ctx *gin.Context, groupIDs []int64, from, to time.Time) ([]dbs.GroupAssignment, error)
	Delete(ctx *gin.Context, groupID int64, date time.Time) error
	DeleteByDates(ctx *gin.Context, groupID int64, dates []time.Time) error
	// FindNextForGroupsByKind devuelve el día más próximo del kind indicado
	// entre los grupos dados con el filtro "hoy cuenta" del banner (design.md
	// D6): date > hoy, o date == hoy solo si no es presencial o el horario
	// presencial todavía no arrancó. Es criterio de lectura/banner, independiente
	// del guard de escritura (Gap 39: el async de hoy es escribible).
	// nowHHMM es la hora actual en "HH:MM"; today es la medianoche local.
	FindNextForGroupsByKind(ctx *gin.Context, groupIDs []int64, kind string, today time.Time, nowHHMM string) (*dbs.GroupAssignment, error)
	// FindNextForGroupsByKinds resuelve el próximo día de cada kind indicado
	// en una sola consulta (DISTINCT ON), con desempate determinista
	// (date, time_from, id) y el mismo filtro "hoy cuenta".
	FindNextForGroupsByKinds(ctx *gin.Context, groupIDs []int64, kinds []string, today time.Time, nowHHMM string) ([]dbs.GroupAssignment, error)
	// FindNextPresencialForGroups devuelve el próximo día training+presencial
	// entre los grupos dados con el mismo filtro "hoy cuenta" del banner
	// (design.md D7): date > hoy, o date == hoy solo si el horario presencial
	// todavía no arrancó. nowHHMM es la hora actual en "HH:MM"; today es la
	// medianoche local.
	FindNextPresencialForGroups(ctx *gin.Context, groupIDs []int64, today time.Time, nowHHMM string) (*dbs.GroupAssignment, error)
	ClearSourcePlan(ctx *gin.Context, planID int64) error
	UpdateDatesForShift(ctx *gin.Context, groupID int64, oldDate, newDate time.Time) error
	// UpdateDatesForShiftBatch mueve todas las fechas en un único UPDATE.
	UpdateDatesForShiftBatch(ctx *gin.Context, groupID int64, shifts []GroupAssignmentShift) error
	// FindBySessionInstanceID devuelve el día de calendario que referencia
	// esa session instance (design.md Gap 26 D6, relación 1:1 por diseño):
	// nil si no hay día — instancia huérfana o id inexistente.
	FindBySessionInstanceID(ctx *gin.Context, sessionInstanceID int64) (*dbs.GroupAssignment, error)
	// FindWithTeamOwnerBySessionInstanceID resuelve en una sola consulta el
	// día de la instancia junto con el owner del team de su grupo (D3). Si el
	// grupo o el team no existen o están soft-deleted, owner queda nil. Día
	// nil cuando la instancia no tiene calendario.
	FindWithTeamOwnerBySessionInstanceID(ctx *gin.Context, sessionInstanceID int64) (*dbs.GroupAssignment, *int64, error)
	// FindWithTeamBySessionInstanceID resuelve en una sola consulta el día de
	// la instancia junto con el team activo de su grupo. teamID queda nil si
	// el grupo o el team no existen o están soft-deleted; el día se conserva
	// (el servicio lo mapea a 404).
	FindWithTeamBySessionInstanceID(ctx *gin.Context, sessionInstanceID int64) (*dbs.GroupAssignment, *int64, error)
	// SetPresencialOpenedAt marca la apertura presencial del día solo si
	// presencial_opened_at está NULL (guard SQL idempotente, D5 sin reopen).
	// Devuelve la fila post-write vía RETURNING y true si esta llamada hizo
	// la apertura real (nil, false si el guard no matcheó).
	SetPresencialOpenedAt(ctx *gin.Context, dayID int64, at time.Time) (*dbs.GroupAssignment, bool, error)
	// SetPresencialClosedAt marca el cierre presencial del día solo si
	// presencial_closed_at está NULL (final, sin reopen). Mismo contrato de
	// RETURNING que la apertura.
	SetPresencialClosedAt(ctx *gin.Context, dayID int64, at time.Time) (*dbs.GroupAssignment, bool, error)
	// InsertMany escribe un lote de asignaciones en un solo round trip y
	// devuelve las mismas filas con id/created_at/updated_at completados.
	//
	// Reemplaza al viejo UpsertMany: ese hacía INSERT ... ON CONFLICT
	// (group_id, date) DO UPDATE, y ese conflict target ya no existe — el
	// unique (group_id, date) se dropeó al permitir N asignaciones por fecha,
	// así que Postgres rechazaba la query entera con SQLSTATE 42P10. "Upsert
	// por (group_id, date)" además dejó de significar algo: la clave ya no
	// identifica una fila. Los callers que necesitan reemplazar borran primero
	// (DeleteByID) y después insertan.
	InsertMany(ctx *gin.Context, rows []*dbs.GroupAssignment) ([]*dbs.GroupAssignment, error)
}

// GroupAssignmentShift es un par fecha vieja → fecha nueva para el UPDATE
// batch del Shift.
type GroupAssignmentShift struct {
	OldDate time.Time
	NewDate time.Time
}

type groupAssignmentDao struct {
	DB *gorm.DB
}

func NewGroupAssignmentDao(database *gorm.DB) GroupAssignmentDaoInterface {
	return &groupAssignmentDao{DB: database}
}

// GetByID resuelve UNA asignación por su id (el 404 lo decide el servicio).
func (d *groupAssignmentDao) GetByID(ctx *gin.Context, id int64) (*dbs.GroupAssignment, error) {
	var row dbs.GroupAssignment
	err := d.DB.Where("id = ?", id).First(&row).Error
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, nil
		}
		return nil, fmt.Errorf("error finding assignment: %w", err)
	}
	return &row, nil
}

// MaxPosition devuelve max(position) del día, 0 si no hay filas (COALESCE
// cubre el día vacío, donde el agregado devuelve NULL).
func (d *groupAssignmentDao) MaxPosition(ctx *gin.Context, groupID int64, date time.Time) (int, error) {
	var max int
	err := d.DB.Model(&dbs.GroupAssignment{}).
		Where("group_id = ? AND date = ?", groupID, date).
		Select("COALESCE(MAX(position), 0)").
		Scan(&max).Error
	if err != nil {
		return 0, fmt.Errorf("error finding max assignment position: %w", err)
	}
	return max, nil
}

// DeleteByID borra UNA asignación.
func (d *groupAssignmentDao) DeleteByID(ctx *gin.Context, id int64) error {
	return d.DB.Where("id = ?", id).Delete(&dbs.GroupAssignment{}).Error
}

// UpdateByID reescribe el contenido de una asignación existente. Es la rama de
// UPDATE del viejo Upsert, ahora direccionada por id en vez de por
// (group_id, date): la fila a reescribir la elige el caller con GetByID.
func (d *groupAssignmentDao) UpdateByID(ctx *gin.Context, day *dbs.GroupAssignment) error {
	var existing dbs.GroupAssignment
	if err := d.DB.Where("id = ?", day.ID).First(&existing).Error; err != nil {
		return fmt.Errorf("error finding assignment: %w", err)
	}
	updates := map[string]interface{}{
		"kind":                day.Kind,
		"other_name":          day.OtherName,
		"session_instance_id": day.SessionInstanceID,
		"cancelled_reason":    day.CancelledReason,
		"is_presencial":       day.IsPresencial,
		"time_from":           day.TimeFrom,
		"time_to":             day.TimeTo,
		"location":            day.Location,
		"source_plan_id":      day.SourcePlanID,
	}
	// Gap 26 D5: el estado presencial existe solo mientras el día lo declare.
	// Si la escritura apaga is_presencial (o la reasignación cambia la
	// instancia), opened/closed se limpian: re-activar presencial arranca sin
	// apertura (gate 409 hasta que el owner vuelva a abrir).
	if !sameNullableInt(existing.SessionInstanceID, day.SessionInstanceID) || !day.IsPresencial {
		updates["presencial_opened_at"] = nil
		updates["presencial_closed_at"] = nil
	}
	return d.DB.Model(&dbs.GroupAssignment{}).Where("id = ?", existing.ID).Updates(updates).Error
}

func sameNullableInt(a, b *int64) bool {
	return (a == nil && b == nil) || (a != nil && b != nil && *a == *b)
}

// InsertMany escribe el lote con un único INSERT multi-fila (gorm batch) y
// devuelve las mismas filas ya con id y timestamps.
//
// Sin ON CONFLICT: el unique (group_id, date) se dropeó al habilitar N
// asignaciones por fecha, así que ese conflict target no existe más y Postgres
// rechazaba la query completa con SQLSTATE 42P10. Tampoco hay dedupe por
// (group_id, date) — dos filas de la misma fecha ahora son dos filas legítimas,
// no un conflicto. Reemplazar una fila existente es responsabilidad del caller
// (DeleteByID y después insertar).
func (d *groupAssignmentDao) InsertMany(ctx *gin.Context, rows []*dbs.GroupAssignment) ([]*dbs.GroupAssignment, error) {
	if len(rows) == 0 {
		return nil, nil
	}
	if err := d.DB.Create(rows).Error; err != nil {
		return nil, fmt.Errorf("error inserting assignments batch: %w", err)
	}
	return rows, nil
}

func (d *groupAssignmentDao) FindByGroupAndDate(ctx *gin.Context, groupID int64, date time.Time) (*dbs.GroupAssignment, error) {
	var day dbs.GroupAssignment
	err := d.DB.Where("group_id = ? AND date = ?", groupID, date).First(&day).Error
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, nil
		}
		return nil, fmt.Errorf("error finding calendar day: %w", err)
	}
	return &day, nil
}

// FindByGroupAndRange lista las asignaciones del rango, con N por fecha.
// El orden es el del contrato de lectura (§8.5): por fecha, y dentro de una
// fecha la que NO tiene horario primero ("en cualquier momento del día"),
// después por horario y, a igualdad, por position.
func (d *groupAssignmentDao) FindByGroupAndRange(ctx *gin.Context, groupID int64, from, to time.Time) ([]dbs.GroupAssignment, error) {
	var days []dbs.GroupAssignment
	err := d.DB.Where("group_id = ? AND date >= ? AND date <= ?", groupID, from, to).
		Order("date, time_from ASC NULLS FIRST, position").Find(&days).Error
	if err != nil {
		return nil, fmt.Errorf("error listing calendar days: %w", err)
	}
	return days, nil
}

// FindForGroupsInRange es el espejo multi-grupo de FindByGroupAndRange
// (design.md D8): un solo query con group_id IN en vez de N queries por
// grupo. Sin grupos devuelve vacío (evita IN () inválido).
func (d *groupAssignmentDao) FindForGroupsInRange(ctx *gin.Context, groupIDs []int64, from, to time.Time) ([]dbs.GroupAssignment, error) {
	if len(groupIDs) == 0 {
		return nil, nil
	}
	var days []dbs.GroupAssignment
	err := d.DB.Where("group_id IN ? AND date >= ? AND date <= ?", groupIDs, from, to).Order("date").Find(&days).Error
	if err != nil {
		return nil, fmt.Errorf("error listing calendar days: %w", err)
	}
	return days, nil
}

func (d *groupAssignmentDao) Delete(ctx *gin.Context, groupID int64, date time.Time) error {
	return d.DB.Where("group_id = ? AND date = ?", groupID, date).Delete(&dbs.GroupAssignment{}).Error
}

func (d *groupAssignmentDao) FindPresencialForGroupsInRange(ctx *gin.Context, groupIDs []int64, dates []time.Time) ([]dbs.GroupAssignment, error) {
	if len(groupIDs) == 0 || len(dates) == 0 {
		return nil, nil
	}
	var days []dbs.GroupAssignment
	// is_presencial = true alcanza como filtro (design.md D5 de
	// asignaciones-multiples-por-dia): el chequeo de colisión mira
	// is_presencial, no kind — una charla presencial (`other`) debe entrar
	// en el conjunto igual que un training presencial. `cancelled` se
	// excluye explícitamente: nunca participa, ni como existente ni como
	// candidato.
	err := d.DB.
		Where("group_id IN ? AND date IN ? AND is_presencial = ? AND kind <> ?",
			groupIDs, dates, true, string(constants.GroupCalendarDayKindCancelled)).
		Order("date, time_from").
		Find(&days).Error
	if err != nil {
		return nil, fmt.Errorf("error finding presencial days: %w", err)
	}
	return days, nil
}

func (d *groupAssignmentDao) FindByGroupAndDates(ctx *gin.Context, groupID int64, dates []time.Time) ([]dbs.GroupAssignment, error) {
	if len(dates) == 0 {
		return nil, nil
	}
	var days []dbs.GroupAssignment
	err := d.DB.Where("group_id = ? AND date IN ?", groupID, dates).Order("date").Find(&days).Error
	if err != nil {
		return nil, fmt.Errorf("error finding calendar days: %w", err)
	}
	return days, nil
}

func (d *groupAssignmentDao) DeleteByDates(ctx *gin.Context, groupID int64, dates []time.Time) error {
	if len(dates) == 0 {
		return nil
	}
	return d.DB.Where("group_id = ? AND date IN ?", groupID, dates).Delete(&dbs.GroupAssignment{}).Error
}

// FindNextForGroupsByKind implementa el filtro "hoy cuenta" del banner de
// próxima sesión (design.md D6): un día de HOY solo cuenta si no es
// presencial, o si su time_from todavía no pasó. Es el criterio de
// lectura del banner, independiente del guard de escritura (Gap 39: el async
// de hoy es escribible a discreción del entrenador). La query compara el
// hour/minute del valor en UTC contra la hora local de now. La query hace el
// mismo par de valores en SQL: TO_CHAR(... AT TIME ZONE 'UTC') para el horario
// persistido (convención UTC, ver dbs.GroupAssignment) contra nowHHMM, la
// hora de pared local formateada "HH:MM" por el service.
func (d *groupAssignmentDao) FindNextForGroupsByKind(ctx *gin.Context, groupIDs []int64, kind string, today time.Time, nowHHMM string) (*dbs.GroupAssignment, error) {
	if len(groupIDs) == 0 {
		return nil, nil
	}
	var day dbs.GroupAssignment
	err := d.DB.
		Where("group_id IN ? AND kind = ?", groupIDs, kind).
		Where("date > ? OR (date = ? AND (is_presencial = ? OR time_from IS NULL OR TO_CHAR(time_from AT TIME ZONE 'UTC', 'HH24:MI') > ?))",
			today, today, false, nowHHMM).
		Order("date ASC").First(&day).Error
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, nil
		}
		return nil, fmt.Errorf("error finding next day by kind: %w", err)
	}
	return &day, nil
}

// FindNextForGroupsByKinds es el batch de FindNextForGroupsByKind: una sola
// consulta devuelve como máximo una fila por kind, elegida con el mismo orden
// determinista que usa el banner (date, time_from NULLS FIRST, position, id).
//
// NULLS FIRST (spec §8.5, asignaciones-multiples-por-dia): una asignación sin
// horario es "en cualquier momento del día", así que se considera ANTES que
// una con horario fijo el mismo día — al revés del NULLS LAST que traía
// antes de esta migración (día sin asignación de horario quedaba último).
// position desempata entre varias sin horario del mismo día (§7.4); id queda
// como desempate final, determinista.
func (d *groupAssignmentDao) FindNextForGroupsByKinds(ctx *gin.Context, groupIDs []int64, kinds []string, today time.Time, nowHHMM string) ([]dbs.GroupAssignment, error) {
	if len(groupIDs) == 0 || len(kinds) == 0 {
		return nil, nil
	}
	var days []dbs.GroupAssignment
	err := d.DB.Table("group_assignments").
		Select("DISTINCT ON (kind) *").
		Where("group_id IN ? AND kind IN ?", groupIDs, kinds).
		Where("date > ? OR (date = ? AND (is_presencial = ? OR time_from IS NULL OR TO_CHAR(time_from AT TIME ZONE 'UTC', 'HH24:MI') > ?))",
			today, today, false, nowHHMM).
		Order("kind ASC, date ASC, time_from ASC NULLS FIRST, position ASC, id ASC").
		Find(&days).Error
	if err != nil {
		return nil, fmt.Errorf("error finding next days by kinds: %w", err)
	}
	return days, nil
}

// FindNextPresencialForGroups es la variante training+presencial del filtro
// "hoy cuenta" (design.md D7, banner del entrenador): mismo criterio SQL que
// FindNextForGroupsByKind (lectura/banner, independiente del guard de escritura
// — Gap 39), acotado a días training+presencial.
func (d *groupAssignmentDao) FindNextPresencialForGroups(ctx *gin.Context, groupIDs []int64, today time.Time, nowHHMM string) (*dbs.GroupAssignment, error) {
	if len(groupIDs) == 0 {
		return nil, nil
	}
	var day dbs.GroupAssignment
	err := d.DB.
		Where("group_id IN ? AND kind = ? AND is_presencial = ?", groupIDs, string(constants.GroupCalendarDayKindTraining), true).
		Where("date > ? OR (date = ? AND time_from IS NOT NULL AND TO_CHAR(time_from AT TIME ZONE 'UTC', 'HH24:MI') > ?)",
			today, today, nowHHMM).
		// is_presencial = true exige time_from no-nulo (validateDayFields), así
		// que NULLS FIRST/LAST no cambia nada en la práctica acá — se agrega
		// igual por coherencia explícita con la regla de §8.5 (date,
		// time_from NULLS FIRST, position), no porque esta query pueda
		// recibir un NULL hoy.
		Order("date ASC, time_from ASC NULLS FIRST, position ASC, id ASC").First(&day).Error
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, nil
		}
		return nil, fmt.Errorf("error finding next presencial day: %w", err)
	}
	return &day, nil
}

func (d *groupAssignmentDao) ClearSourcePlan(ctx *gin.Context, planID int64) error {
	return d.DB.Model(&dbs.GroupAssignment{}).Where("source_plan_id = ?", planID).Update("source_plan_id", nil).Error
}

func (d *groupAssignmentDao) UpdateDatesForShift(ctx *gin.Context, groupID int64, oldDate, newDate time.Time) error {
	return d.DB.Model(&dbs.GroupAssignment{}).Where("group_id = ? AND date = ?", groupID, oldDate).Update("date", newDate).Error
}

// UpdateDatesForShiftBatch mueve N filas en UN solo UPDATE.
//
// Antes hacía dos pasadas (estacionar todas las filas en fechas libres y
// después llevarlas a destino) exclusivamente para esquivar el unique
// (group_id, date), que podía chocar transitoriamente según el orden en que
// Postgres recorriera las filas. Ese índice ya no existe: dos filas con la
// misma fecha son legítimas, así que no hay colisión transitoria que evitar y
// una sola pasada alcanza. UPDATE ... FROM (VALUES ...) toca cada fila como
// máximo una vez (Postgres hace el join contra la imagen previa de la tabla),
// así que una fila movida no se vuelve a mover por el old_date de otra.
func (d *groupAssignmentDao) UpdateDatesForShiftBatch(ctx *gin.Context, groupID int64, shifts []GroupAssignmentShift) error {
	if len(shifts) == 0 {
		return nil
	}
	return d.applyShiftValues(ctx, groupID, shifts)
}

// applyShiftValues aplica un mapa old_date → new_date en un único UPDATE.
func (d *groupAssignmentDao) applyShiftValues(ctx *gin.Context, groupID int64, shifts []GroupAssignmentShift) error {
	values := make([]string, 0, len(shifts))
	args := make([]interface{}, 0, len(shifts)*2+1)
	for _, shift := range shifts {
		values = append(values, "(CAST(? AS date), CAST(? AS date))")
		args = append(args, shift.OldDate, shift.NewDate)
	}
	args = append(args, groupID)
	query := "UPDATE group_assignments AS g SET date = v.new_date, updated_at = NOW() FROM (VALUES " +
		strings.Join(values, ", ") + ") AS v(old_date, new_date) " +
		"WHERE g.group_id = ? AND g.date = v.old_date"
	if err := d.DB.Exec(query, args...).Error; err != nil {
		return fmt.Errorf("error updating calendar day dates for shift: %w", err)
	}
	return nil
}

// FindBySessionInstanceID resuelve el día que referencia la instancia (D6).
// Con 1:1 por diseño First() alcanza; si una instancia quedara referenciada
// por más de un día (Estado inconsistente fuera del diseño) devuelve el
// primero por id.
func (d *groupAssignmentDao) FindBySessionInstanceID(ctx *gin.Context, sessionInstanceID int64) (*dbs.GroupAssignment, error) {
	var day dbs.GroupAssignment
	err := d.DB.Where("session_instance_id = ?", sessionInstanceID).Order("id").First(&day).Error
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, nil
		}
		return nil, fmt.Errorf("error finding calendar day by session instance: %w", err)
	}
	return &day, nil
}

// FindWithTeamOwnerBySessionInstanceID resuelve día + owner en una sola
// lectura (D3). Los joins son LEFT para conservar el día cuando su grupo o
// team fueron soft-deleted, igual que los FindByID separados anteriores.
func (d *groupAssignmentDao) FindWithTeamOwnerBySessionInstanceID(ctx *gin.Context, sessionInstanceID int64) (*dbs.GroupAssignment, *int64, error) {
	var row struct {
		dbs.GroupAssignment
		TeamOwnerID *int64 `gorm:"column:team_owner_id"`
	}
	res := d.DB.Raw(`
SELECT d.*, t.owner_id AS team_owner_id
FROM group_assignments d
LEFT JOIN groups g ON g.id = d.group_id AND g.deleted_at IS NULL
LEFT JOIN teams t ON t.id = g.team_id AND t.deleted_at IS NULL
WHERE d.session_instance_id = ?
ORDER BY d.id
LIMIT 1`, sessionInstanceID).Scan(&row)
	if res.Error != nil {
		return nil, nil, fmt.Errorf("error finding calendar day with team owner: %w", res.Error)
	}
	if res.RowsAffected == 0 {
		return nil, nil, nil
	}
	return &row.GroupAssignment, row.TeamOwnerID, nil
}

// FindWithTeamBySessionInstanceID resuelve día + team activo en una sola
// lectura. El join con groups exige grupo vivo; teams aporta el team_id solo si
// está vivo, así que un grupo/team soft-deleted deja teamID nil sin perder el
// día (el servicio responde 404).
func (d *groupAssignmentDao) FindWithTeamBySessionInstanceID(ctx *gin.Context, sessionInstanceID int64) (*dbs.GroupAssignment, *int64, error) {
	var row struct {
		dbs.GroupAssignment
		TeamID *int64 `gorm:"column:team_id"`
	}
	res := contextDB(ctx, d.DB).Raw(`
SELECT d.*, t.id AS team_id
FROM group_assignments d
LEFT JOIN groups g ON g.id = d.group_id AND g.deleted_at IS NULL
LEFT JOIN teams t ON t.id = g.team_id AND t.deleted_at IS NULL
WHERE d.session_instance_id = ?
ORDER BY d.id
LIMIT 1`, sessionInstanceID).Scan(&row)
	if res.Error != nil {
		return nil, nil, fmt.Errorf("error finding calendar day with team: %w", res.Error)
	}
	if res.RowsAffected == 0 {
		return nil, nil, nil
	}
	return &row.GroupAssignment, row.TeamID, nil
}

// SetPresencialOpenedAt marca la apertura presencial: la query solo impacta
// si presencial_opened_at está NULL (idempotente a nivel SQL) y devuelve la
// fila post-write en el mismo round trip.
func (d *groupAssignmentDao) SetPresencialOpenedAt(ctx *gin.Context, dayID int64, at time.Time) (*dbs.GroupAssignment, bool, error) {
	return d.setPresencialStamp(ctx, "presencial_opened_at", "opened", dayID, at)
}

// SetPresencialClosedAt marca el cierre presencial: guard sobre
// presencial_closed_at NULL (el cierre es final, D5) + RETURNING.
func (d *groupAssignmentDao) SetPresencialClosedAt(ctx *gin.Context, dayID int64, at time.Time) (*dbs.GroupAssignment, bool, error) {
	return d.setPresencialStamp(ctx, "presencial_closed_at", "closed", dayID, at)
}

// setPresencialStamp aplica el UPDATE ... RETURNING del timestamp presencial.
// column/label son constantes internas, nunca input del caller.
func (d *groupAssignmentDao) setPresencialStamp(ctx *gin.Context, column, label string, dayID int64, at time.Time) (*dbs.GroupAssignment, bool, error) {
	var day dbs.GroupAssignment
	res := d.DB.Raw(
		"UPDATE group_assignments SET "+column+" = ?, updated_at = NOW() WHERE id = ? AND "+column+" IS NULL RETURNING *",
		at, dayID).Scan(&day)
	if res.Error != nil {
		return nil, false, fmt.Errorf("error setting presencial %s at: %w", label, res.Error)
	}
	if res.RowsAffected == 0 {
		return nil, false, nil
	}
	return &day, true, nil
}
