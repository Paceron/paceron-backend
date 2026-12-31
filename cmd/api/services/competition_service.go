package services

// Competencias (gamificacion-core E4.1, D8/D9). CRUD + moderación + cierre:
// E4.2 computa winners al cerrar (metric por ventana; route con matching D10),
// stamps a los ganadores, unseen por participante y push best-effort a todos.

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gin-gonic/gin"

	"simple-arq-golang/cmd/api/daos"
	"simple-arq-golang/cmd/api/domains/competition"
	"simple-arq-golang/cmd/api/domains/constants"
	"simple-arq-golang/cmd/api/domains/dbs"
	"simple-arq-golang/cmd/api/domains/runnersession"
	"simple-arq-golang/cmd/api/infrastructure/customlogger"
	"simple-arq-golang/cmd/api/restclients/expopushclient"
	"simple-arq-golang/cmd/api/utils/gametime"
	"simple-arq-golang/cmd/api/utils/routematch"
)

var (
	ErrCompetitionInvalid   = errors.New("datos de competencia inválidos")
	ErrCompetitionForbidden = errors.New("no tenés permisos para operar sobre esta competencia")
	ErrCompetitionConflict  = errors.New("transición de estado inválida")
)

// métricas válidas para type=metric: las mismas fuente de feedback (D6/D7).
var validCompetitionMetrics = []string{"distance", "duration", "pace", "peak_speed"}

// límites de rutas y radius (spec 4b, D4/D5).
const (
	maxRouteVertices     = 500
	maxRouteLengthMeters = 100000.0
	minAcceptanceRadiusM = 5.0
	maxAcceptanceRadiusM = 500.0
)

type CompetitionServiceInterface interface {
	Create(ctx *gin.Context, callerID, teamID int64, req competition.CreateCompetitionRequest) (*competition.CompetitionResponse, error)
	Approve(ctx *gin.Context, callerID, competitionID int64) (*competition.CompetitionResponse, error)
	Reject(ctx *gin.Context, callerID, competitionID int64, reason *string) (*competition.CompetitionResponse, error)
	Cancel(ctx *gin.Context, callerID, competitionID int64) (*competition.CompetitionResponse, error)
	ListByTeam(ctx *gin.Context, callerID, teamID int64, status string, groupID *int64) (*competition.CompetitionsListResponse, error)
	// ListByParticipant lista las competencias en las que participa el usuario, en
	// todos sus equipos. Solo las propias (403 si el target es otro).
	ListByParticipant(ctx *gin.Context, callerID, targetID int64, status string) (*competition.MyCompetitionsResponse, error)
	Get(ctx *gin.Context, callerID, competitionID int64) (*competition.CompetitionDetailResponse, error)
	// ListAttempts lista los intentos de un atleta en la competencia (Gap 36
	// D4): guard 404 → miembro-u-owner 403, sin guard de tipo/status. Sin
	// atleta explícito lista los del caller; un atleta no-participante
	// devuelve data vacía (la lectura no exige participación).
	ListAttempts(ctx *gin.Context, callerID, competitionID, athleteUserID int64) (*competition.CompetitionAttemptsResponse, error)
	// Close aplica el cierre (status finished + efectos): devuelve la respuesta
	// y los session_instance_ids de los intentos registrados de la competencia
	// para el control:competition_finished del controller (D9); sin intentos
	// = slice vacío.
	Close(ctx *gin.Context, callerID, competitionID int64) (*competition.CompetitionResponse, []int64, error)
	// CreateAttempt registra el intento de una competencia route
	// (competencias-ruta-intake D2): guards en orden 404 → 400 type → 400
	// status → 403 → 400 doble intento, luego insert runner_session wip
	// tagueado con competition_id y la instancia sintética (compartida). NO
	// pasa por el service/gate presencial de runner sessions: la instancia
	// sintética no tiene día de calendario y ese gate no aplica.
	CreateAttempt(ctx *gin.Context, callerID, competitionID int64) (*dbs.RunnerSession, error)
}

type competitionService struct {
	dao              daos.CompetitionDAOInterface
	pushTokenDao     daos.PushTokenDaoInterface
	pushClient       expopushclient.ExpoPushClientInterface
	runnerSessionDao daos.RunnerSessionDAOInterface
	// asyncHook despacha el fan-out de push fuera del camino de respuesta;
	// los tests lo reemplazan por una ejecución síncrona.
	asyncHook func(func())
}

// NewCompetitionService crea el service de competencias. runnerSessionDao es
// variadic opcional: los call sites históricos de tres argumentos quedan
// intactos (el wiring futuro puede dejar de pasarle el runner DAO, el intake
// del intento no lo usa desde Gap 36).
func NewCompetitionService(dao daos.CompetitionDAOInterface, pushTokenDao daos.PushTokenDaoInterface, pushClient expopushclient.ExpoPushClientInterface, runnerSessionDao ...daos.RunnerSessionDAOInterface) CompetitionServiceInterface {
	svc := &competitionService{dao: dao, pushTokenDao: pushTokenDao, pushClient: pushClient}
	if len(runnerSessionDao) > 0 && runnerSessionDao[0] != nil {
		svc.runnerSessionDao = runnerSessionDao[0]
	}
	return svc
}

