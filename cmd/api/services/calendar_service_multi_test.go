package services

import (
	"fmt"
	"sort"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"simple-arq-golang/cmd/api/daos"
	"simple-arq-golang/cmd/api/domains/calendar"
	"simple-arq-golang/cmd/api/domains/dbs"
	"simple-arq-golang/cmd/api/domains/trainingplan"
)

// ---------------------------------------------------------------------------
// Asignaciones múltiples por día (chunk 2): el servicio direcciona UNA
// asignación por su id, y un (group_id, date) puede tener N.
//
// Los tests de este archivo son unitarios (mocks de DAO). El orden de GetRange
// y las tres regresiones de 42P10 viven en calendar_service_multi_db_test.go:
// son SQL, y un mock de DAO no puede probar ni el ORDER BY ni un error de
// Postgres.
// ---------------------------------------------------------------------------

// withDate completa la fecha del request de creación (el POST la lleva en el
// body, §8.2 del diseño). Helper de tests: el servicio la parsea de req.Date.
func withDate(date time.Time, req calendar.CalendarDayRequest) calendar.CalendarDayRequest {
	dateStr := date.Format("2006-01-02")
	req.Date = &dateStr
	return req
}

// fakeAssignmentStore es un almacén en memoria de asignaciones: deja escribir
// N filas sobre la misma (group_id, date) y leerlas de vuelta, que es
// justamente lo que el modelo nuevo permite y el mock plano de
// calendar_service_test.go no representa.
type fakeAssignmentStore struct {
	rows   []dbs.GroupAssignment
	nextID int64
}

func (f *fakeAssignmentStore) rowsOn(groupID int64, date time.Time) []dbs.GroupAssignment {
	out := make([]dbs.GroupAssignment, 0, len(f.rows))
	for _, row := range f.rows {
		if row.GroupID == groupID && sameCalendarDate(row.Date, date) {
			out = append(out, row)
		}
	}
	return out
}

func (f *fakeAssignmentStore) dao() *mockGroupCalendarDao {
	return &mockGroupCalendarDao{
		getByIDFn: func(_ *gin.Context, id int64) (*dbs.GroupAssignment, error) {
			for i := range f.rows {
				if f.rows[i].ID == id {
					row := f.rows[i]
					return &row, nil
				}
			}
			return nil, nil
		},
		maxPositionFn: func(_ *gin.Context, groupID int64, date time.Time) (int, error) {
			max := 0
			for _, row := range f.rowsOn(groupID, date) {
				if row.Position > max {
					max = row.Position
				}
			}
			return max, nil
		},
		insertManyFn: func(_ *gin.Context, rows []*dbs.GroupAssignment) ([]*dbs.GroupAssignment, error) {
			for _, row := range rows {
				f.nextID++
				row.ID = f.nextID
				f.rows = append(f.rows, *row)
			}
			return rows, nil
		},
		updateByIDFn: func(_ *gin.Context, row *dbs.GroupAssignment) error {
			for i := range f.rows {
				if f.rows[i].ID == row.ID {
					f.rows[i] = *row
					return nil
				}
			}
			return fmt.Errorf("asignación %d inexistente", row.ID)
		},
		deleteByIDFn: func(_ *gin.Context, id int64) error {
			kept := make([]dbs.GroupAssignment, 0, len(f.rows))
			for _, row := range f.rows {
				if row.ID != id {
					kept = append(kept, row)
				}
			}
			f.rows = kept
			return nil
		},
		deleteFn: func(_ *gin.Context, groupID int64, date time.Time) error {
			kept := make([]dbs.GroupAssignment, 0, len(f.rows))
			for _, row := range f.rows {
				if row.GroupID == groupID && sameCalendarDate(row.Date, date) {
					continue
				}
				kept = append(kept, row)
			}
			f.rows = kept
			return nil
		},
		findByGroupAndDateFn: func(_ *gin.Context, groupID int64, date time.Time) (*dbs.GroupAssignment, error) {
			on := f.rowsOn(groupID, date)
			if len(on) == 0 {
				return nil, nil
			}
			return &on[0], nil
		},
		findByGroupAndRangeFn: func(_ *gin.Context, groupID int64, from, to time.Time) ([]dbs.GroupAssignment, error) {
			// Comparación por fecha de pared (el rango puede llegar en otra
			// zona que la fecha guardada; ambas representan el mismo día).
			desde, hasta := from.Format("2006-01-02"), to.Format("2006-01-02")
			out := make([]dbs.GroupAssignment, 0, len(f.rows))
			for _, row := range f.rows {
				day := row.Date.Format("2006-01-02")
				if row.GroupID != groupID || day < desde || day > hasta {
					continue
				}
				out = append(out, row)
			}
			sort.SliceStable(out, func(i, j int) bool {
				if !out[i].Date.Equal(out[j].Date) {
					return out[i].Date.Before(out[j].Date)
				}
				return out[i].Position < out[j].Position
			})
			return out, nil
		},
	}
}

