package services

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"simple-arq-golang/cmd/api/daos"
	"simple-arq-golang/cmd/api/domains/dbs"
	"simple-arq-golang/cmd/api/testutils"
)

// Fixture de member-calendar collision: 1 corredor miembro de DOS grupos de
// DOS equipos con DOS dueños distintos (spec §9.3, tercera fila de la tabla:
// "un corredor en dos teams de dueños distintos" es exactamente el caso que
// no se puede bloquear en escritura, porque ningún entrenador ve el
// calendario del otro). Un tercer grupo, mismo equipo que el primero, para el
// caso "mismo grupo no cuenta" (ya lo impide el guard de escritura, Tarea
// 14 — acá se verifica que la lectura tampoco lo reporte si de algún modo
// quedó guardado).
func setupMemberCollision(t *testing.T) (svc *calendarService, calDao daos.GroupAssignmentDaoInterface, runner *dbs.User, ownerA, ownerB *dbs.User, gA, gB, gA2 *dbs.Group) {
	t.Helper()
	db := testutils.SetupTestDB(t)
	runner = &dbs.User{Name: "Test", Surname: "Runner", Email: "member-collision-runner@test.com", DNI: "51000130", BirthDate: time.Date(1995, 1, 1, 0, 0, 0, 0, time.UTC), Password: "hashed"}
	require.NoError(t, db.Create(runner).Error)
	ownerA = &dbs.User{Name: "Test", Surname: "OwnerA", Email: "member-collision-ownerA@test.com", DNI: "51000131", BirthDate: time.Date(1990, 1, 1, 0, 0, 0, 0, time.UTC), Password: "hashed"}
	require.NoError(t, db.Create(ownerA).Error)
	ownerB = &dbs.User{Name: "Test", Surname: "OwnerB", Email: "member-collision-ownerB@test.com", DNI: "51000132", BirthDate: time.Date(1990, 1, 1, 0, 0, 0, 0, time.UTC), Password: "hashed"}
	require.NoError(t, db.Create(ownerB).Error)

	teamA := &dbs.Team{Name: "Equipo A member-collision", MaxMembers: 10, OwnerID: ownerA.ID}
	require.NoError(t, db.Create(teamA).Error)
	teamB := &dbs.Team{Name: "Equipo B member-collision", MaxMembers: 10, OwnerID: ownerB.ID}
	require.NoError(t, db.Create(teamB).Error)

	gA = &dbs.Group{Name: "Grupo A member-collision", TeamID: teamA.ID, IsMain: true}
	require.NoError(t, db.Create(gA).Error)
	gA2 = &dbs.Group{Name: "Grupo A2 member-collision", TeamID: teamA.ID, IsMain: false}
	require.NoError(t, db.Create(gA2).Error)
	gB = &dbs.Group{Name: "Grupo B member-collision", TeamID: teamB.ID, IsMain: true}
	require.NoError(t, db.Create(gB).Error)

	// El corredor es miembro activo de los tres grupos.
	require.NoError(t, db.Create(&dbs.GroupUser{GroupID: gA.ID, UserID: runner.ID, DateStart: time.Now()}).Error)
	require.NoError(t, db.Create(&dbs.GroupUser{GroupID: gA2.ID, UserID: runner.ID, DateStart: time.Now()}).Error)
	require.NoError(t, db.Create(&dbs.GroupUser{GroupID: gB.ID, UserID: runner.ID, DateStart: time.Now()}).Error)

	calDao = daos.NewGroupAssignmentDao(db)
	svc = NewCalendarService(calDao, daos.NewGroupDao(db), daos.NewTeamDao(db), daos.NewGroupUserDao(db), nil, nil, nil, nil, db).(*calendarService)
	return
}

// TestMemberCalendar_ColisionCrossTeam: el corredor está en gA (equipo A,
// dueño A) y gB (equipo B, dueño B); ambos grupos tienen una presencial que se
// pisa el mismo día. Las dos filas del resultado deben traer
// presencial_collision con type "cross_team" — ningún entrenador individual
// podría haber bloqueado esto en escritura (spec §9.3).
func TestMemberCalendar_ColisionCrossTeam(t *testing.T) {
	svc, calDao, runner, _, _, gA, gB, _ := setupMemberCollision(t)

	date := time.Date(2026, 11, 10, 0, 0, 0, 0, time.UTC)
	require.NoError(t, insertAssignment(calDao, presencialDay(gA.ID, date, 9, 0, 10, 0)))
	require.NoError(t, insertAssignment(calDao, presencialDay(gB.ID, date, 9, 30, 11, 0)))

	resp, err := svc.MemberCalendar(nil, runner.ID, date, date)

	require.NoError(t, err)
	require.Len(t, resp, 2)
	for _, item := range resp {
		require.NotNil(t, item.PresencialCollision, "día del grupo %d debe traer collision", item.GroupID)
		assert.Equal(t, "cross_team", item.PresencialCollision.Type)
		require.Len(t, item.PresencialCollision.Conflicts, 1)
		other := gA.ID
		if item.GroupID == gA.ID {
			other = gB.ID
		}
		assert.Equal(t, other, item.PresencialCollision.Conflicts[0].GroupID)
	}
}