func (s *competitionService) Create(ctx *gin.Context, callerID, teamID int64, req competition.CreateCompetitionRequest) (*competition.CompetitionResponse, error) {
	if err := validateCreateRequest(req); err != nil {
		return nil, err
	}
	name, err := normalizeCompetitionName(req.Name)
	if err != nil {
		return nil, err
	}
	if req.GroupID != nil {
		belongs, err := s.dao.GroupBelongsToTeam(ctx, *req.GroupID, teamID)
		if err != nil {
			return nil, fmt.Errorf("error al crear la competencia")
		}
		if !belongs {
			return nil, fmt.Errorf("%w: group_id no pertenece al equipo", ErrCompetitionInvalid)
		}
	}

	// Guard: sin ser owner ni miembro el DAO de competencias no se toca (403).
	// El owner_id del team resuelve también si el caller es el entrenador
	// (F5: la exclusión del owner de participants no depende del caller).
	teamOwnerID, err := s.dao.TeamOwnerID(ctx, teamID)
	if err != nil {
		return nil, fmt.Errorf("error al crear la competencia")
	}
	status := competition.StatusPendingApproval
	role := competition.CreatorRoleRunner
	if callerID == teamOwnerID {
		status = competition.StatusActive
		role = competition.CreatorRoleTrainer
	} else {
		isMember, err := s.dao.IsTeamGroupMember(ctx, teamID, callerID)
		if err != nil {
			return nil, fmt.Errorf("error al crear la competencia")
		}
		if !isMember {
			return nil, ErrCompetitionForbidden
		}
	}

	// Participantes: únicos, >= 2, todos miembros del team, sin el trainer.
	seen := make(map[int64]bool, len(req.ParticipantIDs))
	unique := make([]int64, 0, len(req.ParticipantIDs))
	for _, id := range req.ParticipantIDs {
		if id <= 0 || seen[id] {
			return nil, fmt.Errorf("%w: participants debe ir sin duplicados ni ids negativos", ErrCompetitionInvalid)
		}
		seen[id] = true
		unique = append(unique, id)
	}
	if len(unique) < 2 {
		return nil, fmt.Errorf("%w: al menos 2 participantes distintos", ErrCompetitionInvalid)
	}
	memberCount, err := s.dao.CountTeamGroupMembers(ctx, teamID, unique)
	if err != nil {
		return nil, fmt.Errorf("error al crear la competencia")
	}
	if int(memberCount) != len(unique) {
		return nil, fmt.Errorf("%w: todos los participantes deben ser miembros activos del equipo", ErrCompetitionInvalid)
	}

	// El owner del team (el entrenador) no compite: excluido de los
	// participants siempre —también cuando el creador es un corredor (F5).
	if teamOwnerID > 0 {
		for _, id := range unique {
			if id == teamOwnerID {
				return nil, fmt.Errorf("%w: el entrenador no compite (no puede estar entre los participantes)", ErrCompetitionInvalid)
			}
		}
	}

	comp := &dbs.Competition{
		Name:                   name,
		TeamID:                 teamID,
		GroupID:                req.GroupID,
		Type:                   req.Type,
		Metric:                 req.Metric,
		StartAt:                req.StartAt,
		EndAt:                  req.EndAt,
		RouteGeoJSON:           req.RouteGeoJSON,
		AcceptanceRadiusMeters: req.AcceptanceRadiusMeters,
		MaxAttempts:            req.MaxAttempts,
		CreatedByUserID:        callerID,
		CreatedByRole:          role,
		Status:                 status,
	}
	if req.Type == competition.TypeRoute {
		// Branch route (competencias-ruta-intake D1): el Create tx-extendido
		// del DAO arma dentro de la MISMA transacción la instancia sintética
		// del intento y persiste route_session_instance_id. Un fallo en la
		// instancia revierte también competencia + participantes.
		err = s.dao.CreateWithInstance(ctx, comp, unique)
	} else {
		err = s.dao.Create(ctx, comp, unique)
	}
	if err != nil {
		customlogger.Error(ctx, "error creating competition", err, customlogger.TagMethod("CompetitionCreate"))
		return nil, fmt.Errorf("error al crear la competencia")
	}
	resp := toCompetitionResponse(comp, unique, nil)
	// attempts_used/can_attempt del caller-creador: 0/false para el corredor
	// (participante, recién alta sin intentos), null/false para el trainer
	// (no compite) — D7 coherente con el momento del alta.
	if err := s.fillAttemptFields(ctx, resp, comp, callerID); err != nil {
		customlogger.Error(ctx, "error filling competition attempt fields", err, customlogger.TagMethod("CompetitionCreate"))
		return nil, fmt.Errorf("error al crear la competencia")
	}
	if status == competition.StatusPendingApproval {
		appNotifier.Run("CompetitionProposed", func() {
			appNotifier.Send([]int64{teamOwnerID}, Notice{
				Type: "competition_proposed", Title: "Hay una competencia para revisar",
				Body:  competitionLabel(comp, "Una competencia nueva") + " espera tu aprobación.",
				Route: fmt.Sprintf("/teams/%d?tab=competencias&focus=%d", teamID, comp.ID),
			})
		})
	}
	return resp, nil
}

// CreateAttempt registra el intento de una competencia route (Gap 36,
// intentos múltiples): los guards de cabeza quedan (404 → 400 type → 400
// status → 403 → guard de instancia compartida) y el límite/doble intento lo
// arbitra el DAO en su transacción (count >= max_attempts / ON CONFLICT) que
// también materializa la instancia del intento. Sin gate presencial ni rango
// temporal: la instancia sintética no tiene día y route no usa ventana.
// Sentinels del DAO → ErrCompetitionInvalid (mismo mapping 400 del controller).
func (s *competitionService) CreateAttempt(ctx *gin.Context, callerID, competitionID int64) (*dbs.RunnerSession, error) {
	comp, err := s.dao.FindByID(ctx, competitionID)
	if err != nil {
		return nil, err
	}
	if comp.Type != competition.TypeRoute {
		return nil, fmt.Errorf("%w: solo las competencias de ruta admiten intentos", ErrCompetitionInvalid)
	}
	if comp.Status != competition.StatusActive {
		return nil, fmt.Errorf("%w: la competencia no está activa", ErrCompetitionInvalid)
	}
	isParticipant, err := s.dao.IsParticipant(ctx, competitionID, callerID)
	if err != nil {
		return nil, fmt.Errorf("error al registrar el intento")
	}
	if !isParticipant {
		return nil, ErrCompetitionForbidden
	}
	if comp.RouteSessionInstanceID == nil {
		return nil, fmt.Errorf("%w: la competencia no tiene instancia de ruta asignada", ErrCompetitionInvalid)
	}
	attempt, err := s.dao.CreateAttemptSession(ctx, comp, callerID)
	if err != nil {
		if errors.Is(err, daos.ErrCompetitionAttemptLimit) {
			return nil, fmt.Errorf("%w: %s", ErrCompetitionInvalid, daos.ErrCompetitionAttemptLimit.Error())
		}
		if errors.Is(err, daos.ErrCompetitionAttemptConflict) {
			return nil, fmt.Errorf("%w: %s", ErrCompetitionInvalid, daos.ErrCompetitionAttemptConflict.Error())
		}
		customlogger.Error(ctx, "error creating competition attempt", err, customlogger.TagMethod("CompetitionCreateAttempt"))
		return nil, fmt.Errorf("error al registrar el intento")
	}
	return attempt, nil
}

// normalizeCompetitionName recorta espacios y valida el largo. Vacío o ausente
// queda NULL: una app anterior al campo sigue pudiendo crear competencias.
func normalizeCompetitionName(name *string) (*string, error) {
	if name == nil {
		return nil, nil
	}
	trimmed := strings.TrimSpace(*name)
	if trimmed == "" {
		return nil, nil
	}
	if utf8.RuneCountInString(trimmed) > competition.MaxNameLength {
		return nil, fmt.Errorf("%w: el nombre no puede superar los %d caracteres", ErrCompetitionInvalid, competition.MaxNameLength)
	}
	return &trimmed, nil
}

