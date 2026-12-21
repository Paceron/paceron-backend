package aiassistant

import "time"

// ServerConfig es a qué servidor de IA se le habla y con qué token. Sale de la
// tabla ai_parameters o de las variables AI_SERVER_* según AI_SERVER_CONFIG_SOURCE.
type ServerConfig struct {
	URL     string
	Token   string
	Harness string
	// ParamID es el id del registro de ai_parameters; 0 si la config vino del entorno
	// (en ese caso no se cuentan fallos ni se desactiva nada).
	ParamID int64
}

// Dónde corre el modelo del servidor de IA, según su /health. En CPU (llama.cpp)
// un turno tarda minutos; en GPU (vLLM) segundos.
const (
	DeviceGPU = "gpu"
	DeviceCPU = "cpu"
)

// TurnTimeout es cuánto se espera la respuesta a un mensaje: un poco más que el
// tope del propio servidor de IA (120 s en GPU, 600 s en CPU). Si no se sabe el
// dispositivo, el de GPU.
func TurnTimeout(device string) time.Duration {
	if device == DeviceCPU {
		return 660 * time.Second
	}
	return 150 * time.Second
}

// SessionUser es lo que el servidor de IA necesita saber del usuario: el nombre
// y los roles ("trainer", "runner") para filtrar la documentación.
type SessionUser struct {
	Name  string   `json:"name"`
	Roles []string `json:"roles"`
}

// SendMessageRequest es el cuerpo de POST /api/v1/ai/sessions/:id/messages.
type SendMessageRequest struct {
	Text string `json:"text" binding:"required"`
}

// SessionResponse es la respuesta de POST /api/v1/ai/sessions.
// Device ("gpu" o "cpu") le dice al front cuánto esperar cada respuesta.
type SessionResponse struct {
	SessionID string `json:"session_id"`
	Device    string `json:"device"`
}

// MessageResponse es la respuesta del asistente a un mensaje. Status es
// "answered", "refused" o "closed" (la sesión terminó: el front ofrece una nueva).
// Thinking son los pasos de razonamiento del modelo, para mostrarlos plegados.
type MessageResponse struct {
	Status   string   `json:"status"`
	Text     string   `json:"text"`
	Thinking []string `json:"thinking"`
}

// MaxTextLength es el largo máximo de un mensaje (el servidor de IA corta en 1000).
const MaxTextLength = 1000

// Error es un error del asistente con el status HTTP y el código que ve el front.
type Error struct {
	Status  int
	Code    string
	Message string
}

func (e *Error) Error() string { return e.Message }

// ConversationMessage es un mensaje del historial: role "user" o "assistant".
// Thinking solo viene en las respuestas del asistente.
type ConversationMessage struct {
	Role     string   `json:"role"`
	Text     string   `json:"text"`
	Thinking []string `json:"thinking,omitempty"`
}

// ConversationSummary es una fila del listado de conversaciones. Harness es el
// tipo: "rag" (ayuda de uso), "sql" (consultas) o "exercises" (ejercicios).
type ConversationSummary struct {
	SessionID    string    `json:"session_id"`
	Harness      string    `json:"harness"`
	Title        string    `json:"title"`
	Status       string    `json:"status"`
	MessageCount int       `json:"message_count"`
	UpdatedAt    time.Time `json:"updated_at"`
}

// ConversationListResponse es la respuesta de GET /api/v1/ai/conversations.
type ConversationListResponse struct {
	Conversations []ConversationSummary `json:"conversations"`
}

// ConversationDetail es una conversación con sus mensajes, para reabrirla.
type ConversationDetail struct {
	ConversationSummary
	Messages []ConversationMessage `json:"messages"`
	// Device ("gpu" o "cpu") le dice al front cuánto esperar cada respuesta.
	Device string `json:"device"`
}
