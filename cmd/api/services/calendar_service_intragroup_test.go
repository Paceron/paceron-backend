package services

import (
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"simple-arq-golang/cmd/api/daos"
	"simple-arq-golang/cmd/api/domains/calendar"
	"simple-arq-golang/cmd/api/domains/dbs"
	"simple-arq-golang/cmd/api/domains/trainingplan"
	"simple-arq-golang/cmd/api/testutils"
)

// ---------------------------------------------------------------------------
// Task 14 — colisión presencial intra-grupo: dos asignaciones presenciales
// del MISMO grupo en la misma fecha no pueden superponerse en horario
// (design.md D5 de asignaciones-multiples-por-dia). El chequeo mira
// is_presencial, no kind; cancelled nunca participa; una asignación no
// colisiona con su propia fila (self-exclusion por id en el PUT).
// ---------------------------------------------------------------------------

// presencialRequestMinutes es como presencialRequest (calendar_service_presencial_wiring_test.go)
// pero con minutos explícitos — necesario para los solapamientos parciales de
// este archivo (18:00-19:30, 10:30-11:30, etc.) que presencialRequest (solo
// horas enteras) no puede expresar.
func presencialRequestMinutes(fromH, fromM, toH, toM int, sessionID *int64) calendar.CalendarDayRequest {
	isPresencial := true
	from := fmt.Sprintf("%02d:%02d", fromH, fromM)
	to := fmt.Sprintf("%02d:%02d", toH, toM)
	return calendar.CalendarDayRequest{
		Kind: "training", SessionID: sessionID,
		IsPresencial: &isPresencial, TimeFrom: &from,
		TimeTo: &to, Location: &trainingplan.Location{Lat: -34.6, Lng: -58.4},
	}
}

// TestIntraGrupo_Solapan_409: dos presenciales del mismo grupo el mismo día
// que se superponen (18:00-19:30 y 18:30-19:30) rechazan la segunda con 409.
func TestIntraGrupo_Solapan_409(t *testing.T) {
	db := testutils.SetupTestDB(t)
	owner, groupA := task3OwnerGroup(t, db, "intra1")
	session, _ := referenciaCatalogSession(t, db, owner.ID, "intra1")
	date := time.Now().AddDate(0, 0, 5)
	svc := presencialWiringSvc(db, false)

	first, err := svc.CreateAssignment(nil, groupA.ID, owner.ID, withDate(date, presencialRequestMinutes(18, 0, 19, 30, &session.ID)))
	require.NoError(t, err)
	require.NotNil(t, first)

	_, err = svc.CreateAssignment(nil, groupA.ID, owner.ID, withDate(date, presencialRequestMinutes(18, 30, 19, 30, &session.ID)))

	require.Error(t, err)
	assert.ErrorIs(t, err, ErrCalendarPresencialCollision)
	written, ferr := daos.NewGroupAssignmentDao(db).FindByGroupAndDates(nil, groupA.ID, []time.Time{date})
	require.NoError(t, ferr)
	require.Len(t, written, 1, "la segunda asignación colisionante no debe quedar escrita")
}

// TestIntraGrupo_BordesSeTocan_OK: 18:00-19:00 y 19:00-20:00 del mismo grupo
// y fecha se guardan las dos (intervalo medio-abierto, D1).
func TestIntraGrupo_BordesSeTocan_OK(t *testing.T) {
	db := testutils.SetupTestDB(t)
	owner, groupA := task3OwnerGroup(t, db, "intra2")
	session, _ := referenciaCatalogSession(t, db, owner.ID, "intra2")
	date := time.Now().AddDate(0, 0, 5)
	svc := presencialWiringSvc(db, false)

	_, err := svc.CreateAssignment(nil, groupA.ID, owner.ID, withDate(date, presencialRequest(18, 19, &session.ID)))
	require.NoError(t, err)

	resp, err := svc.CreateAssignment(nil, groupA.ID, owner.ID, withDate(date, presencialRequest(19, 20, &session.ID)))

	require.NoError(t, err, "bordes que se tocan no colisionan")
	require.NotNil(t, resp)
	written, ferr := daos.NewGroupAssignmentDao(db).FindByGroupAndDates(nil, groupA.ID, []time.Time{date})
	require.NoError(t, ferr)
	require.Len(t, written, 2, "las dos asignaciones deben quedar escritas")
}