// validateCreateRequest aplica las reglas cruzadas del spec: metric exige
// metric + end_at > start_at; route exige route_geojson (parseable, ≤500
// vértices, ≤100 km) + radius en [5, 500]; max_attempts solo route, si viene
// entero >= 1 (NULL = sin límite).
func validateCreateRequest(req competition.CreateCompetitionRequest) error {
	if req.Type != competition.TypeMetric && req.Type != competition.TypeRoute {
		return fmt.Errorf("%w: type debe ser metric o route", ErrCompetitionInvalid)
	}
	if req.StartAt.IsZero() {
		return fmt.Errorf("%w: start_at es obligatorio", ErrCompetitionInvalid)
	}
	switch req.Type {
	case competition.TypeMetric:
		if req.Metric == nil || *req.Metric == "" {
			return fmt.Errorf("%w: type=metric exige metric", ErrCompetitionInvalid)
		}
		validMetric := false
		for _, m := range validCompetitionMetrics {
			if m == *req.Metric {
				validMetric = true
			}
		}
		if !validMetric {
			return fmt.Errorf("%w: metric debe ser una de: distance, duration, pace, peak_speed", ErrCompetitionInvalid)
		}
		if req.EndAt == nil {
			return fmt.Errorf("%w: type=metric exige end_at posterior a start_at", ErrCompetitionInvalid)
		}
		if !req.EndAt.After(req.StartAt) {
			return fmt.Errorf("%w: end_at debe ser posterior a start_at", ErrCompetitionInvalid)
		}
		if req.RouteGeoJSON != nil || req.AcceptanceRadiusMeters != nil {
			return fmt.Errorf("%w: type=metric no admite route_geojson ni acceptance_radius_meters", ErrCompetitionInvalid)
		}
		if req.MaxAttempts != nil {
			return fmt.Errorf("%w: type=metric no admite max_attempts", ErrCompetitionInvalid)
		}
	case competition.TypeRoute:
		if req.RouteGeoJSON == nil || *req.RouteGeoJSON == "" {
			return fmt.Errorf("%w: type=route exige route_geojson", ErrCompetitionInvalid)
		}
		vertices, err := routematch.ParseLineString(*req.RouteGeoJSON)
		if err != nil {
			return fmt.Errorf("%w: la ruta GeoJSON no es válida", ErrCompetitionInvalid)
		}
		if len(vertices) > maxRouteVertices {
			return fmt.Errorf("%w: la ruta admite hasta 500 puntos", ErrCompetitionInvalid)
		}
		if routematch.LineStringLength(vertices) > maxRouteLengthMeters {
			return fmt.Errorf("%w: la ruta no puede superar los 100 km", ErrCompetitionInvalid)
		}
		if req.AcceptanceRadiusMeters == nil ||
			*req.AcceptanceRadiusMeters < minAcceptanceRadiusM ||
			*req.AcceptanceRadiusMeters > maxAcceptanceRadiusM {
			return fmt.Errorf("%w: el radio de aceptación debe estar entre 5 y 500 metros", ErrCompetitionInvalid)
		}
		if req.Metric != nil {
			return fmt.Errorf("%w: type=route no admite metric", ErrCompetitionInvalid)
		}
		if req.MaxAttempts != nil && *req.MaxAttempts < 1 {
			return fmt.Errorf("%w: max_attempts debe ser un entero mayor o igual a 1", ErrCompetitionInvalid)
		}
	}
	if req.EndAt != nil && !req.EndAt.After(req.StartAt) {
		return fmt.Errorf("%w: end_at debe ser posterior a start_at", ErrCompetitionInvalid)
	}
	return nil
}

// resolvedCompetition empaca los batch-read de la competencia un detalle.
type competitionBundle struct {
	comp         *dbs.Competition
	participants []int64
	winners      []int64

	// Reutilización request-local del Close (D5): las lecturas que calculan
	// winners alimentan también la respuesta. El flag distingue "no leído" de
	// "leído vacío"; Finish solo escribe gamificación, así que el snapshot de
	// feedback/runner sessions no cambia entre ambos usos.
	metricAgg       []dbs.CompetitionMetricAgg
	metricAggLoaded bool
	routeReads      *routeAttemptsRead
}

// routeAttemptsRead es el resultado ya leído de los intentos route: intentos
// matcheados para winners/progress e instancias registradas para los canales.
type routeAttemptsRead struct {
	attempts              []competitionRouteAttempt
	registeredInstanceIDs []int64
}

func (s *competitionService) loadBundle(ctx *gin.Context, id int64) (*competitionBundle, error) {
	comp, err := s.dao.FindByID(ctx, id)
	if err != nil {
		return nil, err
	}
	participants, winners, err := s.loadMembers(ctx, []int64{comp.ID})
	if err != nil {
		return nil, err
	}
	return &competitionBundle{comp: comp, participants: participants[comp.ID], winners: winners[comp.ID]}, nil
}

func (s *competitionService) loadMembers(ctx *gin.Context, ids []int64) (map[int64][]int64, map[int64][]int64, error) {
	pRows, err := s.dao.ListParticipantsByCompetitionIDs(ctx, ids)
	if err != nil {
		return nil, nil, err
	}
	wRows, err := s.dao.ListWinnersByCompetitionIDs(ctx, ids)
	if err != nil {
		return nil, nil, err
	}
	participants := make(map[int64][]int64, len(ids))
	for _, r := range pRows {
		participants[r.CompetitionID] = append(participants[r.CompetitionID], r.UserID)
	}
	winners := make(map[int64][]int64, len(ids))
	for _, r := range wRows {
		winners[r.CompetitionID] = append(winners[r.CompetitionID], r.UserID)
	}
	for i := range ids {
		if participants[ids[i]] == nil {
			participants[ids[i]] = []int64{}
		}
		if winners[ids[i]] == nil {
			winners[ids[i]] = []int64{}
		}
	}
	return participants, winners, nil
}

func (s *competitionService) Approve(ctx *gin.Context, callerID, competitionID int64) (*competition.CompetitionResponse, error) {
	bundle, guardErr := s.moderationGuard(ctx, callerID, competitionID)
	if guardErr != nil {
		return nil, guardErr
	}
	updated, err := s.dao.Approve(ctx, competitionID, callerID)
	if err != nil {
		customlogger.Error(ctx, "error approving competition", err, customlogger.TagMethod("CompetitionApprove"))
		return nil, fmt.Errorf("error al aprobar la competencia")
	}
	if !updated {
		return nil, fmt.Errorf("%w: solo se puede aprobar una competencia en pending_approval", ErrCompetitionConflict)
	}
	// Respuesta armada desde el bundle ya cargado: la consulta con re-guard
	// del detalle puede 403 cuando el caller es trainer creador no-owner (o
	// cualquier caso de guard distinto), y no hay razón para releer.
	bundle.comp.Status = competition.StatusActive
	bundle.comp.ApprovedByUserID = &callerID
	s.notifyCreator(bundle.comp, "Competencia aprobada", fmt.Sprintf("%s fue aprobada y ya está activa.", competitionLabel(bundle.comp, "Tu competencia")), "competition_approved")
	resp, err := s.detailResponse(ctx, bundle, callerID)
	if err != nil {
		return nil, fmt.Errorf("error al consultar la competencia")
	}
	return resp, nil
}

func (s *competitionService) Reject(ctx *gin.Context, callerID, competitionID int64, reason *string) (*competition.CompetitionResponse, error) {
	bundle, guardErr := s.moderationGuard(ctx, callerID, competitionID)
	if guardErr != nil {
		return nil, guardErr
	}
	updated, err := s.dao.Reject(ctx, competitionID, reason)
	if err != nil {
		customlogger.Error(ctx, "error rejecting competition", err, customlogger.TagMethod("CompetitionReject"))
		return nil, fmt.Errorf("error al rechazar la competencia")
	}
	if !updated {
		return nil, fmt.Errorf("%w: solo se puede rechazar una competencia en pending_approval", ErrCompetitionConflict)
	}
	bundle.comp.Status = competition.StatusRejected
	bundle.comp.RejectionReason = reason
	s.notifyCreator(bundle.comp, "Competencia rechazada", fmt.Sprintf("%s fue rechazada.", competitionLabel(bundle.comp, "Tu competencia propuesta")), "competition_rejected")
	resp, err := s.detailResponse(ctx, bundle, callerID)
	if err != nil {
		return nil, fmt.Errorf("error al consultar la competencia")
	}
	return resp, nil
}

// moderationGuard resuelve 404 y el guard de moderación (owner del team, o el
// trainer creador como caso defensivo) antes de tocar DAO de escritura.
func (s *competitionService) moderationGuard(ctx *gin.Context, callerID, competitionID int64) (*competitionBundle, error) {
	comp, err := s.dao.FindByID(ctx, competitionID)
	if err != nil {
		return nil, err
	}
	isOwner, err := s.dao.IsTeamOwner(ctx, comp.TeamID, callerID)
	if err != nil {
		return nil, fmt.Errorf("error al moderar la competencia")
	}
	isTrainerCreator := comp.CreatedByRole == competition.CreatorRoleTrainer && comp.CreatedByUserID == callerID
	if !isOwner && !isTrainerCreator {
		return nil, ErrCompetitionForbidden
	}
	participants, winners, err := s.loadMembers(ctx, []int64{comp.ID})
	if err != nil {
		return nil, fmt.Errorf("error al moderar la competencia")
	}
	return &competitionBundle{comp: comp, participants: participants[comp.ID], winners: winners[comp.ID]}, nil
}

