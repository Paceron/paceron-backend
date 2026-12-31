package daos

import (
	"fmt"

	"simple-arq-golang/cmd/api/domains/competition"
	"simple-arq-golang/cmd/api/domains/dbs"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Postgres admite 65.535 parámetros por sentencia: 5.000 puntos de 8 columnas
// entran con margen.
const recordPointsPerInsert = 5000

// SessionRecordSet es una serie a guardar con su recorrido.
type SessionRecordSet struct {
	Feedback dbs.WorkoutFeedback
	Points   []dbs.WorkoutFeedbackPoint
}

// SessionRecordResult devuelve los conteos y las series ya persistidas.
type SessionRecordResult struct {
	SetsCreated   int
	PointsCreated int
	Feedbacks     []dbs.WorkoutFeedback
}

// SessionRecordDAOInterface guarda una sesión entera en pocas consultas: la
// cantidad no depende de cuántas series trae.
type SessionRecordDAOInterface interface {
	// ExercisesAndTeam devuelve los ejercicios de la instancia y el equipo al que
	// pertenece (nil si no se puede derivar), en una sola lectura.
	ExercisesAndTeam(ctx *gin.Context, sessionInstanceID int64) (map[int64]bool, *int64, error)
	// SaveSets inserta series y puntos en una transacción. Idempotente: lo que ya
	// estaba no se pisa ni se duplica, así un reintento completa lo que falte.
	SaveSets(ctx *gin.Context, sets []SessionRecordSet) (*SessionRecordResult, error)
}

type sessionRecordDao struct {
	DB *gorm.DB
}

func NewSessionRecordDao(db *gorm.DB) SessionRecordDAOInterface {
	return &sessionRecordDao{DB: db}
}

func (d *sessionRecordDao) ExercisesAndTeam(ctx *gin.Context, sessionInstanceID int64) (map[int64]bool, *int64, error) {
	var rows []struct {
		ExerciseInstanceID *int64
		TeamID             *int64
	}
	err := contextDB(ctx, d.DB).Raw(`
SELECT sei.exercise_instance_id, t.team_id
FROM (SELECT `+sessionInstanceTeamSQL("$1", "$2")+` AS team_id) t
LEFT JOIN session_exercise_instances sei ON sei.session_instance_id = $1`,
		sessionInstanceID, competition.TypeRoute).Scan(&rows).Error
	if err != nil {
		return nil, nil, fmt.Errorf("error loading session instance exercises and team: %w", err)
	}
	exercises := make(map[int64]bool, len(rows))
	var teamID *int64
	for _, row := range rows {
		if row.ExerciseInstanceID != nil {
			exercises[*row.ExerciseInstanceID] = true
		}
		teamID = row.TeamID
	}
	return exercises, teamID, nil
}

type recordSetKey struct {
	exerciseID int64
	setNumber  int
}

func (d *sessionRecordDao) SaveSets(ctx *gin.Context, sets []SessionRecordSet) (*SessionRecordResult, error) {
	result := &SessionRecordResult{}
	if len(sets) == 0 {
		return result, nil
	}
	first := sets[0].Feedback

	err := contextDB(ctx, d.DB).Transaction(func(tx *gorm.DB) error {
		feedbacks := make([]dbs.WorkoutFeedback, len(sets))
		for i := range sets {
			feedbacks[i] = sets[i].Feedback
			if len(sets[i].Points) > 0 {
				feedbacks[i].PaceSecPerKM = computePaceSecPerKM(feedbacks[i].DurationMs, feedbacks[i].DistanceMeters)
				feedbacks[i].PeakSpeedKPH = computePeakSpeedKPH(sets[i].Points)
			}
		}
		inserted := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&feedbacks)
		if inserted.Error != nil {
			return fmt.Errorf("error creating session feedback: %w", inserted.Error)
		}
		result.SetsCreated = int(inserted.RowsAffected)

		// Los ids se leen siempre de la base: con series que ya existían, los que
		// devuelve el insert no se corresponden uno a uno con lo enviado.
		if err := tx.Where(
			"assigned_session_id = ? AND athlete_user_id = ? AND feedback_owner_user_id = ? AND deleted_at IS NULL",
			first.AssignedSessionID, first.AthleteUserID, first.FeedbackOwnerUserID,
		).Order("id").Find(&result.Feedbacks).Error; err != nil {
			return fmt.Errorf("error loading session feedback: %w", err)
		}
		byKey := make(map[recordSetKey]*dbs.WorkoutFeedback, len(result.Feedbacks))
		for i := range result.Feedbacks {
			f := &result.Feedbacks[i]
			byKey[recordSetKey{f.AssignedExerciseID, f.SetNumber}] = f
		}

		var points []dbs.WorkoutFeedbackPoint
		var stale []*dbs.WorkoutFeedback
		for i := range sets {
			if len(sets[i].Points) == 0 {
				continue
			}
			saved := byKey[recordSetKey{sets[i].Feedback.AssignedExerciseID, sets[i].Feedback.SetNumber}]
			if saved == nil {
				return fmt.Errorf("error creating session feedback: serie sin persistir")
			}
			for _, p := range sets[i].Points {
				p.FeedbackID = saved.ID
				points = append(points, p)
			}
			// Una serie que ya estaba pudo quedar sin recorrido, y entonces sin ritmo
			// ni velocidad máxima: se recalculan. En las recién creadas ya coinciden.
			if !sameFloat(saved.PeakSpeedKPH, feedbacks[i].PeakSpeedKPH) || !sameFloat(saved.PaceSecPerKM, feedbacks[i].PaceSecPerKM) {
				stale = append(stale, saved)
			}
		}
		if len(points) == 0 {
			return nil
		}
		created := tx.Clauses(clause.OnConflict{
			Columns:   []clause.Column{{Name: "feedback_id"}, {Name: "order"}},
			DoNothing: true,
		}).CreateInBatches(&points, recordPointsPerInsert)
		if created.Error != nil {
			return fmt.Errorf("error creating session points: %w", created.Error)
		}
		result.PointsCreated = int(created.RowsAffected)
		for _, f := range stale {
			if err := recomputeFeedbackMetrics(tx, f.ID); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

func sameFloat(a, b *float64) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}