// TestIntraGrupo_Contenida_409: 08:00-12:00 y 09:00-10:00 (contenida dentro
// de la primera) del mismo grupo y fecha colisionan — Review Focus 2.
func TestIntraGrupo_Contenida_409(t *testing.T) {
	db := testutils.SetupTestDB(t)
	owner, groupA := task3OwnerGroup(t, db, "intra3")
	session, _ := referenciaCatalogSession(t, db, owner.ID, "intra3")
	date := time.Now().AddDate(0, 0, 5)
	svc := presencialWiringSvc(db, false)

	_, err := svc.CreateAssignment(nil, groupA.ID, owner.ID, withDate(date, presencialRequest(8, 12, &session.ID)))
	require.NoError(t, err)

	_, err = svc.CreateAssignment(nil, groupA.ID, owner.ID, withDate(date, presencialRequest(9, 10, &session.ID)))

	require.Error(t, err, "una ventana contenida dentro de la otra debe colisionar")
	assert.ErrorIs(t, err, ErrCalendarPresencialCollision)
	written, ferr := daos.NewGroupAssignmentDao(db).FindByGroupAndDates(nil, groupA.ID, []time.Time{date})
	require.NoError(t, ferr)
	require.Len(t, written, 1, "la asignación contenida no debe quedar escrita")
}

// TestIntraGrupo_PutDeSiMisma_OK: editar la UBICACIÓN de una presencial sin
// tocarle el horario no debe devolver 409 — Review Focus 1. Si esto falla,
// toda edición de una presencial queda bloqueada (el PUT reconstruye la fila
// entera con el mismo horario y colisionaría consigo misma sin la exclusión
// por id).
func TestIntraGrupo_PutDeSiMisma_OK(t *testing.T) {
	db := testutils.SetupTestDB(t)
	owner, groupA := task3OwnerGroup(t, db, "intra4")
	session, _ := referenciaCatalogSession(t, db, owner.ID, "intra4")
	date := time.Now().AddDate(0, 0, 5)
	svc := presencialWiringSvc(db, false)

	created, err := svc.CreateAssignment(nil, groupA.ID, owner.ID, withDate(date, presencialRequest(18, 19, &session.ID)))
	require.NoError(t, err)
	require.NotNil(t, created)

	editReq := presencialRequest(18, 19, &session.ID)
	editReq.Location = &trainingplan.Location{Lat: -33.0, Lng: -59.0} // ubicación distinta, mismo horario
	resp, err := svc.UpdateAssignment(nil, created.ID, owner.ID, editReq)

	require.NoError(t, err, "editar la ubicación sin tocar el horario no debe colisionar consigo misma")
	require.NotNil(t, resp)
	require.NotNil(t, resp.Location)
	assert.InDelta(t, -33.0, resp.Location.Lat, 0.0001)
}

// TestIntraGrupo_UnaAsincrona_OK: una presencial 18:00-19:30 y una asíncrona
// 18:00-19:00 del mismo grupo y fecha conviven — entre asíncrona y presencial
// nunca se chequea (D5).
func TestIntraGrupo_UnaAsincrona_OK(t *testing.T) {
	db := testutils.SetupTestDB(t)
	owner, groupA := task3OwnerGroup(t, db, "intra5")
	session, _ := referenciaCatalogSession(t, db, owner.ID, "intra5")
	date := time.Now().AddDate(0, 0, 5)
	svc := presencialWiringSvc(db, false)

	_, err := svc.CreateAssignment(nil, groupA.ID, owner.ID, withDate(date, presencialRequestMinutes(18, 0, 19, 30, &session.ID)))
	require.NoError(t, err)

	asincRequest := calendar.CalendarDayRequest{
		Kind: "training", SessionID: &session.ID,
		TimeFrom: strPtr("18:00"), TimeTo: strPtr("19:00"),
	}
	resp, err := svc.CreateAssignment(nil, groupA.ID, owner.ID, withDate(date, asincRequest))

	require.NoError(t, err, "asíncrona y presencial del mismo grupo/fecha no chocan")
	require.NotNil(t, resp)
	written, ferr := daos.NewGroupAssignmentDao(db).FindByGroupAndDates(nil, groupA.ID, []time.Time{date})
	require.NoError(t, ferr)
	require.Len(t, written, 2)
}