func (s *competitionService) Cancel(ctx *gin.Context, callerID, competitionID int64) (*competition.CompetitionResponse, error) {
	comp, err := s.dao.FindByID(ctx, competitionID)
	if err != nil {
		return nil, err
	}
	// Solo el creador corredor cancela; el owner NO puede (spec: "solo el
	// creador corredor, solo sobre pending").
	if !(comp.CreatedByUserID == callerID && comp.CreatedByRole == competition.CreatorRoleRunner) {
		return nil, ErrCompetitionForbidden
	}
	if comp.Status != competition.StatusPendingApproval {
		return nil, fmt.Errorf("%w: solo se puede cancelar una competencia en pending_approval", ErrCompetitionConflict)
	}
	// Race-safe igual que Approve: el DELETE del DAO lleva el guard de status
	// en el SQL; 0 filas = el owner aprobó la competencia interleavado (F1).
	deleted, err := s.dao.Delete(ctx, competitionID)
	if err != nil {
		customlogger.Error(ctx, "error deleting competition", err, customlogger.TagMethod("CompetitionCancel"))
		return nil, fmt.Errorf("error al cancelar la competencia")
	}
	if !deleted {
		return nil, fmt.Errorf("%w: solo se puede cancelar una competencia en pending_approval", ErrCompetitionConflict)
	}
	return nil, nil
}

func (s *competitionService) ListByTeam(ctx *gin.Context, callerID, teamID int64, status string, groupID *int64) (*competition.CompetitionsListResponse, error) {
	statusFilter, err := parseStatusFilter(status)
	if err != nil {
		return nil, err
	}

	// Guard: miembro de algún grupo del team O owner (403 otro caso).
	isMember, err := s.dao.IsTeamGroupMember(ctx, teamID, callerID)
	if err != nil {
		return nil, fmt.Errorf("error al consultar las competencias")
	}
	if !isMember {
		isOwner, err := s.dao.IsTeamOwner(ctx, teamID, callerID)
		if err != nil {
			return nil, fmt.Errorf("error al consultar las competencias")
		}
		if !isOwner {
			return nil, ErrCompetitionForbidden
		}
	}

	hasUnseen, err := s.dao.HasUnseenTeam(ctx, callerID, teamID)
	if err != nil {
		return nil, fmt.Errorf("error al consultar las competencias")
	}
	comps, err := s.dao.ListByTeam(ctx, teamID, statusFilter, groupID)
	if err != nil {
		customlogger.Error(ctx, "error listing competitions", err, customlogger.TagMethod("CompetitionListByTeam"))
		return nil, fmt.Errorf("error al consultar las competencias")
	}
	items, err := s.toListItems(ctx, comps, callerID)
	if err != nil {
		return nil, err
	}
	return &competition.CompetitionsListResponse{Data: items, HasUnseen: hasUnseen}, nil
}

// ListByParticipant devuelve, de todos los equipos del usuario, las competencias
// en las que está anotado. La cantidad de consultas no depende de cuántos equipos
// tiene.
func (s *competitionService) ListByParticipant(ctx *gin.Context, callerID, targetID int64, status string) (*competition.MyCompetitionsResponse, error) {
	if callerID != targetID {
		return nil, ErrCompetitionForbidden
	}
	statusFilter, err := parseStatusFilter(status)
	if err != nil {
		return nil, err
	}
	rows, err := s.dao.ListByParticipant(ctx, targetID, statusFilter)
	if err != nil {
		customlogger.Error(ctx, "error listing participant competitions", err, customlogger.TagMethod("CompetitionListByParticipant"))
		return nil, fmt.Errorf("error al consultar las competencias")
	}
	comps := make([]dbs.Competition, len(rows))
	for i := range rows {
		comps[i] = rows[i].Competition
	}
	items, err := s.toListItems(ctx, comps, callerID)
	if err != nil {
		return nil, err
	}
	data := make([]competition.MyCompetitionResponse, len(items))
	for i := range items {
		data[i] = competition.MyCompetitionResponse{CompetitionResponse: items[i], TeamName: rows[i].TeamName}
	}
	return &competition.MyCompetitionsResponse{Data: data}, nil
}

// parseStatusFilter valida el filtro opcional de estado (nil = sin filtro).
func parseStatusFilter(status string) (*string, error) {
	if status == "" {
		return nil, nil
	}
	for _, valid := range competition.GetValidStatuses() {
		if valid == status {
			return &status, nil
		}
	}
	return nil, fmt.Errorf("%w: status debe ser una de: pending_approval, active, finished, rejected", ErrCompetitionInvalid)
}

// toListItems arma las filas de un listado con participantes, ganadores e
// intentos del caller, todo en batch.
func (s *competitionService) toListItems(ctx *gin.Context, comps []dbs.Competition, callerID int64) ([]competition.CompetitionResponse, error) {
	ids := make([]int64, 0, len(comps))
	for _, c := range comps {
		ids = append(ids, c.ID)
	}
	participants, winners, err := s.loadMembers(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("error al consultar las competencias")
	}
	items := make([]competition.CompetitionResponse, 0, len(comps))
	for i := range comps {
		items = append(items, *toCompetitionResponse(&comps[i], participants[comps[i].ID], winners[comps[i].ID]))
	}
	// attempts_used/can_attempt del caller del listado: el batch del DAO
	// cuenta los intentos de TODAS las competencias route en 1 query (D7,
	// sin N+1; metric/no-participante queda null/false sin query extra).
	if err := s.fillAttemptFieldsBatch(ctx, items, comps, callerID); err != nil {
		customlogger.Error(ctx, "error filling competition attempt fields", err, customlogger.TagMethod("CompetitionListByTeam"))
		return nil, fmt.Errorf("error al consultar las competencias")
	}
	return items, nil
}

func (s *competitionService) Get(ctx *gin.Context, callerID, competitionID int64) (*competition.CompetitionDetailResponse, error) {
	bundle, err := s.loadBundle(ctx, competitionID)
	if err != nil {
		return nil, err
	}
	// Guard: miembro del team u owner (403) — 404 si no existe ya subió.
	isOwner, err := s.dao.IsTeamOwner(ctx, bundle.comp.TeamID, callerID)
	if err != nil {
		return nil, fmt.Errorf("error al consultar la competencia")
	}
	if !isOwner {
		isMember, err := s.dao.IsTeamGroupMember(ctx, bundle.comp.TeamID, callerID)
		if err != nil {
			return nil, fmt.Errorf("error al consultar la competencia")
		}
		if !isMember {
			return nil, ErrCompetitionForbidden
		}
	}
	resp, err := s.detailResponse(ctx, bundle, callerID)
	if err != nil {
		return nil, fmt.Errorf("error al consultar la competencia")
	}
	return &competition.CompetitionDetailResponse{Data: *resp}, nil
}