// TestMemberCalendar_SinColision_Ausente: sin superposición, el campo no
// viene (nil, omitido en el JSON por el omitempty del tag).
func TestMemberCalendar_SinColision_Ausente(t *testing.T) {
	svc, calDao, runner, _, _, gA, gB, _ := setupMemberCollision(t)

	date := time.Date(2026, 11, 10, 0, 0, 0, 0, time.UTC)
	require.NoError(t, insertAssignment(calDao, presencialDay(gA.ID, date, 9, 0, 10, 0)))
	require.NoError(t, insertAssignment(calDao, presencialDay(gB.ID, date, 15, 0, 16, 0)))

	resp, err := svc.MemberCalendar(nil, runner.ID, date, date)

	require.NoError(t, err)
	require.Len(t, resp, 2)
	for _, item := range resp {
		assert.Nil(t, item.PresencialCollision, "sin superposición no debe traer collision")
	}
}

// TestMemberCalendar_NoBloquea: el GET responde 200 (nil error) aunque haya
// colisión — es un aviso de lectura, nunca un guard de escritura (spec
// §9.3). El mutation token: si alguna implementación errónea decidiera
// devolver un error/409 ante colisión, este test lo mataría.
func TestMemberCalendar_NoBloquea(t *testing.T) {
	svc, calDao, runner, _, _, gA, gB, _ := setupMemberCollision(t)

	date := time.Date(2026, 11, 10, 0, 0, 0, 0, time.UTC)
	require.NoError(t, insertAssignment(calDao, presencialDay(gA.ID, date, 9, 0, 10, 0)))
	require.NoError(t, insertAssignment(calDao, presencialDay(gB.ID, date, 9, 30, 11, 0)))

	resp, err := svc.MemberCalendar(nil, runner.ID, date, date)

	require.NoError(t, err, "member-calendar nunca devuelve error por una colisión: es un aviso, no un guard")
	require.Len(t, resp, 2)
	// Confirma que hubo colisión real detectada (si no, el test anterior ya
	// cubre "sin colisión no pasa nada" y este no estaría verificando lo que
	// dice verificar).
	found := false
	for _, item := range resp {
		if item.PresencialCollision != nil {
			found = true
		}
	}
	assert.True(t, found, "esperaba una colisión real detectada para que el 200 sea una afirmación con sentido")
}

// TestMemberCalendar_MismoGrupo_NoCuenta: dos filas del MISMO grupo (gA) que
// se superpondrían en horario no se reportan como colisión de lectura. La
// Tarea 14 ya impide guardar dos presenciales superpuestas del mismo grupo
// en escritura, pero si de algún modo quedaran dos filas así (datos legacy,
// o un bug de otra parte del sistema), classifyPresencialConflicts no debe
// tratarlas como conflicto de OTRO grupo — el campo GroupID de la
// colisión apunta siempre a un group_id DISTINTO del día que la porta.
// Mutation que este test mata: si el filtro "c.GroupID == d.GroupID →
// continue" (línea `if c.GroupID == d.GroupID { continue }`) se borrara o
// invirtiera, este test empezaría a ver PresencialCollision no-nil.
func TestMemberCalendar_MismoGrupo_NoCuenta(t *testing.T) {
	svc, calDao, runner, _, _, gA, _, _ := setupMemberCollision(t)

	date := time.Date(2026, 11, 10, 0, 0, 0, 0, time.UTC)
	// Dos filas del MISMO grupo gA, superpuestas en horario — escenario que
	// el guard de escritura normalmente rechazaría, insertado directo por
	// DAO para simular datos que lo esquivaron.
	require.NoError(t, insertAssignment(calDao, presencialDay(gA.ID, date, 9, 0, 10, 0)))
	require.NoError(t, insertAssignment(calDao, presencialDay(gA.ID, date, 9, 30, 11, 0)))

	resp, err := svc.MemberCalendar(nil, runner.ID, date, date)

	require.NoError(t, err)
	require.Len(t, resp, 2)
	for _, item := range resp {
		assert.Nil(t, item.PresencialCollision, "dos filas del mismo grupo no son una colisión ENTRE grupos")
	}
}