// multiOwnerDaos arma los DAOs de autorización: ownerID es dueño del equipo de
// todos los grupos salvo los de otherGroupIDs, que pertenecen a otro.
func multiOwnerDaos(ownerID int64, otherGroupIDs ...int64) (*mockGroupDao, *mockTeamDao) {
	otros := make(map[int64]bool, len(otherGroupIDs))
	for _, id := range otherGroupIDs {
		otros[id] = true
	}
	groupDao := &mockGroupDao{findWithTeamOwnerByIDFn: func(_ *gin.Context, id int64) (*daos.GroupWithTeamOwner, error) {
		owner := ownerID
		if otros[id] {
			owner = ownerID + 1000
		}
		return &daos.GroupWithTeamOwner{ID: id, TeamID: 1, OwnerID: &owner}, nil
	}}
	teamDao := &mockTeamDao{findByIDFn: func(_ *gin.Context, id int64) (*dbs.Team, error) {
		return &dbs.Team{ID: id, OwnerID: ownerID}, nil
	}}
	return groupDao, teamDao
}

// multiFixtureRequests son las tres asignaciones del mismo día que usan los
// tests: deliberadamente UNA sola presencial. Dos presenciales superpuestas
// serán un 409 duro intra-grupo (§9.1), así que fixtures con dos romperían
// estos tests cuando esa validación entre.
func multiFixtureRequests() []calendar.CalendarDayRequest {
	charla := "charla de nutrición"
	sessionAsync := int64(11)
	sessionPresencial := int64(12)
	presencial := true
	from, to := "18:00", "19:30"
	return []calendar.CalendarDayRequest{
		{Kind: "other", OtherName: &charla},
		{Kind: "training", SessionID: &sessionAsync},
		{
			Kind: "training", SessionID: &sessionPresencial, IsPresencial: &presencial,
			TimeFrom: &from, TimeTo: &to,
			Location: &trainingplan.Location{Lat: -31.42, Lng: -64.19, Label: calStrPtr("Pista municipal")},
		},
	}
}

func TestCreateAssignment_TresEnElMismoDia(t *testing.T) {
	store := &fakeAssignmentStore{}
	groupDao, teamDao := multiOwnerDaos(7)
	svc := NewCalendarService(store.dao(), groupDao, teamDao, &mockGroupUserDao{}, nil, nil, nil, nil, nil)
	date := calendarTestDate(2)

	respuestas := make([]*calendar.CalendarDayResponse, 0, 3)
	for _, req := range multiFixtureRequests() {
		resp, err := svc.CreateAssignment(nil, 1, 7, withDate(date, req))
		require.NoError(t, err)
		require.NotNil(t, resp)
		respuestas = append(respuestas, resp)
	}

	// Tres ids distintos: ninguna pisó a la anterior.
	ids := map[int64]bool{}
	for _, resp := range respuestas {
		assert.False(t, ids[resp.ID], "id %d repetido", resp.ID)
		ids[resp.ID] = true
	}
	assert.Len(t, ids, 3)
	// Position se resuelve como max(position)+1 dentro del día.
	assert.Equal(t, 1, respuestas[0].Position)
	assert.Equal(t, 2, respuestas[1].Position)
	assert.Equal(t, 3, respuestas[2].Position)
	// Y las tres quedaron en la misma fecha.
	for i, resp := range respuestas {
		assert.Equal(t, date.Format("2006-01-02"), resp.Date, "fila %d", i)
	}
	assert.Len(t, store.rowsOn(1, date), 3)
}