// attemptItems arma los ítems del listado de intentos (null-rules D4):
// distance_meters del feedback activo (null sin feedback), compliance_ratio
// solo finished de route (metric no matchea: null, sin ruta) y duration_ms
// end-start server-side (null sin end).
func (s *competitionService) attemptItems(ctx *gin.Context, comp *dbs.Competition, athleteUserID int64, sessions []dbs.RunnerSession) ([]competition.CompetitionAttemptItem, error) {
	items := make([]competition.CompetitionAttemptItem, 0, len(sessions))
	if len(sessions) == 0 {
		return items, nil
	}
	instanceIDs := make([]int64, 0, len(sessions))
	finishedIDs := make([]int64, 0, len(sessions))
	for _, rs := range sessions {
		instanceIDs = append(instanceIDs, rs.SessionInstanceID)
		if rs.Status == runnersession.RunnerSessionStatusFinished {
			finishedIDs = append(finishedIDs, rs.SessionInstanceID)
		}
	}
	dists, err := s.dao.SumFeedbackDistanceByInstances(ctx, instanceIDs, athleteUserID)
	if err != nil {
		customlogger.Error(ctx, "error summing competition attempt distance", err, customlogger.TagMethod("CompetitionListAttempts"))
		return nil, fmt.Errorf("error al consultar los intentos")
	}
	sumByInstance := make(map[int64]*float64, len(dists))
	for _, r := range dists {
		sumByInstance[r.SessionInstanceID] = r.SumDistance
	}
	var samples []routematch.Point
	radius := 0.0
	pointsByInstance := make(map[int64][]routematch.Point)
	isRoute := comp.Type == competition.TypeRoute
	if isRoute && len(finishedIDs) > 0 {
		samples, err = s.routeSamples(ctx, comp)
		if err != nil {
			// Ruta mal cargada no se engaña a null: igual que el cierre, sube.
			return nil, fmt.Errorf("error al consultar los intentos")
		}
		if comp.AcceptanceRadiusMeters != nil {
			radius = *comp.AcceptanceRadiusMeters
		}
		points, err := s.dao.ListAttemptPoints(ctx, finishedIDs, []int64{athleteUserID})
		if err != nil {
			customlogger.Error(ctx, "error listing competition attempt points", err, customlogger.TagMethod("CompetitionListAttempts"))
			return nil, fmt.Errorf("error al consultar los intentos")
		}
		for _, p := range points {
			pointsByInstance[p.SessionInstanceID] = append(pointsByInstance[p.SessionInstanceID], routematch.Point{Lat: p.Latitude, Lng: p.Longitude})
		}
	}
	for _, rs := range sessions {
		item := competition.CompetitionAttemptItem{
			ID:                rs.ID,
			SessionInstanceID: rs.SessionInstanceID,
			Status:            rs.Status,
			StartedAt:         rs.StartDate,
			EndedAt:           rs.EndDate,
			DistanceMeters:    sumByInstance[rs.SessionInstanceID],
		}
		if isRoute && rs.Status == runnersession.RunnerSessionStatusFinished {
			pct := routematch.MatchPercent(samples, radius, pointsByInstance[rs.SessionInstanceID])
			item.ComplianceRatio = &pct
		}
		if rs.EndDate != nil {
			ms := attemptDurationMs(rs.StartDate, *rs.EndDate)
			item.DurationMs = &ms
		}
		items = append(items, item)
	}
	return items, nil
}

// attemptDurationMs es la duración de un intento en ms (end-start, 0 si
// negativa); única forma para attempts, progress y winners (D10).
func attemptDurationMs(start, end time.Time) int64 {
	ms := end.Sub(start).Milliseconds()
	if ms < 0 {
		return 0
	}
	return ms
}

// ListAttempts guarda 404 → miembro-u-owner 403 (igual que el detalle, sin
// guard de tipo/status) y arma los ítems del intento. El atleta pedido
// no-participante devuelve data vacía sin error.
func (s *competitionService) ListAttempts(ctx *gin.Context, callerID, competitionID, athleteUserID int64) (*competition.CompetitionAttemptsResponse, error) {
	comp, err := s.dao.FindByID(ctx, competitionID)
	if err != nil {
		return nil, err
	}
	isOwner, err := s.dao.IsTeamOwner(ctx, comp.TeamID, callerID)
	if err != nil {
		customlogger.Error(ctx, "error checking competition attempts owner", err, customlogger.TagMethod("CompetitionListAttempts"))
		return nil, fmt.Errorf("error al consultar los intentos")
	}
	if !isOwner {
		isMember, err := s.dao.IsTeamGroupMember(ctx, comp.TeamID, callerID)
		if err != nil {
			customlogger.Error(ctx, "error checking competition attempts member", err, customlogger.TagMethod("CompetitionListAttempts"))
			return nil, fmt.Errorf("error al consultar los intentos")
		}
		if !isMember {
			return nil, ErrCompetitionForbidden
		}
	}
	isParticipant, err := s.dao.IsParticipant(ctx, competitionID, athleteUserID)
	if err != nil {
		customlogger.Error(ctx, "error checking competition attempts participant", err, customlogger.TagMethod("CompetitionListAttempts"))
		return nil, fmt.Errorf("error al consultar los intentos")
	}
	if !isParticipant {
		return &competition.CompetitionAttemptsResponse{Data: []competition.CompetitionAttemptItem{}}, nil
	}
	sessions, err := s.dao.ListAttemptsByCompetitionAndAthlete(ctx, competitionID, athleteUserID)
	if err != nil {
		customlogger.Error(ctx, "error listing competition attempts", err, customlogger.TagMethod("CompetitionListAttempts"))
		return nil, fmt.Errorf("error al consultar los intentos")
	}
	items, err := s.attemptItems(ctx, comp, athleteUserID, sessions)
	if err != nil {
		return nil, err
	}
	return &competition.CompetitionAttemptsResponse{Data: items}, nil
}

// detailResponse arma la respuesta del detalle desde el bundle (usada en Get
// y por las mutaciones que ya cargaron el bundle: sin re-Get ni re-guard).
// fillAttemptFields agrega los 3 campos caller-dependientes con el caller en
// mano (Get/mutación: el caller de la request; gap 36 D7).
func (s *competitionService) detailResponse(ctx *gin.Context, bundle *competitionBundle, callerID int64) (*competition.CompetitionResponse, error) {
	resp := toCompetitionResponse(bundle.comp, bundle.participants, bundle.winners)
	if bundle.comp.Type == competition.TypeMetric {
		resp.Progress = s.computeMetricProgress(ctx, bundle)
	} else if bundle.comp.Type == competition.TypeRoute {
		resp.Progress = s.computeRouteProgress(ctx, bundle)
	}
	if err := s.fillAttemptFields(ctx, resp, bundle.comp, callerID); err != nil {
		return nil, err
	}
	return resp, nil
}

// fillAttemptFields llena los 3 campos caller-dependientes de una respuesta
// única (Gap 36 D7): solo route y caller-participante usan la query; el
// default del DTO (null/false) cubre metric y no-participante. can_attempt =
// route && active && límite no cumplido (max_attempts null = ilimitados).
func (s *competitionService) fillAttemptFields(ctx *gin.Context, resp *competition.CompetitionResponse, comp *dbs.Competition, callerID int64) error {
	if comp.Type != competition.TypeRoute {
		return nil
	}
	counts, err := s.dao.CountAttemptsByCompetitionAndAthlete(ctx, []int64{comp.ID}, callerID)
	if err != nil {
		return err
	}
	used, participant := counts[comp.ID]
	if !participant {
		return nil
	}
	resp.AttemptsUsed = &used
	resp.CanAttempt = comp.Status == competition.StatusActive && (comp.MaxAttempts == nil || used < *comp.MaxAttempts)
	return nil
}