// TestMemberCalendar_OtherEsCandidato: una charla presencial (kind "other")
// colisiona con un entrenamiento presencial de otro grupo igual que dos
// trainings (Ruling E16.2 / spec §7.2: is_presencial manda, no kind). Si el
// filtro de candidatos volviera a mirar kind=='training', este test se
// rompe.
func TestMemberCalendar_OtherEsCandidato(t *testing.T) {
	svc, calDao, runner, _, _, gA, gB, _ := setupMemberCollision(t)

	date := time.Date(2026, 11, 10, 0, 0, 0, 0, time.UTC)
	require.NoError(t, insertAssignment(calDao, presencialDay(gA.ID, date, 19, 0, 20, 0)))
	fromOther := time.Date(2026, 11, 10, 19, 30, 0, 0, time.UTC)
	toOther := time.Date(2026, 11, 10, 20, 30, 0, 0, time.UTC)
	other := "Charla de nutrición"
	require.NoError(t, insertAssignment(calDao, &dbs.GroupAssignment{
		GroupID: gB.ID, Date: date, Kind: "other", OtherName: &other,
		IsPresencial: true, TimeFrom: &fromOther, TimeTo: &toOther,
	}))

	resp, err := svc.MemberCalendar(nil, runner.ID, date, date)

	require.NoError(t, err)
	require.Len(t, resp, 2)
	for _, item := range resp {
		require.NotNil(t, item.PresencialCollision, "charla presencial other debe disparar la colisión igual que un training")
		assert.Equal(t, "cross_team", item.PresencialCollision.Type)
	}
}

// TestNextSession_SinHorarioPrimero: un día con una asignación SIN horario
// (en gA) y otra a las 18:00 (en gB), ambas training, mismo día, futuro
// suficiente para no depender de la hora real de corrida. Spec §8.5:
// `ORDER BY date, time_from NULLS FIRST` — "en cualquier momento del día" se
// considera antes que una hora fija, así que next_training debe resolver a
// la asignación SIN horario (gA). Mutation que mata: si el ORDER BY volviera
// a NULLS LAST (o a ASC sin el NULLS FIRST explícito, que en Postgres por
// default es NULLS LAST en ASC), la fila de gB a las 18:00 ganaría el
// DISTINCT ON por kind y este test fallaría.
func TestNextSession_SinHorarioPrimero(t *testing.T) {
	svc, calDao, runner, _, _, gA, gB, _ := setupMemberCollision(t)
	date := time.Now().AddDate(0, 0, 5)
	date = time.Date(date.Year(), date.Month(), date.Day(), 0, 0, 0, 0, time.UTC)

	untimed := &dbs.GroupAssignment{GroupID: gA.ID, Date: date, Kind: "training"}
	require.NoError(t, insertAssignment(calDao, untimed))
	from := time.Date(date.Year(), date.Month(), date.Day(), 18, 0, 0, 0, time.UTC)
	to := time.Date(date.Year(), date.Month(), date.Day(), 19, 0, 0, 0, time.UTC)
	require.NoError(t, insertAssignment(calDao, &dbs.GroupAssignment{GroupID: gB.ID, Date: date, Kind: "training", TimeFrom: &from, TimeTo: &to}))

	resp, err := svc.NextSession(nil, runner.ID)

	require.NoError(t, err)
	require.NotNil(t, resp.NextTraining)
	assert.Equal(t, gA.ID, resp.NextTraining.GroupID, "la asignación sin horario debe ganar sobre la de las 18:00")
}

// TestNextPresencialSession_PrimeraDelDia: dos presenciales el mismo día
// (08:00 y 18:00) en grupos DISTINTOS administrados por el mismo dueño —
// NextPresencialSession opera sobre groupDao.FindByOwnerID, así que acá se
// arma un fixture de dueño único con dos grupos propios, no el fixture de
// member-collision (que reparte los grupos entre dos dueños a propósito).
// Debe devolver la de time_from menor (08:00). Mutation que mata: invertir
// el ORDER BY de FindNextPresencialForGroups (time_from DESC) haría que esta
// prueba devuelva la de 18:00.
func TestNextPresencialSession_PrimeraDelDia(t *testing.T) {
	svc, calDao, owner, _, _, gA, gB, _ := setupAdministeredCalendar(t)
	date := time.Now().AddDate(0, 0, 5)
	date = time.Date(date.Year(), date.Month(), date.Day(), 0, 0, 0, 0, time.UTC)

	require.NoError(t, insertAssignment(calDao, presencialDay(gA.ID, date, 18, 0, 19, 0)))
	require.NoError(t, insertAssignment(calDao, presencialDay(gB.ID, date, 8, 0, 9, 0)))

	resp, err := svc.NextPresencialSession(nil, owner.ID)

	require.NoError(t, err)
	require.NotNil(t, resp)
	assert.Equal(t, gB.ID, resp.GroupID, "la presencial de las 08:00 debe ganar sobre la de las 18:00")
	require.NotNil(t, resp.PresencialTimeFrom)
	assert.Equal(t, "08:00", *resp.PresencialTimeFrom)
}