func TestCreateAssignment_NoPisaLasExistentes(t *testing.T) {
	store := &fakeAssignmentStore{}
	groupDao, teamDao := multiOwnerDaos(7)
	svc := NewCalendarService(store.dao(), groupDao, teamDao, &mockGroupUserDao{}, nil, nil, nil, nil, nil)
	date := calendarTestDate(2)
	for _, req := range multiFixtureRequests() {
		_, err := svc.CreateAssignment(nil, 1, 7, withDate(date, req))
		require.NoError(t, err)
	}

	listado, err := svc.GetRange(nil, 1, 7, date, date)

	require.NoError(t, err)
	assert.Len(t, listado, 3)
	kinds := make([]string, 0, len(listado))
	for _, day := range listado {
		kinds = append(kinds, day.Kind)
	}
	assert.Equal(t, []string{"other", "training", "training"}, kinds)
}

func TestUpdateAssignment_SoloLaSuya(t *testing.T) {
	store := &fakeAssignmentStore{}
	groupDao, teamDao := multiOwnerDaos(7)
	svc := NewCalendarService(store.dao(), groupDao, teamDao, &mockGroupUserDao{}, nil, nil, nil, nil, nil)
	date := calendarTestDate(2)
	creadas := make([]*calendar.CalendarDayResponse, 0, 3)
	for _, req := range multiFixtureRequests() {
		resp, err := svc.CreateAssignment(nil, 1, 7, withDate(date, req))
		require.NoError(t, err)
		creadas = append(creadas, resp)
	}
	antes := store.rowsOn(1, date)
	require.Len(t, antes, 3)

	nuevoNombre := "otra charla"
	editada, err := svc.UpdateAssignment(nil, creadas[1].ID, 7, calendar.CalendarDayRequest{
		Kind: "other", OtherName: &nuevoNombre,
	})

	require.NoError(t, err)
	require.NotNil(t, editada)
	// La editada conserva su id y su position.
	assert.Equal(t, creadas[1].ID, editada.ID)
	assert.Equal(t, antes[1].Position, editada.Position)
	assert.Equal(t, "other", editada.Kind)
	// Las otras dos quedan intactas, id y position incluidos.
	despues := store.rowsOn(1, date)
	require.Len(t, despues, 3)
	for _, i := range []int{0, 2} {
		assert.Equal(t, antes[i].ID, despues[i].ID, "id de la fila %d", i)
		assert.Equal(t, antes[i].Position, despues[i].Position, "position de la fila %d", i)
		assert.Equal(t, antes[i].Kind, despues[i].Kind, "kind de la fila %d", i)
		assert.Equal(t, antes[i].OtherName, despues[i].OtherName, "other_name de la fila %d", i)
	}
}

func TestUpdateAssignment_OtroGrupo_403(t *testing.T) {
	store := &fakeAssignmentStore{}
	// La asignación 55 vive en el grupo 9, cuyo equipo NO es del caller 7.
	store.rows = []dbs.GroupAssignment{{
		ID: 55, GroupID: 9, Date: calendarTestDate(2), Kind: "other",
		OtherName: calStrPtr("ajena"), Position: 1,
	}}
	store.nextID = 55
	groupDao, teamDao := multiOwnerDaos(7, 9)
	svc := NewCalendarService(store.dao(), groupDao, teamDao, &mockGroupUserDao{}, nil, nil, nil, nil, nil)

	_, err := svc.UpdateAssignment(nil, 55, 7, calendar.CalendarDayRequest{
		Kind: "other", OtherName: calStrPtr("pisada"),
	})

	assert.ErrorIs(t, err, ErrCalendarForbidden)
	// Y el 403 no es un 404 disfrazado: la fila sigue ahí, sin tocar.
	require.Len(t, store.rows, 1)
	assert.Equal(t, "ajena", *store.rows[0].OtherName)
}

func TestUpdateAssignment_IDInexistente_404(t *testing.T) {
	store := &fakeAssignmentStore{}
	groupDao, teamDao := multiOwnerDaos(7)
	svc := NewCalendarService(store.dao(), groupDao, teamDao, &mockGroupUserDao{}, nil, nil, nil, nil, nil)

	_, err := svc.UpdateAssignment(nil, 4242, 7, calendar.CalendarDayRequest{
		Kind: "other", OtherName: calStrPtr("fantasma"),
	})

	assert.ErrorIs(t, err, ErrCalendarAssignmentNotFound)
	assert.NotErrorIs(t, err, ErrCalendarForbidden)

	// El mismo id inexistente en el borrado tampoco se confunde con un 403.
	err = svc.DeleteAssignment(nil, 4242, 7)
	assert.ErrorIs(t, err, ErrCalendarAssignmentNotFound)
	assert.NotErrorIs(t, err, ErrCalendarForbidden)
}