// fillAttemptFieldsBatch es la variante del listado: el batch del DAO cubre
// todas las competencias route en una sola query. Metric y caller no
// participante quedan en los defaults null/false.
func (s *competitionService) fillAttemptFieldsBatch(ctx *gin.Context, items []competition.CompetitionResponse, comps []dbs.Competition, callerID int64) error {
	routeIDs := make([]int64, 0, len(comps))
	for i := range comps {
		if comps[i].Type == competition.TypeRoute {
			routeIDs = append(routeIDs, comps[i].ID)
		}
	}
	if len(routeIDs) == 0 {
		return nil
	}
	counts, err := s.dao.CountAttemptsByCompetitionAndAthlete(ctx, routeIDs, callerID)
	if err != nil {
		return err
	}
	for i := range items {
		if comps[i].Type != competition.TypeRoute {
			continue
		}
		used, participant := counts[comps[i].ID]
		if !participant {
			continue
		}
		items[i].AttemptsUsed = &used
		items[i].CanAttempt = comps[i].Status == competition.StatusActive && (comps[i].MaxAttempts == nil || used < *comps[i].MaxAttempts)
	}
	return nil
}

// metricAggregate lee el acumulado in-ventana una sola vez por request: los
// winners del Close y su progress comparten la misma lectura (D5).
func (s *competitionService) metricAggregate(ctx *gin.Context, bundle *competitionBundle) ([]dbs.CompetitionMetricAgg, error) {
	if bundle.metricAggLoaded {
		return bundle.metricAgg, nil
	}
	agg, err := s.dao.AggregateFeedbackWindow(ctx, bundle.comp.TeamID, bundle.participants, gametime.DateOnly(bundle.comp.StartAt), gametime.DateOnly(windowEnd(bundle.comp)))
	if err != nil {
		return nil, err
	}
	bundle.metricAgg = agg
	bundle.metricAggLoaded = true
	return agg, nil
}

// computeMetricProgress arma el acumulado in-ventana por participante
// (detalle on-demand; sin broadcast).
func (s *competitionService) computeMetricProgress(ctx *gin.Context, bundle *competitionBundle) []competition.CompetitionProgress {
	agg, err := s.metricAggregate(ctx, bundle)
	if err != nil {
		customlogger.Error(ctx, "error computing competition progress", err, customlogger.TagMethod("CompetitionGet"))
		return nil
	}
	byUser := make(map[int64]dbs.CompetitionMetricAgg, len(agg))
	for _, r := range agg {
		byUser[r.UserID] = r
	}
	progress := make([]competition.CompetitionProgress, 0, len(bundle.participants))
	for _, uid := range sortedParticipants(bundle.participants) {
		value := metricValueFromAgg(byUser[uid], bundle.comp.Metric)
		progress = append(progress, competition.CompetitionMetricProgressItem{UserID: uid, Value: value})
	}
	return progress
}

// sortedParticipants replica el orden del progress y los winners: user_id ASC.
func sortedParticipants(parts []int64) []int64 {
	sorted := make([]int64, len(parts))
	copy(sorted, parts)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i] < sorted[j] })
	return sorted
}

// competitionRouteAttempt es un intento de competencia tipo route: el valor
// matcheado, la duración del intento (desempate D10) y la instancia que lo
// produjo (mejor intento por atleta del progress route, D5).
type competitionRouteAttempt struct {
	userID     int64
	instanceID int64
	pct        float64
	durationMs int64
}

// bestAttemptByAthlete reduce los intentos finished al MEJOR de cada atleta
// (Gap 36 D5/D6, una sola fuente de verdad para progress y winners): max pct,
// empate exacto → menor duración. Un atleta sin intentos no aparece.
func bestAttemptByAthlete(attempts []competitionRouteAttempt) map[int64]*competitionRouteAttempt {
	best := make(map[int64]*competitionRouteAttempt, len(attempts))
	for i := range attempts {
		a := &attempts[i]
		cur, ok := best[a.userID]
		if !ok || a.pct > cur.pct || (a.pct == cur.pct && a.durationMs < cur.durationMs) {
			best[a.userID] = a
		}
	}
	return best
}

// routeAttempts devuelve las lecturas de intentos reutilizando lo ya cargado
// en el request (Close D5): winners y progress comparten el mismo snapshot.
func (s *competitionService) routeAttempts(ctx *gin.Context, bundle *competitionBundle) (attempts []competitionRouteAttempt, registeredInstanceIDs []int64, err error) {
	if bundle.routeReads != nil {
		return bundle.routeReads.attempts, bundle.routeReads.registeredInstanceIDs, nil
	}
	attempts, registeredInstanceIDs, err = s.loadRouteAttempts(ctx, bundle)
	if err != nil {
		return nil, nil, err
	}
	bundle.routeReads = &routeAttemptsRead{attempts: attempts, registeredInstanceIDs: registeredInstanceIDs}
	return attempts, registeredInstanceIDs, nil
}

// loadRouteAttempts arma los intentos de la competencia a partir de los runner
// sessions tagueados: 1 batch de sesiones + 1 batch de puntos, sin N+1.
// Devuelve también los instance_ids de TODOS los intentos registrados (canales
// WS del cierre). Solo los intentos finished de participantes computan match.
func (s *competitionService) loadRouteAttempts(ctx *gin.Context, bundle *competitionBundle) (attempts []competitionRouteAttempt, registeredInstanceIDs []int64, err error) {
	sessions, err := s.dao.ListAttemptSessions(ctx, bundle.comp.ID)
	if err != nil {
		return nil, nil, err
	}
	seenInstances := make(map[int64]bool, len(sessions))
	inParticipants := make(map[int64]bool, len(bundle.participants))
	for _, uid := range bundle.participants {
		inParticipants[uid] = true
	}
	finished := make([]dbs.RunnerSession, 0, len(sessions))
	for _, rs := range sessions {
		if !seenInstances[rs.SessionInstanceID] {
			seenInstances[rs.SessionInstanceID] = true
			registeredInstanceIDs = append(registeredInstanceIDs, rs.SessionInstanceID)
		}
		if !inParticipants[rs.AthleteUserID] || rs.Status != runnersession.RunnerSessionStatusFinished {
			continue
		}
		finished = append(finished, rs)
	}
	if len(finished) == 0 {
		return nil, registeredInstanceIDs, nil
	}
	instanceIDs := make([]int64, 0, len(finished))
	for _, rs := range finished {
		instanceIDs = append(instanceIDs, rs.SessionInstanceID)
	}
	points, err := s.dao.ListAttemptPoints(ctx, instanceIDs, bundle.participants)
	if err != nil {
		return nil, nil, err
	}
	byAttempt := make(map[[2]int64][]routematch.Point, len(points))
	for _, p := range points {
		key := [2]int64{p.SessionInstanceID, p.AthleteUserID}
		byAttempt[key] = append(byAttempt[key], routematch.Point{Lat: p.Latitude, Lng: p.Longitude})
	}
	samples, err := s.routeSamples(ctx, bundle.comp)
	if err != nil {
		return nil, nil, err
	}
	radius := 0.0
	if bundle.comp.AcceptanceRadiusMeters != nil {
		radius = *bundle.comp.AcceptanceRadiusMeters
	}
	attempts = make([]competitionRouteAttempt, 0, len(finished))
	for _, rs := range finished {
		pct := routematch.MatchPercent(samples, radius, byAttempt[[2]int64{rs.SessionInstanceID, rs.AthleteUserID}])
		durationMs := int64(0)
		if rs.EndDate != nil {
			durationMs = attemptDurationMs(rs.StartDate, *rs.EndDate)
		}
		attempts = append(attempts, competitionRouteAttempt{userID: rs.AthleteUserID, instanceID: rs.SessionInstanceID, pct: pct, durationMs: durationMs})
	}
	return attempts, registeredInstanceIDs, nil
}

