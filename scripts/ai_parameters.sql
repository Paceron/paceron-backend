-- Paramétrica del servidor de IA (asistente del entrenador).
-- Mismo esquema que crea GORM AutoMigrate desde dbs.AiParameter: correr esto a
-- mano o levantar el backend da la misma tabla (el índice único usa el nombre
-- que pone GORM, así AutoMigrate no lo duplica).
--
-- Registro AI_SERVER:
--   text_val_one    URL base del servidor de IA (el harness, no el motor)
--   text_val_two    token de servicio (el AI_SERVICE_TOKEN del servidor de IA)
--   text_val_three  harness ("rag")
--   numeric_val_one fallos de conexión seguidos (el backend lo maneja)
--   numeric_val_two tope de fallos antes de desactivar (10)
--
-- Reemplazá <TOKEN> antes de correrlo. Para rotar la clave o cambiar la URL,
-- volvé a correr solo el INSERT: actualiza el registro, lo reactiva y pone los
-- fallos en 0.

CREATE TABLE IF NOT EXISTS ai_parameters (
    id              bigserial PRIMARY KEY,
    name            varchar(10)  NOT NULL,
    description     varchar(500),
    active          boolean      NOT NULL DEFAULT false,
    text_val_one    varchar(200),
    text_val_two    varchar(200),
    text_val_three  varchar(200),
    text_val_four   varchar(200),
    numeric_val_one bigint,
    numeric_val_two bigint
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_ai_parameters_name ON ai_parameters (name);

INSERT INTO ai_parameters (name, description, active, text_val_one, text_val_two, text_val_three, numeric_val_one, numeric_val_two)
VALUES (
    'AI_SERVER',
    'Servidor de IA del asistente: text_val_one = URL, text_val_two = token, text_val_three = harness, numeric_val_one = fallos seguidos, numeric_val_two = tope de fallos',
    true,
    'http://127.0.0.1:8100',
    '<TOKEN>',
    'rag',
    0,
    10
)
ON CONFLICT (name) DO UPDATE SET
    active          = true,
    text_val_one    = EXCLUDED.text_val_one,
    text_val_two    = EXCLUDED.text_val_two,
    text_val_three  = EXCLUDED.text_val_three,
    numeric_val_one = 0;