func TestDeleteAssignment_DejaLasOtras(t *testing.T) {
	store := &fakeAssignmentStore{}
	groupDao, teamDao := multiOwnerDaos(7)
	svc := NewCalendarService(store.dao(), groupDao, teamDao, &mockGroupUserDao{}, nil, nil, nil, nil, nil)
	date := calendarTestDate(2)
	creadas := make([]*calendar.CalendarDayResponse, 0, 3)
	for _, req := range multiFixtureRequests() {
		resp, err := svc.CreateAssignment(nil, 1, 7, withDate(date, req))
		require.NoError(t, err)
		creadas = append(creadas, resp)
	}

	err := svc.DeleteAssignment(nil, creadas[1].ID, 7)

	require.NoError(t, err)
	quedan := store.rowsOn(1, date)
	assert.Len(t, quedan, 2)
	ids := []int64{}
	for _, row := range quedan {
		ids = append(ids, row.ID)
	}
	assert.Equal(t, []int64{creadas[0].ID, creadas[2].ID}, ids)
}

func TestClearDay_BorraTodas(t *testing.T) {
	store := &fakeAssignmentStore{}
	groupDao, teamDao := multiOwnerDaos(7)
	svc := NewCalendarService(store.dao(), groupDao, teamDao, &mockGroupUserDao{}, nil, nil, nil, nil, nil)
	date := calendarTestDate(2)
	otroDia := calendarTestDate(3)
	for _, req := range multiFixtureRequests() {
		_, err := svc.CreateAssignment(nil, 1, 7, withDate(date, req))
		require.NoError(t, err)
	}
	_, err := svc.CreateAssignment(nil, 1, 7, withDate(otroDia, calendar.CalendarDayRequest{
		Kind: "other", OtherName: calStrPtr("del día siguiente"),
	}))
	require.NoError(t, err)
	require.Len(t, store.rowsOn(1, date), 3)

	err = svc.ClearDay(nil, 1, 7, date)

	require.NoError(t, err)
	assert.Empty(t, store.rowsOn(1, date))
	// Y no se llevó puesto el día de al lado.
	assert.Len(t, store.rowsOn(1, otroDia), 1)
}

// insertAssignment inserta UNA asignación con el DAO real y devuelve solo el
// error. Reemplaza al viejo Upsert de fila única en el seteo de los tests: el
// upsert por (group_id, date) dejó de existir con el modelo multi-asignación.
func insertAssignment(dao daos.GroupAssignmentDaoInterface, row *dbs.GroupAssignment) error {
	_, err := dao.InsertMany(nil, []*dbs.GroupAssignment{row})
	return err
}

// ---------------------------------------------------------------------------
// Tarea 13: horario y presencialidad desacoplados. time_from/time_to pueden
// acompañar a CUALQUIER kind y a cualquier valor de is_presencial — antes
// is_presencial era la única puerta que habilitaba leer/guardar el horario.
// Lo que sigue atado es la dirección contraria: is_presencial: true exige
// los dos horarios Y la ubicación.
// ---------------------------------------------------------------------------

func newMultiCalendarService() (CalendarServiceInterface, *fakeAssignmentStore) {
	store := &fakeAssignmentStore{}
	groupDao, teamDao := multiOwnerDaos(7)
	svc := NewCalendarService(store.dao(), groupDao, teamDao, &mockGroupUserDao{}, nil, nil, nil, nil, nil)
	return svc, store
}

func TestHorario_AsincronaConVentana_OK(t *testing.T) {
	svc, store := newMultiCalendarService()
	date := calendarTestDate(2)
	sessionID := int64(11)
	presencialFalse := false
	from, to := "08:00", "09:00"

	resp, err := svc.CreateAssignment(nil, 1, 7, withDate(date, calendar.CalendarDayRequest{
		Kind: "training", SessionID: &sessionID, IsPresencial: &presencialFalse,
		TimeFrom: &from, TimeTo: &to,
	}))

	require.NoError(t, err)
	require.NotNil(t, resp)
	rows := store.rowsOn(1, date)
	require.Len(t, rows, 1)
	require.NotNil(t, rows[0].TimeFrom)
	require.NotNil(t, rows[0].TimeTo)
	assert.Equal(t, "08:00", rows[0].TimeFrom.UTC().Format("15:04"))
	assert.Equal(t, "09:00", rows[0].TimeTo.UTC().Format("15:04"))
	assert.False(t, rows[0].IsPresencial)
}