// TestIntraGrupo_Cancelada_OK: una cancelada que se pisa en horario con una
// presencial activa del mismo grupo/fecha no bloquea — cancelled nunca
// participa, ni como origen ni como víctima.
func TestIntraGrupo_Cancelada_OK(t *testing.T) {
	db := testutils.SetupTestDB(t)
	owner, groupA := task3OwnerGroup(t, db, "intra6")
	session, _ := referenciaCatalogSession(t, db, owner.ID, "intra6")
	date := time.Now().AddDate(0, 0, 5)
	svc := presencialWiringSvc(db, false)

	created, err := svc.CreateAssignment(nil, groupA.ID, owner.ID, withDate(date, presencialRequest(18, 19, &session.ID)))
	require.NoError(t, err)
	reason := "lluvia"
	_, err = svc.UpdateAssignment(nil, created.ID, owner.ID, calendar.CalendarDayRequest{Kind: "cancelled", CancelledReason: &reason})
	require.NoError(t, err)

	resp, err := svc.CreateAssignment(nil, groupA.ID, owner.ID, withDate(date, presencialRequest(18, 19, &session.ID)))

	require.NoError(t, err, "una cancelada no bloquea ni participa de la colisión")
	require.NotNil(t, resp)
}

// TestIntraGrupo_CanceladaConPresencialTrue_NoParticipaDefensivo: el flujo
// normal de cancelación (UpdateAssignment con kind=cancelled) deja
// is_presencial en false (buildRow no copia la bandera de la fila anterior),
// así que TestIntraGrupo_Cancelada_OK de arriba nunca llega a ejercitar el
// filtro explícito de `kind=cancelled` en classifyPresencialConflicts/la DAO
// — alcanza por construcción del modelo, no por ese guard puntual. Este test
// cubre ese guard de forma defensiva/directa: una fila insertada a mano con
// kind=cancelled Y is_presencial=true (estado que el flujo normal no puede
// producir, pero que el chequeo debe seguir ignorando por contrato D5: "ni
// como existente ni como víctima") no debe bloquear una presencial nueva que
// se superpone en horario.
func TestIntraGrupo_CanceladaConPresencialTrue_NoParticipaDefensivo(t *testing.T) {
	db := testutils.SetupTestDB(t)
	owner, groupA := task3OwnerGroup(t, db, "intra6b")
	session, _ := referenciaCatalogSession(t, db, owner.ID, "intra6b")
	date := time.Now().AddDate(0, 0, 5)
	from, to := presencialServiceTimes(18, 19)
	cancelledButPresencial := &dbs.GroupAssignment{
		GroupID: groupA.ID, Date: date, Kind: "cancelled", IsPresencial: true,
		TimeFrom: from, TimeTo: to, CancelledReason: strPtr("lluvia"),
	}
	require.NoError(t, insertAssignment(daos.NewGroupAssignmentDao(db), cancelledButPresencial))
	svc := presencialWiringSvc(db, false)

	resp, err := svc.CreateAssignment(nil, groupA.ID, owner.ID, withDate(date, presencialRequest(18, 19, &session.ID)))

	require.NoError(t, err, "una fila cancelada (aunque is_presencial=true) nunca debe bloquear ni aparecer como víctima")
	require.NotNil(t, resp)
}

