package runnersession

import "time"

// MsgRunnerSessionRecorded es el mensaje fijo de la carga completa.
const MsgRunnerSessionRecorded = "sesión registrada"

// Topes de la carga completa. El GPS toma hasta dos puntos por segundo: 40.000
// son más de cinco horas y entran cómodos en el límite de 10 MB del body.
const (
	MaxRecordSets   = 300
	MaxRecordPoints = 40000
)

// RecordSessionRequest es el body de POST /api/v1/session-instances/:id/runner/record:
// una sesión ya terminada en el teléfono, con todas sus series y recorridos.
// Reemplaza a create + un POST por serie + un POST de puntos por serie + finish.
type RecordSessionRequest struct {
	AthleteUserID *int64      `json:"athlete_user_id"`
	StartDate     time.Time   `json:"start_date" binding:"required"`
	CompetitionID *int64      `json:"competition_id"`
	Status        string      `json:"status" binding:"required"` // finished | interrupted
	ReportSource  string      `json:"report_source" binding:"required"`
	SessionDate   string      `json:"session_date" binding:"required"` // YYYY-MM-DD
	Sets          []RecordSet `json:"sets"`
}

// RecordSet es una serie terminada o salteada. set_number es 1-based, igual que
// en POST /workout-feedback.
type RecordSet struct {
	ExerciseInstanceID int64         `json:"exercise_instance_id"`
	SetNumber          int           `json:"set_number"`
	CompletionStatus   *string       `json:"completion_status"`
	StartedAt          *time.Time    `json:"started_at"`
	EndedAt            *time.Time    `json:"ended_at"`
	DurationMs         *int64        `json:"duration_ms"`
	ActiveDurationMs   *int64        `json:"active_duration_ms"`
	DistanceMeters     *float64      `json:"distance_meters"`
	Points             []RecordPoint `json:"points"`
}

// RecordPoint es un punto del recorrido. A diferencia de POST /points no repite
// los ids de sesión y ejercicio: salen de la serie que lo contiene.
type RecordPoint struct {
	Order      int       `json:"order"`
	Latitude   float64   `json:"latitude"`
	Longitude  float64   `json:"longitude"`
	RecordedAt time.Time `json:"recorded_at"`
}

// RecordSessionData es el resultado: *_created cuenta lo que se insertó y
// *_skipped lo que ya estaba de un intento anterior.
type RecordSessionData struct {
	RunnerSession RunnerSessionResponse `json:"runner_session"`
	SetsCreated   int                   `json:"sets_created"`
	SetsSkipped   int                   `json:"sets_skipped"`
	PointsCreated int                   `json:"points_created"`
	PointsSkipped int                   `json:"points_skipped"`
}

// RecordSessionResponse es la respuesta de la carga completa.
type RecordSessionResponse struct {
	Message string            `json:"message"`
	Data    RecordSessionData `json:"data"`
}
