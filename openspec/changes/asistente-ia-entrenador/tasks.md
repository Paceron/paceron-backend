## 1. Backend

- [x] 1.1 Modelo `AiParameter` + AutoMigrate + DAO con incremento/desactivación atómicos
- [x] 1.2 `config.LoadAiServerEnv` (db/env)
- [x] 1.3 `restclients/aiserverclient` (URL y token por pedido; errores de conexión vs. errores del servidor)
- [x] 1.4 `AiAssistantService`: solo entrenadores, dueño de la sesión, conteo de fallos
- [x] 1.5 Controller + rutas + Swagger
- [x] 1.6 Script `seed_ai_parameters`

## 2. Pendiente

- [ ] 2.1 Crear la tabla y el registro `AI_SERVER` en testing (correr el backend o el script con el `.env` de testing)
- [ ] 2.2 Probar de punta a punta con el front (`feature/ai-assistant-chat`)
