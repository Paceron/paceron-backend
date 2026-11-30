package runnersession

import "time"

// ParticipantsStatusResponse es la respuesta de
// GET /api/v1/session-instances/:id/participants-status.
type ParticipantsStatusResponse struct {
	Data ParticipantsStatusData `json:"data"`
}

// ParticipantsStatusData es el estado batch de una sesión en vivo. Participants
// y Feedback siempre viajan como arrays (nunca null).
type ParticipantsStatusData struct {
	SessionInstanceID int64                 `json:"session_instance_id"`
	TeamID            int64                 `json:"team_id"`
	GroupID           int64                 `json:"group_id"`
	Participants      []ParticipantStatus   `json:"participants"`
	Feedback          []ParticipantFeedback `json:"feedback"`
}

// ParticipantStatus es el estado de un miembro activo del roster. runner_session
// es null cuando el atleta todavía no inició la sesión.
type ParticipantStatus struct {
	AthleteUserID int64                     `json:"athlete_user_id"`
	RunnerSession *ParticipantRunnerSession `json:"runner_session" extensions:"x-nullable"`
}

// ParticipantRunnerSession replica el shape individual de runner_session sin
// reutilizar su DTO (que omite competition_id cuando es nil): acá el contrato
// necesita el null explícito.
type ParticipantRunnerSession struct {
	ID                int64      `json:"id"`
	SessionInstanceID int64      `json:"session_instance_id"`
	AthleteUserID     int64      `json:"athlete_user_id"`
	Status            string     `json:"status"`
	StartDate         time.Time  `json:"start_date"`
	EndDate           *time.Time `json:"end_date" extensions:"x-nullable"`
	CompetitionID     *int64     `json:"competition_id" extensions:"x-nullable"`
}

// ParticipantFeedback es el resumen mínimo de un set para reconstruir el feed en
// vivo; no reemplaza el DTO completo de GET /session-instances/:id/feedback.
// assigned_exercise_id es el exercise_instance_id de la sesión.
type ParticipantFeedback struct {
	ID                 int64      `json:"id"`
	AssignedSessionID  int64      `json:"assigned_session_id"`
	AssignedExerciseID int64      `json:"assigned_exercise_id"`
	AthleteUserID      int64      `json:"athlete_user_id"`
	SetNumber          int        `json:"set_number"`
	CompletionStatus   *string    `json:"completion_status" extensions:"x-nullable"`
	UpdatedAt          time.Time  `json:"updated_at"`
	EndedAt            *time.Time `json:"ended_at" extensions:"x-nullable"`
}
