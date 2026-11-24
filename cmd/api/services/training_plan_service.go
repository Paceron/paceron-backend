package services

import (
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/gin-gonic/gin"

	"simple-arq-golang/cmd/api/daos"
	"simple-arq-golang/cmd/api/domains/constants"
	"simple-arq-golang/cmd/api/domains/dbs"
	"simple-arq-golang/cmd/api/domains/trainingplan"
	"simple-arq-golang/cmd/api/infrastructure/customlogger"
)

var (
	ErrPlanNotFound          = errors.New("plan no encontrado")
	ErrPlanInvalidDayCount   = errors.New("el plan debe tener entre 2 y 31 días")
	ErrPlanInvalidSequence   = errors.New("sequence_no debe estar entre 1 y day_count")
	ErrPlanInvalidDayKind    = errors.New("kind de día inválido")
	ErrPlanDayFieldMismatch  = errors.New("combinación de campos inválida para el kind del día")
	ErrPlanSessionNotFound   = errors.New("session_id referenciado no encontrado")
	ErrPlanInvalidTimeFormat = errors.New("default_time_from/default_time_to deben tener formato HH:MM")
	ErrPlanInvalidTimeRange  = errors.New("default_time_to debe ser posterior a default_time_from")
)

type TrainingPlanServiceInterface interface {
	Create(ctx *gin.Context, callerID int64, req trainingplan.TrainingPlanRequest) (*trainingplan.TrainingPlanResponse, error)
	Update(ctx *gin.Context, id, callerID int64, req trainingplan.TrainingPlanUpdateRequest) (*trainingplan.TrainingPlanResponse, error)
	Delete(ctx *gin.Context, id, callerID int64) error
	Clone(ctx *gin.Context, id, callerID int64) (*trainingplan.TrainingPlanResponse, error)
	Get(ctx *gin.Context, id int64) (*trainingplan.TrainingPlanResponse, error)
	List(ctx *gin.Context, ownerID int64) ([]trainingplan.TrainingPlanResponse, error)
}

type trainingPlanService struct {
	trainingPlanDao    daos.TrainingPlanDaoInterface
	planActivityDao    daos.PlanActivityDaoInterface
	sessionDao         daos.SessionDaoInterface
	groupAssignmentDao daos.GroupAssignmentDaoInterface
}

func NewTrainingPlanService(
	trainingPlanDao daos.TrainingPlanDaoInterface,
	planActivityDao daos.PlanActivityDaoInterface,
	sessionDao daos.SessionDaoInterface,
	groupAssignmentDao daos.GroupAssignmentDaoInterface,
) TrainingPlanServiceInterface {
	return &trainingPlanService{
		trainingPlanDao: trainingPlanDao, planActivityDao: planActivityDao, sessionDao: sessionDao, groupAssignmentDao: groupAssignmentDao,
	}
}

