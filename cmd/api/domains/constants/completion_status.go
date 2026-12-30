package constants

// CompletionStatus es el estado de una serie registrada.
type CompletionStatus string

const (
	CompletionStatusCompleted CompletionStatus = "completed"
	CompletionStatusPartial   CompletionStatus = "partial"
	CompletionStatusSkipped   CompletionStatus = "skipped"
)

// ParseCompletionStatus lee workout_feedback.completion_status, que es texto
// libre. La app escribe "completed"; "completa" y "terminada" vienen de datos
// anteriores. Todo el que interprete esa columna pasa por acá: cuando el tablero
// reconocía solo "completa" y la comparación solo "completed", la misma serie
// contaba en una pantalla y en la otra no. false = no reconocido.
func ParseCompletionStatus(raw string) (CompletionStatus, bool) {
	switch raw {
	case "completed", "completa", "terminada":
		return CompletionStatusCompleted, true
	case "partial":
		return CompletionStatusPartial, true
	case "skipped":
		return CompletionStatusSkipped, true
	default:
		return "", false
	}
}