// TestIntraGrupo_OtraActividadPresencial_409: una charla presencial
// (kind=other) 19:00-20:00 y un entrenamiento presencial (kind=training)
// 19:30-20:30 del mismo grupo colisionan — el chequeo mira is_presencial, no
// kind.
func TestIntraGrupo_OtraActividadPresencial_409(t *testing.T) {
	db := testutils.SetupTestDB(t)
	owner, groupA := task3OwnerGroup(t, db, "intra7")
	session, _ := referenciaCatalogSession(t, db, owner.ID, "intra7")
	date := time.Now().AddDate(0, 0, 5)
	svc := presencialWiringSvc(db, false)

	isPresencial := true
	charlaReq := calendar.CalendarDayRequest{
		Kind: "other", OtherName: strPtr("charla técnica"),
		IsPresencial: &isPresencial, TimeFrom: strPtr("19:00"), TimeTo: strPtr("20:00"),
		Location: &trainingplan.Location{Lat: -34.6, Lng: -58.4},
	}
	_, err := svc.CreateAssignment(nil, groupA.ID, owner.ID, withDate(date, charlaReq))
	require.NoError(t, err)

	_, err = svc.CreateAssignment(nil, groupA.ID, owner.ID, withDate(date, presencialRequestMinutes(19, 30, 20, 30, &session.ID)))

	require.Error(t, err, "charla presencial y entrenamiento presencial del mismo grupo colisionan sin importar kind")
	assert.ErrorIs(t, err, ErrCalendarPresencialCollision)
}

// TestIntraGrupo_Bulk_TodoONada: un bulk de tres fechas donde una colisiona
// con una presencial ya existente del mismo grupo no escribe ninguna y lista
// la(s) fecha(s) conflictiva(s).
func TestIntraGrupo_Bulk_TodoONada(t *testing.T) {
	db := testutils.SetupTestDB(t)
	owner, groupA := task3OwnerGroup(t, db, "intra8")
	session, _ := referenciaCatalogSession(t, db, owner.ID, "intra8")
	d1 := time.Now().AddDate(0, 0, 5)
	d2 := d1.AddDate(0, 0, 1)
	d3 := d1.AddDate(0, 0, 2)
	svc := presencialWiringSvc(db, false)

	// d2 ya tiene una presencial 10:00-11:00; el bulk pide 10:30-11:30 en las
	// 3 fechas, que colisiona (superposición parcial) con lo ya existente en
	// d2 pero no en d1/d3 (ninguna asignación previa ahí).
	preExisting, err := svc.CreateAssignment(nil, groupA.ID, owner.ID, withDate(d2, presencialRequestMinutes(10, 0, 11, 0, &session.ID)))
	require.NoError(t, err)
	require.NotNil(t, preExisting)

	req := calendar.BulkRequest{
		Dates: []string{d1.Format("2006-01-02"), d2.Format("2006-01-02"), d3.Format("2006-01-02")},
		Kind:  "training", SessionID: &session.ID,
		IsPresencial:       presencialRequest(10, 11, nil).IsPresencial,
		PresencialTimeFrom: strPtr("10:30"), PresencialTimeTo: strPtr("11:30"),
		PresencialLocation: &trainingplan.Location{Lat: 1, Lng: 1},
	}

	resp, err := svc.Bulk(nil, groupA.ID, owner.ID, req)

	require.Error(t, err, "la colisión en d2 rechaza el lote completo")
	assert.ErrorIs(t, err, ErrCalendarPresencialCollision)
	conflicts := PresencialCollisionConflicts(err)
	require.NotEmpty(t, conflicts, "debe listar la(s) fecha(s) conflictiva(s)")
	foundD2 := false
	for _, c := range conflicts {
		if c.Date == d2.Format("2006-01-02") {
			foundD2 = true
		}
	}
	assert.True(t, foundD2, "d2 debe aparecer en los conflictos")
	assert.Empty(t, resp.Days, "en error la respuesta es el valor cero")

	// Nada del lote quedó escrito: d1 y d3 no tienen nada, y d2 conserva
	// exactamente la fila preexistente (no la reemplazó, no se agregó otra).
	for _, d := range []time.Time{d1, d3} {
		written, ferr := daos.NewGroupAssignmentDao(db).FindByGroupAndDates(nil, groupA.ID, []time.Time{d})
		require.NoError(t, ferr)
		assert.Empty(t, written, "all-or-nothing: ninguna fecha sin colisión debe quedar escrita")
	}
	writtenD2, ferr := daos.NewGroupAssignmentDao(db).FindByGroupAndDates(nil, groupA.ID, []time.Time{d2})
	require.NoError(t, ferr)
	require.Len(t, writtenD2, 1, "d2 debe conservar exactamente su fila preexistente, intacta")
	assert.Equal(t, preExisting.ID, writtenD2[0].ID)
}