// validateAndBuildDays valida dayCount (2..31, SIEMPRE el valor que manda el
// cliente — nunca derivado de len(days) ni de max(sequence_no), design.md
// §7.5) y que cada SequenceNo de days caiga en 1..dayCount. sequence_no ya
// no es único por plan (puede haber N actividades en el mismo slot) y puede
// tener huecos (un slot sin ninguna actividad es, simplemente, un
// sequence_no sin filas — el ex "rest", sin representación server-side).
func (s *trainingPlanService) validateAndBuildDays(ctx *gin.Context, dayCount int, days []trainingplan.PlanDayRequest) ([]dbs.PlanActivity, error) {
	if dayCount < 2 || dayCount > 31 {
		return nil, ErrPlanInvalidDayCount
	}
	n := len(days)
	for _, d := range days {
		if d.SequenceNo < 1 || d.SequenceNo > dayCount {
			return nil, ErrPlanInvalidSequence
		}
	}

	sessionIDs := make([]int64, 0, n)
	seenSessions := make(map[int64]bool, n)
	for _, d := range days {
		if d.Kind == string(constants.PlanDayKindTraining) && d.SessionID != nil && !seenSessions[*d.SessionID] {
			sessionIDs = append(sessionIDs, *d.SessionID)
			seenSessions[*d.SessionID] = true
		}
	}
	sessionsFound, err := s.sessionDao.FindByIDs(ctx, sessionIDs)
	if err != nil {
		return nil, fmt.Errorf("error al validar sesión del día")
	}
	sessionExists := make(map[int64]bool, len(sessionsFound))
	for _, s := range sessionsFound {
		sessionExists[s.ID] = true
	}

	rows := make([]dbs.PlanActivity, n)
	for i, d := range days {
		if !constants.IsValidPlanDayKind(d.Kind) {
			return nil, ErrPlanInvalidDayKind
		}
		switch d.Kind {
		case string(constants.PlanDayKindTraining):
			if d.SessionID == nil || d.OtherName != nil {
				return nil, ErrPlanDayFieldMismatch
			}
			if !sessionExists[*d.SessionID] {
				return nil, ErrPlanSessionNotFound
			}
		case string(constants.PlanDayKindOther):
			if d.OtherName == nil || d.SessionID != nil {
				return nil, ErrPlanDayFieldMismatch
			}
		}

		defaultPresencial := false
		if d.DefaultPresencial != nil {
			defaultPresencial = *d.DefaultPresencial
		}

		row := dbs.PlanActivity{
			SequenceNo:        d.SequenceNo,
			Kind:              d.Kind,
			OtherName:         d.OtherName,
			SessionID:         d.SessionID,
			DefaultPresencial: defaultPresencial,
		}

		if defaultPresencial {
			if d.DefaultTimeFrom == nil || d.DefaultTimeTo == nil || d.DefaultLocation == nil {
				return nil, ErrPlanDayFieldMismatch
			}
			parsedFrom, err := time.Parse("15:04", *d.DefaultTimeFrom)
			if err != nil {
				return nil, ErrPlanInvalidTimeFormat
			}
			parsedTo, err := time.Parse("15:04", *d.DefaultTimeTo)
			if err != nil {
				return nil, ErrPlanInvalidTimeFormat
			}
			if !parsedTo.After(parsedFrom) {
				return nil, ErrPlanInvalidTimeRange
			}
			row.DefaultTimeFrom = &parsedFrom
			row.DefaultTimeTo = &parsedTo
			locationJSON, err := json.Marshal(d.DefaultLocation)
			if err != nil {
				return nil, fmt.Errorf("error al serializar la ubicación del día")
			}
			locationStr := string(locationJSON)
			row.DefaultLocation = &locationStr
		}

		rows[i] = row
	}
	return rows, nil
}

func toPlanDayResponse(d dbs.PlanActivity) trainingplan.PlanDayResponse {
	resp := trainingplan.PlanDayResponse{
		ID: d.ID, SequenceNo: d.SequenceNo, Kind: d.Kind, OtherName: d.OtherName,
		SessionID: d.SessionID, DefaultPresencial: d.DefaultPresencial,
	}
	if d.DefaultTimeFrom != nil {
		formatted := d.DefaultTimeFrom.UTC().Format("15:04")
		resp.DefaultTimeFrom = &formatted
	}
	if d.DefaultTimeTo != nil {
		formatted := d.DefaultTimeTo.UTC().Format("15:04")
		resp.DefaultTimeTo = &formatted
	}
	if d.DefaultLocation != nil {
		var loc trainingplan.Location
		if err := json.Unmarshal([]byte(*d.DefaultLocation), &loc); err == nil {
			resp.DefaultLocation = &loc
		}
	}
	return resp
}

func (s *trainingPlanService) toResponse(ctx *gin.Context, planDB *dbs.TrainingPlan) (*trainingplan.TrainingPlanResponse, error) {
	days, err := s.planActivityDao.FindByPlan(ctx, planDB.ID)
	if err != nil {
		customlogger.Error(ctx, "error loading plan days", err, customlogger.TagMethod("toResponse"))
		return nil, fmt.Errorf("error al armar la respuesta del plan")
	}
	dayResponses := make([]trainingplan.PlanDayResponse, len(days))
	for i, d := range days {
		dayResponses[i] = toPlanDayResponse(d)
	}
	return &trainingplan.TrainingPlanResponse{
		ID: planDB.ID, OwnerID: planDB.OwnerID, Name: planDB.Name, Description: planDB.Description,
		DayCount: planDB.DayCount, Days: dayResponses, CreatedAt: planDB.CreatedAt, UpdatedAt: planDB.UpdatedAt,
	}, nil
}

