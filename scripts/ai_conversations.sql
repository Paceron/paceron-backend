-- Historial de conversaciones con el asistente de IA (mismo esquema que crea
-- AutoMigrate al arrancar el backend). Los mensajes viven en el servidor de IA;
-- acá queda de quién es cada sesión, su tipo y lo necesario para listarlas.
-- harness: 'rag' (ayuda de uso), 'sql' (consultas), 'exercises' (ejercicios).
CREATE TABLE IF NOT EXISTS ai_conversations (
    id            BIGSERIAL PRIMARY KEY,
    user_id       BIGINT       NOT NULL,
    session_id    VARCHAR(64)  NOT NULL,
    harness       VARCHAR(20)  NOT NULL,
    title         VARCHAR(120) NOT NULL DEFAULT '',
    status        VARCHAR(10)  NOT NULL DEFAULT 'open',
    message_count BIGINT       NOT NULL DEFAULT 0,
    created_at    TIMESTAMPTZ,
    updated_at    TIMESTAMPTZ
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_ai_conversations_session_id ON ai_conversations (session_id);
CREATE INDEX IF NOT EXISTS idx_ai_conversations_user_updated ON ai_conversations (user_id, updated_at DESC);