func TestHorario_OtraActividadPresencial_OK(t *testing.T) {
	svc, store := newMultiCalendarService()
	date := calendarTestDate(2)
	charla := "charla de nutrición"
	presencial := true
	from, to := "18:00", "19:30"

	resp, err := svc.CreateAssignment(nil, 1, 7, withDate(date, calendar.CalendarDayRequest{
		Kind: "other", OtherName: &charla, IsPresencial: &presencial,
		TimeFrom: &from, TimeTo: &to,
		Location: &trainingplan.Location{Lat: -31.42, Lng: -64.19, Label: calStrPtr("Pista municipal")},
	}))

	require.NoError(t, err)
	require.NotNil(t, resp)
	rows := store.rowsOn(1, date)
	require.Len(t, rows, 1)
	assert.True(t, rows[0].IsPresencial)
	require.NotNil(t, rows[0].TimeFrom)
	require.NotNil(t, rows[0].TimeTo)
	assert.Equal(t, "18:00", rows[0].TimeFrom.UTC().Format("15:04"))
	assert.Equal(t, "19:30", rows[0].TimeTo.UTC().Format("15:04"))
	require.NotNil(t, rows[0].Location)
}

func TestHorario_SoloDesde_422(t *testing.T) {
	svc, _ := newMultiCalendarService()
	date := calendarTestDate(2)
	sessionID := int64(11)
	from := "08:00"

	_, err := svc.CreateAssignment(nil, 1, 7, withDate(date, calendar.CalendarDayRequest{
		Kind: "training", SessionID: &sessionID, TimeFrom: &from,
	}))

	assert.ErrorIs(t, err, ErrCalendarFieldMismatch)
}

func TestHorario_SoloHasta_422(t *testing.T) {
	svc, _ := newMultiCalendarService()
	date := calendarTestDate(2)
	sessionID := int64(11)
	to := "09:00"

	_, err := svc.CreateAssignment(nil, 1, 7, withDate(date, calendar.CalendarDayRequest{
		Kind: "training", SessionID: &sessionID, TimeTo: &to,
	}))

	assert.ErrorIs(t, err, ErrCalendarFieldMismatch)
}

func TestHorario_HastaIgualADesde_422(t *testing.T) {
	svc, _ := newMultiCalendarService()
	date := calendarTestDate(2)
	sessionID := int64(11)
	from, to := "18:00", "18:00"

	_, err := svc.CreateAssignment(nil, 1, 7, withDate(date, calendar.CalendarDayRequest{
		Kind: "training", SessionID: &sessionID, TimeFrom: &from, TimeTo: &to,
	}))

	assert.ErrorIs(t, err, ErrCalendarInvalidTimeRange)
}

func TestHorario_PresencialSinHorario_422(t *testing.T) {
	svc, _ := newMultiCalendarService()
	date := calendarTestDate(2)
	sessionID := int64(11)
	presencial := true

	_, err := svc.CreateAssignment(nil, 1, 7, withDate(date, calendar.CalendarDayRequest{
		Kind: "training", SessionID: &sessionID, IsPresencial: &presencial,
		Location: &trainingplan.Location{Lat: -31.42, Lng: -64.19, Label: calStrPtr("Pista municipal")},
	}))

	assert.ErrorIs(t, err, ErrCalendarFieldMismatch)
}

func TestHorario_PresencialSinUbicacion_422(t *testing.T) {
	svc, _ := newMultiCalendarService()
	date := calendarTestDate(2)
	sessionID := int64(11)
	presencial := true
	from, to := "18:00", "19:30"

	_, err := svc.CreateAssignment(nil, 1, 7, withDate(date, calendar.CalendarDayRequest{
		Kind: "training", SessionID: &sessionID, IsPresencial: &presencial,
		TimeFrom: &from, TimeTo: &to,
	}))

	assert.ErrorIs(t, err, ErrCalendarFieldMismatch)
}

func TestHorario_AsincronaSinVentana_OK(t *testing.T) {
	svc, store := newMultiCalendarService()
	date := calendarTestDate(2)
	sessionID := int64(11)

	resp, err := svc.CreateAssignment(nil, 1, 7, withDate(date, calendar.CalendarDayRequest{
		Kind: "training", SessionID: &sessionID,
	}))

	require.NoError(t, err)
	require.NotNil(t, resp)
	rows := store.rowsOn(1, date)
	require.Len(t, rows, 1)
	assert.Nil(t, rows[0].TimeFrom)
	assert.Nil(t, rows[0].TimeTo)
	assert.False(t, rows[0].IsPresencial)
}