// routeSamples parsea y samplea el GeoJSON de la competencia; el fallo de
// parseo (ruta mal cargada en el alta) loguea y se propaga: cerrar/detallar
// con un matching sin ruta confiable sería mentir el %.
func (s *competitionService) routeSamples(ctx *gin.Context, comp *dbs.Competition) ([]routematch.Point, error) {
	if comp.RouteGeoJSON == nil {
		return nil, fmt.Errorf("competencia %d sin route_geojson", comp.ID)
	}
	route, err := routematch.ParseLineString(*comp.RouteGeoJSON)
	if err != nil {
		customlogger.Error(ctx, "error parsing competition route", err, customlogger.TagMethod("CompetitionRouteMatch"))
		return nil, fmt.Errorf("route_geojson inválido: %w", err)
	}
	return routematch.SampleRoute(route), nil
}

// computeRouteProgress arma el MEJOR intento de cada participante hasta ahora
// (max pct, empate → menor duración; D5) en el shape route nuevo. El
// participante sin intentos aparece con los tres valores null.
func (s *competitionService) computeRouteProgress(ctx *gin.Context, bundle *competitionBundle) []competition.CompetitionProgress {
	attempts, _, err := s.routeAttempts(ctx, bundle)
	if err != nil {
		customlogger.Error(ctx, "error computing competition route progress", err, customlogger.TagMethod("CompetitionGet"))
		return nil
	}
	best := bestAttemptByAthlete(attempts)
	progress := make([]competition.CompetitionProgress, 0, len(bundle.participants))
	for _, uid := range sortedParticipants(bundle.participants) {
		var item competition.CompetitionRouteProgressItem
		item.UserID = uid
		if a := best[uid]; a != nil {
			pct := a.pct
			ms := a.durationMs
			item.ComplianceRatio = &pct
			item.DurationMs = &ms
			inst := a.instanceID
			item.SessionInstanceID = &inst
		}
		progress = append(progress, item)
	}
	return progress
}

// windowEnd devuelve end_at o now (ventana "[start_at, end_at o now]").
func windowEnd(comp *dbs.Competition) time.Time {
	if comp.EndAt != nil && comp.EndAt.Before(gametime.Now()) {
		return *comp.EndAt
	}
	return gametime.Now()
}

func metricValueFromAgg(agg dbs.CompetitionMetricAgg, metric *string) *float64 {
	if metric == nil {
		return nil
	}
	switch *metric {
	case "distance":
		return agg.SumDistance
	case "duration":
		if agg.SumDurationMs == nil {
			return nil
		}
		v := float64(*agg.SumDurationMs)
		return &v
	case "pace":
		if agg.SumDurationMs == nil || agg.SumDistance == nil {
			return nil
		}
		d := *agg.SumDistance
		if d <= 0 {
			return nil
		}
		v := float64(*agg.SumDurationMs) / d
		return &v
	case "peak_speed":
		return agg.MaxPeak
	}
	return nil
}

func (s *competitionService) Close(ctx *gin.Context, callerID, competitionID int64) (*competition.CompetitionResponse, []int64, error) {
	bundle, err := s.loadBundle(ctx, competitionID)
	if err != nil {
		return nil, nil, err
	}
	// Guard: creador (trainer o runner) u owner del team.
	isOwner, err := s.dao.IsTeamOwner(ctx, bundle.comp.TeamID, callerID)
	if err != nil {
		return nil, nil, fmt.Errorf("error al cerrar la competencia")
	}
	if !isOwner && bundle.comp.CreatedByUserID != callerID {
		return nil, nil, ErrCompetitionForbidden
	}
	if bundle.comp.Status != competition.StatusActive {
		return nil, nil, fmt.Errorf("%w: solo se puede cerrar una competencia active", ErrCompetitionConflict)
	}
	// Cierre manual pedido antes de que el end_at pase (D9: manual). El
	// guard de ventana aplica solo a metric: route se cierra cuando el
	// creador/owner decide (D3, sin ventana).
	if bundle.comp.Type == competition.TypeMetric && bundle.comp.EndAt != nil && gametime.Now().Before(*bundle.comp.EndAt) {
		return nil, nil, fmt.Errorf("%w: competencia no puede cerrarse todavía", ErrCompetitionInvalid)
	}

	// Winners: metric por ventana / route por matching. Fallo aquí (ex. ruta
	// mal cargada) sube: cerrar sin matching confiable mentiría el resultado.
	winners, err := s.computeWinners(ctx, bundle)
	if err != nil {
		return nil, nil, fmt.Errorf("error al cerrar la competencia")
	}
	// Canales WS: los intentos route ya leídos para winners (metric no tiene
	// intentos: CreateAttempt solo admite route).
	var registeredInstanceIDs []int64
	if bundle.routeReads != nil {
		registeredInstanceIDs = bundle.routeReads.registeredInstanceIDs
	}
	finishedAt := gametime.Now()
	// Efectos en la MISMA transacción del finish: winners, stamps (solo con
	// ganador) y unseen para todos los participantes (D9).
	stamps, unseen := closeEffects(bundle, winners, finishedAt)
	updated, err := s.dao.Finish(ctx, competitionID, finishedAt, winners, stamps, unseen)
	if err != nil {
		customlogger.Error(ctx, "error closing competition", err, customlogger.TagMethod("CompetitionClose"))
		return nil, nil, fmt.Errorf("error al cerrar la competencia")
	}
	if !updated {
		return nil, nil, fmt.Errorf("%w: solo se puede cerrar una competencia active", ErrCompetitionConflict)
	}

	if len(winners) > 0 {
		s.notifyFinishAsync(bundle.participants, bundle.comp.TeamID, competitionID, competitionLabel(bundle.comp, "La competencia"))
	}

	// Respuesta directo del bundle (sin re-Get: el guard de detalle puede
	// 403 a trainer creador no-owner — mismo fix de la moderación).
	bundle.comp.Status = competition.StatusFinished
	bundle.comp.FinishedAt = &finishedAt
	bundle.winners = winners
	resp, err := s.detailResponse(ctx, bundle, callerID)
	if err != nil {
		return nil, nil, fmt.Errorf("error al cerrar la competencia")
	}
	return resp, registeredInstanceIDs, nil
}

// computeWinners compara la métrica (o el match % de route) entre participantes.
// Empate EXACTO → todos ganan (D9). Value null (sin datos) = sin candidato.
// type=metric usa la misma agregación en ventana que el progreso del detalle
// (criterios del leaderboard D6); pace menor = mejor.
func (s *competitionService) computeWinners(ctx *gin.Context, bundle *competitionBundle) ([]int64, error) {
	switch bundle.comp.Type {
	case competition.TypeMetric:
		agg, err := s.metricAggregate(ctx, bundle)
		if err != nil {
			return nil, err
		}
		byUser := make(map[int64]*float64, len(agg))
		for _, r := range agg {
			byUser[r.UserID] = metricValueFromAgg(r, bundle.comp.Metric)
		}
		best := bestMetricCandidates(bundle.participants, bundle.comp.Metric, func(uid int64) *float64 {
			return byUser[uid]
		})
		return best, nil
	case competition.TypeRoute:
		attempts, _, err := s.routeAttempts(ctx, bundle)
		if err != nil {
			return nil, err
		}
		if len(attempts) == 0 {
			return nil, nil
		}
		// Reducción por atleta primero (mejor intento del D6): max pct →
		// menor duración; después la comparación entra atletas con empate
		// EXACTO en (pct, duración) → todos ganan. Un atleta nunca entra dos
		// veces aunque sus intentos matcheen el máximo global.
		best := bestAttemptByAthlete(attempts)
		var bestPct float64
		var bestDur int64
		var seen bool
		for _, a := range best {
			if !seen || a.pct > bestPct || (a.pct == bestPct && a.durationMs < bestDur) {
				bestPct, bestDur, seen = a.pct, a.durationMs, true
			}
		}
		winners := make([]int64, 0, len(best))
		for _, uid := range sortedParticipants(bundle.participants) {
			if a := best[uid]; a != nil && a.pct == bestPct && a.durationMs == bestDur {
				winners = append(winners, uid)
			}
		}
		return winners, nil
	}
	return nil, nil
}