func (s *trainingPlanService) Create(ctx *gin.Context, callerID int64, req trainingplan.TrainingPlanRequest) (*trainingplan.TrainingPlanResponse, error) {
	if req.OwnerID != callerID {
		return nil, ErrCatalogForbidden
	}
	rows, err := s.validateAndBuildDays(ctx, req.DayCount, req.Days)
	if err != nil {
		return nil, err
	}
	planDB := &dbs.TrainingPlan{OwnerID: req.OwnerID, Name: req.Name, Description: req.Description, DayCount: req.DayCount}
	if err := s.trainingPlanDao.Create(ctx, planDB); err != nil {
		customlogger.Error(ctx, "error creating training plan", err, customlogger.TagMethod("Create"))
		return nil, fmt.Errorf("error al crear plan")
	}
	if err := s.planActivityDao.ReplaceForPlan(ctx, planDB.ID, rows); err != nil {
		customlogger.Error(ctx, "error setting plan days", err, customlogger.TagMethod("Create"))
		return nil, fmt.Errorf("error al crear plan")
	}
	return s.toResponse(ctx, planDB)
}

func (s *trainingPlanService) Update(ctx *gin.Context, id, callerID int64, req trainingplan.TrainingPlanUpdateRequest) (*trainingplan.TrainingPlanResponse, error) {
	planDB, err := s.trainingPlanDao.FindByID(ctx, id)
	if err != nil {
		customlogger.Error(ctx, "error finding training plan", err, customlogger.TagMethod("Update"))
		return nil, fmt.Errorf("error al editar plan")
	}
	if planDB == nil {
		return nil, ErrPlanNotFound
	}
	if planDB.OwnerID != callerID {
		return nil, ErrCatalogForbidden
	}
	if req.Name != nil {
		planDB.Name = *req.Name
	}
	if req.Description != nil {
		planDB.Description = req.Description
	}
	// DayCount y Days viajan juntos: reemplazar las actividades sin decir
	// cuántos días tiene el plan dejaría la validación sin ningún valor
	// autoritativo contra el que chequear sequence_no (design.md §7.5).
	if req.Days != nil {
		if req.DayCount == nil {
			return nil, ErrPlanInvalidDayCount
		}
		rows, err := s.validateAndBuildDays(ctx, *req.DayCount, *req.Days)
		if err != nil {
			return nil, err
		}
		if err := s.planActivityDao.ReplaceForPlan(ctx, id, rows); err != nil {
			customlogger.Error(ctx, "error replacing plan days", err, customlogger.TagMethod("Update"))
			return nil, fmt.Errorf("error al editar plan")
		}
		planDB.DayCount = *req.DayCount
	}
	if err := s.trainingPlanDao.Update(ctx, planDB); err != nil {
		customlogger.Error(ctx, "error updating training plan", err, customlogger.TagMethod("Update"))
		return nil, fmt.Errorf("error al editar plan")
	}
	return s.toResponse(ctx, planDB)
}

func (s *trainingPlanService) Delete(ctx *gin.Context, id, callerID int64) error {
	planDB, err := s.trainingPlanDao.FindByID(ctx, id)
	if err != nil {
		customlogger.Error(ctx, "error finding training plan", err, customlogger.TagMethod("Delete"))
		return fmt.Errorf("error al borrar plan")
	}
	if planDB == nil {
		return ErrPlanNotFound
	}
	if planDB.OwnerID != callerID {
		return ErrCatalogForbidden
	}
	if err := s.groupAssignmentDao.ClearSourcePlan(ctx, id); err != nil {
		customlogger.Error(ctx, "error clearing source_plan_id", err, customlogger.TagMethod("Delete"))
		return fmt.Errorf("error al borrar plan")
	}
	if err := s.trainingPlanDao.Delete(ctx, id); err != nil {
		customlogger.Error(ctx, "error deleting training plan", err, customlogger.TagMethod("Delete"))
		return fmt.Errorf("error al borrar plan")
	}
	return nil
}