// bestMetricCandidates devuelve todos los usuarios empatados en el mejor valor
// de métrica (igualdad EXACTA: D9 empate → todos ganan). Menor pace = mejor.
func bestMetricCandidates(participants []int64, metric *string, valueOf func(int64) *float64) []int64 {
	candidates := make([]int64, 0, len(participants))
	var best *float64
	for _, uid := range participants {
		v := valueOf(uid)
		if v == nil {
			continue
		}
		if best == nil {
			best = v
			candidates = append(candidates, uid)
			continue
		}
		if isBetterMetricValue(metric, *v, *best) {
			best = v
			candidates = candidates[:0] // reset slice length
			candidates = append(candidates, uid)
		} else if *v == *best {
			candidates = append(candidates, uid)
		}
	}
	return candidates
}

// isBetterMetricValue indica si el valor a supera a b dentro del ranking del
// metric dado. Los 4 son fuente de feedback (D6); pace menor mejor.
func isBetterMetricValue(metric *string, a, b float64) bool {
	if metric != nil && *metric == "pace" {
		return a < b
	}
	return a > b
}

// closeEffects arma stamps (solo si hay ganadores) y unseen (todos los
// participantes) — filas para la tx de Finish del DAO.
func closeEffects(bundle *competitionBundle, winners []int64, finishedAt time.Time) ([]dbs.GamificationStamp, []dbs.GamificationUnseen) {
	var stamps []dbs.GamificationStamp
	if len(winners) > 0 {
		stamps = make([]dbs.GamificationStamp, 0, len(winners))
		for _, uid := range winners {
			stamps = append(stamps, dbs.GamificationStamp{
				UserID:     uid,
				Type:       "competition",
				SourceID:   bundle.comp.ID,
				SourceName: competitionLabel(bundle.comp, fmt.Sprintf("Competencia %d", bundle.comp.ID)),
				GrantedAt:  finishedAt,
				Count:      1,
			})
		}
	}
	unseen := make([]dbs.GamificationUnseen, 0, len(bundle.participants))
	for _, uid := range bundle.participants {
		unseen = append(unseen, dbs.GamificationUnseen{
			UserID:  uid,
			Section: constants.GamificationSectionCompetitions,
			TeamID:  &bundle.comp.TeamID,
		})
	}
	return stamps, unseen
}

// notifyFinishAsync saca el fan-out del cierre del camino de respuesta (D7):
// goroutine best-effort con recover, sin heredar el contexto de la request.
func (s *competitionService) notifyFinishAsync(participants []int64, teamID, competitionID int64, label string) {
	if s.pushTokenDao == nil || s.pushClient == nil {
		return
	}
	dispatch := s.asyncHook
	if dispatch == nil {
		dispatch = func(fn func()) { go fn() }
	}
	dispatch(func() {
		defer func() {
			if r := recover(); r != nil {
				customlogger.Error(nil, "panic en push de cierre de competencia", fmt.Errorf("%v", r), customlogger.TagMethod("CompetitionClosePush"))
			}
		}()
		s.notifyFinish(participants, teamID, competitionID, label)
	})
}

// notifyFinish es el push best-effort del cierre a los participantes: label es el
// nombre de la competencia (o "La competencia" si no tiene). Falla en silencio, con log.
func (s *competitionService) notifyFinish(participants []int64, teamID, competitionID int64, label string) {
	const title = "Competencia finalizada"
	body := label + " cerró y ya podés ver el resultado."
	route := fmt.Sprintf("/teams/%d?tab=competencias&focus=%d", teamID, competitionID)
	saveNotice(nil, appNotifier.inboxOrNil(), participants, Notice{Type: "competition_finished", Title: title, Body: body, Route: route}, time.Now().UTC())
	tokens, err := s.pushTokenDao.FindByUserIDs(nil, participants)
	if err != nil {
		customlogger.Error(nil, "error finding push tokens for competition close", err,
			customlogger.Tag("competition_id", fmt.Sprintf("%d", competitionID)))
		return
	}
	tokenStrings := make([]string, len(tokens))
	for i, t := range tokens {
		tokenStrings[i] = t.Token
	}
	if len(tokenStrings) == 0 {
		return
	}
	data := map[string]string{"type": "competition_finished", "route": route}
	sendCtx, cancel := context.WithTimeout(context.Background(), pushFinishTotalBudget)
	defer cancel()
	sendPushTokenChunksWithTimeout(sendCtx, nil, s.pushClient, tokenStrings,
		title, body, data, pushSendTimeout,
		customlogger.Tag("competition_id", fmt.Sprintf("%d", competitionID)))
}

// notifyCreator es el push best-effort de moderación hacia el corredor
// creador: nil-safe (sin tokens/push configurados no hace nada) y el fallo
// se loguea sin bloquear la respuesta.
func (s *competitionService) notifyCreator(comp *dbs.Competition, title, body, notifType string) {
	if s.pushTokenDao == nil || s.pushClient == nil {
		return
	}
	sendPushToUser(nil, s.pushTokenDao, s.pushClient, comp.CreatedByUserID,
		title, body, notifType, fmt.Sprintf("/teams/%d?tab=competencias&focus=%d", comp.TeamID, comp.ID))
}

// competitionLabel devuelve el nombre de la competencia o, si no tiene (las
// anteriores al campo), el texto genérico de cada caso.
func competitionLabel(comp *dbs.Competition, fallback string) string {
	if comp.Name != nil && *comp.Name != "" {
		return *comp.Name
	}
	return fallback
}

func toCompetitionResponse(comp *dbs.Competition, participants, winners []int64) *competition.CompetitionResponse {
	return &competition.CompetitionResponse{
		ID:                     comp.ID,
		Name:                   comp.Name,
		TeamID:                 comp.TeamID,
		GroupID:                comp.GroupID,
		Type:                   comp.Type,
		Metric:                 comp.Metric,
		StartAt:                comp.StartAt,
		EndAt:                  comp.EndAt,
		Route:                  comp.RouteGeoJSON,
		AcceptanceRadiusMeters: comp.AcceptanceRadiusMeters,
		SessionInstanceID:      comp.RouteSessionInstanceID,
		MaxAttempts:            comp.MaxAttempts,
		Participants:           participants,
		CreatedByUserID:        comp.CreatedByUserID,
		CreatedByRole:          comp.CreatedByRole,
		Status:                 comp.Status,
		ApprovedByUserID:       comp.ApprovedByUserID,
		RejectionReason:        comp.RejectionReason,
		WinnerUserIDs:          winners,
		FinishedAt:             comp.FinishedAt,
	}
}