func (s *trainingPlanService) Clone(ctx *gin.Context, id, callerID int64) (*trainingplan.TrainingPlanResponse, error) {
	original, err := s.trainingPlanDao.FindByID(ctx, id)
	if err != nil {
		customlogger.Error(ctx, "error finding training plan", err, customlogger.TagMethod("Clone"))
		return nil, fmt.Errorf("error al clonar plan")
	}
	if original == nil {
		return nil, ErrPlanNotFound
	}
	if original.OwnerID != callerID {
		return nil, ErrCatalogForbidden
	}
	originalDays, err := s.planActivityDao.FindByPlan(ctx, id)
	if err != nil {
		customlogger.Error(ctx, "error loading plan days", err, customlogger.TagMethod("Clone"))
		return nil, fmt.Errorf("error al clonar plan")
	}
	clone := &dbs.TrainingPlan{OwnerID: original.OwnerID, Name: original.Name + " (copia)", Description: original.Description, DayCount: original.DayCount}
	if err := s.trainingPlanDao.Create(ctx, clone); err != nil {
		customlogger.Error(ctx, "error creating cloned plan", err, customlogger.TagMethod("Clone"))
		return nil, fmt.Errorf("error al clonar plan")
	}
	clonedDays := make([]dbs.PlanActivity, len(originalDays))
	for i, d := range originalDays {
		clonedDays[i] = dbs.PlanActivity{
			SequenceNo: d.SequenceNo, Kind: d.Kind, OtherName: d.OtherName, SessionID: d.SessionID,
			DefaultPresencial: d.DefaultPresencial, DefaultTimeFrom: d.DefaultTimeFrom, DefaultTimeTo: d.DefaultTimeTo, DefaultLocation: d.DefaultLocation,
		}
	}
	if err := s.planActivityDao.ReplaceForPlan(ctx, clone.ID, clonedDays); err != nil {
		customlogger.Error(ctx, "error setting cloned plan days", err, customlogger.TagMethod("Clone"))
		return nil, fmt.Errorf("error al clonar plan")
	}
	return s.toResponse(ctx, clone)
}

func (s *trainingPlanService) Get(ctx *gin.Context, id int64) (*trainingplan.TrainingPlanResponse, error) {
	planDB, err := s.trainingPlanDao.FindByID(ctx, id)
	if err != nil {
		customlogger.Error(ctx, "error finding training plan", err, customlogger.TagMethod("Get"))
		return nil, fmt.Errorf("error al buscar plan")
	}
	if planDB == nil {
		return nil, ErrPlanNotFound
	}
	return s.toResponse(ctx, planDB)
}

func (s *trainingPlanService) List(ctx *gin.Context, ownerID int64) ([]trainingplan.TrainingPlanResponse, error) {
	plans, err := s.trainingPlanDao.FindByOwner(ctx, ownerID)
	if err != nil {
		customlogger.Error(ctx, "error listing training plans", err, customlogger.TagMethod("List"))
		return nil, fmt.Errorf("error al listar planes")
	}
	ids := make([]int64, len(plans))
	for i := range plans {
		ids[i] = plans[i].ID
	}
	days, err := s.planActivityDao.FindByPlanIDs(ctx, ids)
	if err != nil {
		customlogger.Error(ctx, "error loading plan days", err, customlogger.TagMethod("List"))
		return nil, fmt.Errorf("error al armar la respuesta del plan")
	}
	daysByPlan := make(map[int64][]dbs.PlanActivity, len(ids))
	for _, d := range days {
		daysByPlan[d.PlanID] = append(daysByPlan[d.PlanID], d)
	}
	responses := make([]trainingplan.TrainingPlanResponse, len(plans))
	for i := range plans {
		dayRows := daysByPlan[plans[i].ID]
		dayResponses := make([]trainingplan.PlanDayResponse, len(dayRows))
		for j, d := range dayRows {
			dayResponses[j] = toPlanDayResponse(d)
		}
		responses[i] = trainingplan.TrainingPlanResponse{
			ID: plans[i].ID, OwnerID: plans[i].OwnerID, Name: plans[i].Name, Description: plans[i].Description,
			DayCount: plans[i].DayCount, Days: dayResponses, CreatedAt: plans[i].CreatedAt, UpdatedAt: plans[i].UpdatedAt,
		}
	}
	return responses, nil
}
