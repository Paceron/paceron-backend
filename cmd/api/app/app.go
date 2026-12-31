package app

import (
	"context"
	"fmt"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"simple-arq-golang/cmd/api/config"
	"simple-arq-golang/cmd/api/controllers"
	"simple-arq-golang/cmd/api/daos"
	"simple-arq-golang/cmd/api/delegates"
	"simple-arq-golang/cmd/api/infrastructure/crypto"
	"simple-arq-golang/cmd/api/infrastructure/customlogger"
	"simple-arq-golang/cmd/api/infrastructure/httpclient"
	"simple-arq-golang/cmd/api/infrastructure/mailer"
	"simple-arq-golang/cmd/api/realtime"
	"simple-arq-golang/cmd/api/restclients/exampleweatherclient"
	"simple-arq-golang/cmd/api/restclients/expopushclient"
	"simple-arq-golang/cmd/api/restclients/mercadopagoclient"
	"simple-arq-golang/cmd/api/restclients/storageclient"
	"simple-arq-golang/cmd/api/services"
)

type Application struct {
	// requireAdminRole gatea mutaciones de roles/tiers/permissions (D2,
	// modulo-administrador-sistema) — ver RequireAdminRole en middleware.go.
	requireAdminRole gin.HandlerFunc
	// touchLastSeen actualiza users.last_seen_at con throttle (D4,
	// modulo-administrador-sistema) — ver TouchLastSeenMiddleware en
	// middleware.go, registrado después de AuthMiddleware para toda ruta
	// autenticada.
	touchLastSeen                gin.HandlerFunc
	adminOperationsController    controllers.AdminOperationsController
	adminFinanceController       controllers.AdminFinanceController
	tosController                controllers.TosController
	pingController               controllers.PingController
	userController               controllers.UserController
	authController               controllers.AuthController
	exampleWeatherController     controllers.ExampleWeatherController
	userWeatherController        controllers.UserWeatherController
	permissionController         controllers.PermissionController
	tierController               controllers.TierController
	roleController               controllers.RoleController
	tierPermissionController     controllers.TierPermissionController
	userRoleController           controllers.UserRoleController
	adminRoleController          controllers.AdminRoleController
	adminUserController          controllers.AdminUserController
	userTotpController           controllers.UserTotpController
	permissionsQueryController   controllers.PermissionsQueryController
	passwordResetController      controllers.PasswordResetController
	teamController               controllers.TeamController
	groupController              controllers.GroupController
	teamUserController           controllers.TeamUserController
	groupUserController          controllers.GroupUserController
	invitationController         controllers.InvitationController
	joinRequestController        controllers.JoinRequestController
	exerciseController           controllers.ExerciseController
	sessionController            controllers.SessionController
	trainingPlanController       controllers.TrainingPlanController
	calendarController           controllers.CalendarController
	pushTokenController          controllers.PushTokenController
	notificationController       controllers.NotificationController
	paymentController            controllers.PaymentController
	paymentHistoryController     controllers.PaymentHistoryController
	activityComparisonController controllers.ActivityComparisonController
	tierSubscriptionController   controllers.TierSubscriptionController
	// suscripcion-teams-split
	mpConnectController         controllers.MPConnectControllerInterface
	platformSettingController   controllers.PlatformSettingControllerInterface
	teamSubscriptionController  controllers.TeamSubscriptionControllerInterface
	teamConfigurationController controllers.TeamConfigurationControllerInterface
	attendanceController        controllers.AttendanceController
	workoutFeedbackController   controllers.WorkoutFeedbackController
	dashboardController         controllers.DashboardController
	trainerHomeKpisController   controllers.TrainerHomeKpisController
	sessionMessageController    controllers.SessionMessageController
	runnerSessionController     controllers.RunnerSessionController
	// Estado batch de participantes de la pantalla en vivo (session-participants-status).
	sessionParticipantsStatusController controllers.SessionParticipantsStatusController
	streakController                    controllers.StreakController
	gamificationSeenController          controllers.GamificationSeenController
	achievementsController              controllers.AchievementsController
	leaderboardController               controllers.LeaderboardController
	competitionController               controllers.CompetitionController
	// Gateway WebSocket (ws-gateway-sesiones): hub + authorizer session:{id} + orígenes CORS.
	realtimeGateway *realtime.Gateway
}

// NewApplication arma el grafo de dependencias sobre una base ya abierta. La
// conexión la resuelve StartApp (ver openDatabase): los tests que solo miran
// rutas pasan nil.
func NewApplication(db *gorm.DB) *Application {
	// Mailer: una única instancia compartida por todos los flujos que envían correo.
	// Si falla su construcción se deja la interfaz en nil (no un *Client nulo), para
	// que los chequeos `mailer != nil` de los services sigan funcionando.
	var mailerClient mailer.MailerInterface
	mailerLogger := customlogger.NewHTTPClientLogger()
	resendClient, err := mailer.New(
		mailer.WithAPIKey(config.MyMailer.APIKey),
		mailer.WithFrom(config.MyMailer.From),
		mailer.WithLogger(mailerLogger),
	)
	if err != nil {
		customlogger.Error(nil, "error initializing mailer", err)
	} else {
		mailerClient = resendClient
	}

	// Push notifications: cliente HTTP plano contra la API pública de Expo, sin SDK
	// (mismo patrón que exampleWeatherClient). pushTokenDao se comparte entre todos
	// los services que disparan notificaciones (user, team_user, invitation).
	pushTokenDao := daos.NewPushTokenDao(db)
	expoPushHTTPClient := httpclient.New(
		httpclient.WithBaseURL("https://exp.host"),
		httpclient.WithTimeout(8*time.Second),
		httpclient.WithRetry(2, 500*time.Millisecond),
		httpclient.WithLogger(customlogger.NewHTTPClientLogger()),
	)
	expoPushClient := expopushclient.New(expoPushHTTPClient)

	// Centro de notificaciones: todo push queda además guardado.
	notificationDao := daos.NewNotificationDao(db)
	notifier := services.NewNotifier(notificationDao, pushTokenDao, expoPushClient)
	services.UseNotifier(notifier)
	notificationService := services.NewNotificationService(notificationDao)
	notificationController := controllers.NewNotificationController(notificationService)

	// Storage: fotos de perfil de usuario e ícono de equipo, S3-compatible contra
	// Supabase Storage o contra el storage local del docker-compose, según el
	// stage que resolvió config (testing/producción/local).
	storageClientInstance, err := storageclient.New(context.Background(), storageclient.Options{
		Endpoint:        config.MyStorage.Endpoint,
		Region:          config.MyStorage.Region,
		AccessKeyID:     config.MyStorage.AccessKeyID,
		SecretAccessKey: config.MyStorage.SecretAccessKey,
		Bucket:          config.MyStorage.Bucket,
		ForcePathStyle:  config.MyStorage.ForcePathStyle,
		PublicBaseURL:   config.MyStorage.PublicBaseURL,
	})
	if err != nil {
		customlogger.Error(nil, "error initializing storage client", err)
	}

	// User flow
	userDao := daos.NewUserDao(db)
	refreshTokenDao := daos.NewRefreshTokenDao(db)
	userService := services.NewUserService(userDao, mailerClient, pushTokenDao, refreshTokenDao, expoPushClient, storageClientInstance)
	userController := controllers.NewUserController(userService)

	// Role flow (roleDao/userRoleDao también los necesita authService para los claims
	// de roles del access token)
	roleDao := daos.NewRoleDao(db)
	roleService := services.NewRoleService(roleDao)
	roleController := controllers.NewRoleController(roleService)

	userRoleDao := daos.NewUserRoleDao(db)
	requireAdminRole := RequireAdminRole(roleDao, userRoleDao)

	// Auth flow
	authDao := daos.NewAuthDao(db)
	authService := services.NewAuthService(authDao, userRoleDao, roleDao, refreshTokenDao, mailerClient)
	authController := controllers.NewAuthController(authService)

	// Password reset flow
	passwordResetDao := daos.NewPasswordResetDao(db)
	passwordResetService := services.NewPasswordResetService(authDao, userDao, passwordResetDao, refreshTokenDao, mailerClient)
	passwordResetController := controllers.NewPasswordResetController(passwordResetService)

	// Example Weather flow
	restClientConfig := config.LoadRestClientConfig()
	customlogger.Info(nil, "initializing restclient",
		customlogger.Tag("base_url", restClientConfig.BaseURL),
		customlogger.Tag("timeout", restClientConfig.Timeout.String()),
		customlogger.Tag("max_retries", fmt.Sprintf("%d", restClientConfig.MaxRetries)),
	)

	loggerAdapter := customlogger.NewHTTPClientLogger()
	restClient := httpclient.New(
		httpclient.WithBaseURL(restClientConfig.BaseURL),
		httpclient.WithTimeout(restClientConfig.Timeout),
		httpclient.WithRetry(restClientConfig.MaxRetries, restClientConfig.RetryDelay),
		httpclient.WithLogger(loggerAdapter),
	)

	exampleWeatherClient := exampleweatherclient.New(restClient)
	exampleWeatherService := services.NewExampleWeatherService(exampleWeatherClient)
	exampleWeatherController := controllers.NewExampleWeatherController(exampleWeatherService)

	// Delegate: comunicación entre servicios
	// inyecta servicios en lugar de que se importen entre sí
	userWeatherDelegate := delegates.NewUserWeatherDelegate(userService, exampleWeatherService)
	userWeatherController := controllers.NewUserWeatherController(userWeatherDelegate)

	// Permission flow
	permissionDao := daos.NewPermissionDao(db)
	permissionService := services.NewPermissionService(permissionDao)
	permissionController := controllers.NewPermissionController(permissionService)

	// Tier flow
	tierDao := daos.NewTierDao(db)
	tierService := services.NewTierService(tierDao, roleDao)
	tierController := controllers.NewTierController(tierService)

	// Tier Permission flow
	tierPermissionDao := daos.NewTierPermissionDao(db)
	tierPermissionService := services.NewTierPermissionService(tierPermissionDao, tierDao, permissionDao, roleDao)
	tierPermissionController := controllers.NewTierPermissionController(tierPermissionService)

	// Team User flow (needed by teamService, groupService, and userRoleService's
	// entrenador activation/deactivation)
	teamUserDao := daos.NewTeamUserDao(db)
	teamDao := daos.NewTeamDao(db)
	installmentDao := daos.NewInstallmentDao(db) // ledger compartido tier/equipo (change suscripcion-teams-split)

	// User Role flow
	userRoleService := services.NewUserRoleService(userRoleDao, roleDao, tierDao, userDao, teamUserDao, db)
	userRoleController := controllers.NewUserRoleController(userRoleService)

	// Permissions Query flow
	// tierSubscriptionDao (ledger de suscripciones de tier) se declara acá porque
	// permissionsQueryService lo necesita para resolver el tier por sub vigente;
	// se reutiliza en el flujo de tier subscriptions más abajo.
	tierSubscriptionDao := daos.NewTierSubscriptionDao(db)
	permissionsQueryService := services.NewPermissionsQueryService(userDao, userRoleDao, roleDao, tierDao, tierPermissionDao, permissionDao, tierSubscriptionDao)
	permissionsQueryController := controllers.NewPermissionsQueryController(permissionsQueryService)

	// Group flow (groupDao/groupUserDao también los necesita teamService para
	// cascadear el soft-delete al eliminar un equipo)
	groupDao := daos.NewGroupDao(db)
	groupUserDao := daos.NewGroupUserDao(db)
	groupService := services.NewGroupService(groupDao, teamDao, teamUserDao)

	// Invitation DAO (también lo necesita teamService para cascadear el soft-delete)
	invitationDao := daos.NewInvitationDao(db)

	// Join Request DAO
	joinRequestDao := daos.NewJoinRequestDao(db)

	// DAO de conexiones MP (lo necesitan teamService/invitationService para el
	// flag can_receive_payments, además de mp_connect y el split de pagos)
	sellerConnDao := daos.NewSellerConnectionDao(db)

	// Team flow
	teamService := services.NewTeamService(teamDao, userDao, userRoleDao, roleDao, teamUserDao, groupDao, groupUserDao, invitationDao, storageClientInstance, sellerConnDao)

	// Team User flow. Se construye antes del delegate porque la vista previa
	// pública compone equipo + grupos + roster.
	teamUserService := services.NewTeamUserService(teamUserDao, teamDao, userDao, groupDao, groupUserDao, mailerClient, pushTokenDao, expoPushClient, installmentDao, db)
	teamUserController := controllers.NewTeamUserController(teamUserService)

	// Team Delegate (coordina team + group + roster)
	teamDelegate := delegates.NewTeamDelegate(teamService, groupService, teamUserService)
	teamController := controllers.NewTeamController(teamService, teamDelegate)
	groupController := controllers.NewGroupController(groupService)

	// Group User flow
	groupUserService := services.NewGroupUserService(groupUserDao, groupDao, userDao, teamUserDao)
	groupUserController := controllers.NewGroupUserController(groupUserService)

	// Invitation flow
	invitationService := services.NewInvitationService(userDao, teamDao, invitationDao, teamUserDao, groupDao, groupUserDao, mailerClient, pushTokenDao, expoPushClient, installmentDao, db, sellerConnDao)
	invitationController := controllers.NewInvitationController(invitationService)

	// Join Request flow
	joinRequestService := services.NewJoinRequestService(joinRequestDao, teamDao, teamUserDao, userDao, groupDao, groupUserDao, installmentDao, db)
	joinRequestController := controllers.NewJoinRequestController(services.WithJoinRequestNotices(joinRequestService, notifier, joinRequestDao, teamDao))

	// Catalog flow (Exercise/Session/TrainingPlan)
	exerciseDao := daos.NewExerciseDao(db)
	sessionDao := daos.NewSessionDao(db)
	sessionExerciseDao := daos.NewSessionExerciseDao(db)
	trainingPlanDao := daos.NewTrainingPlanDao(db)
	planActivityDao := daos.NewPlanActivityDao(db)
	groupAssignmentDao := daos.NewGroupAssignmentDao(db)

	exerciseService := services.NewExerciseService(exerciseDao)
	exerciseController := controllers.NewExerciseController(exerciseService)

	sessionService := services.NewSessionService(sessionDao, sessionExerciseDao, exerciseDao)
	calendarService := services.NewCalendarService(groupAssignmentDao, groupDao, teamDao, groupUserDao, teamUserDao, trainingPlanDao, planActivityDao, sessionDao, db)
	sessionController := controllers.NewSessionController(sessionService)
	calendarController := controllers.NewCalendarController(services.WithCalendarNotices(calendarService, notifier, groupAssignmentDao, groupDao, groupUserDao))

	trainingPlanService := services.NewTrainingPlanService(trainingPlanDao, planActivityDao, sessionDao, groupAssignmentDao)
	trainingPlanController := controllers.NewTrainingPlanController(trainingPlanService)

	// Push token flow
	pushTokenService := services.NewPushTokenService(pushTokenDao)
	pushTokenController := controllers.NewPushTokenController(pushTokenService)

	// DAOs para split de equipos
	settingDao := daos.NewPlatformSettingDao(db)
	encryptor := crypto.NewAESGCMEncryptor(config.TokenEncryptionKey)
	mpClient := mercadopagoclient.New()

	// MP Connect flow
	mpConnectService := services.NewMPConnectService(sellerConnDao, mpClient, encryptor,
		config.MyMP.OAuthClientID, config.MyMP.OAuthClientSecret, config.MyMP.OAuthRedirectURI)
	mpConnectController := controllers.NewMPConnectController(mpConnectService,
		config.MyMP.OAuthWebReturnURL, config.MyMP.OAuthAppReturnURL)

	// Platform Settings flow
	platformSettingService := services.NewPlatformSettingService(settingDao, userDao, roleDao, userRoleDao)
	platformSettingController := controllers.NewPlatformSettingController(platformSettingService)

	// Admin role flow (modulo-administrador-sistema): otorgar/revocar el rol
	// admin, siempre sobre OTRO usuario, nunca sobre el propio actor.
	adminAuditLogDao := daos.NewAdminAuditLogDao(db)
	adminRoleService := services.NewAdminRoleService(roleDao, userRoleDao, tierDao, userDao, adminAuditLogDao)
	adminRoleController := controllers.NewAdminRoleController(adminRoleService)

	// Listado administrativo de usuarios + moderación de cuentas de
	// terceros (sección 5, modulo-administrador-sistema).
	adminUserDao := daos.NewAdminUserDao(db)
	adminUserService := services.NewAdminUserService(roleDao, userRoleDao, userDao, adminUserDao, adminAuditLogDao)
	adminUserController := controllers.NewAdminUserController(adminUserService)

	// Segundo factor (TOTP) para el modo admin (D9, modulo-administrador-sistema).
	userTotpSecretDao := daos.NewUserTotpSecretDao(db)
	userTotpService := services.NewUserTotpService(userTotpSecretDao, userDao, encryptor)
	userTotpController := controllers.NewUserTotpController(userTotpService)

	// Payment flow (con dependencias para split de equipos)
	paymentDao := daos.NewPaymentDao(db)
	paymentService := services.NewPaymentService(paymentDao, mpClient, db,
		sellerConnDao, teamDao, teamUserDao, settingDao, installmentDao, encryptor)
	paymentController := controllers.NewPaymentController(paymentService)

	// Historial de pagos y cobros (change historial-pagos-cobros-entrenador)
	paymentHistoryDao := daos.NewPaymentHistoryDao(db)
	paymentHistoryService := services.NewPaymentHistoryService(paymentHistoryDao, settingDao)
	paymentHistoryController := controllers.NewPaymentHistoryController(paymentHistoryService)

	// Finanzas globales (D8, modulo-administrador-sistema): mismo settingDao
	// (comisión vigente) que el resumen de un entrenador, DAO propio sin
	// scope de seller.
	adminFinanceDao := daos.NewAdminFinanceDao(db)
	adminFinanceService := services.NewAdminFinanceService(roleDao, userRoleDao, adminFinanceDao, settingDao)
	adminFinanceController := controllers.NewAdminFinanceController(adminFinanceService)

	// Versionado de ToS con reaceptación bloqueante (D6, modulo-administrador-sistema).
	// Publish/List/Stats son admin-only (check en el service); Current/Accept son
	// para CUALQUIER usuario autenticado.
	tosVersionDao := daos.NewTosVersionDao(db)
	tosService := services.NewTosService(roleDao, userRoleDao, tosVersionDao, adminAuditLogDao)
	tosController := controllers.NewTosController(tosService)

	// Tier subscription flow (ledger de suscripciones de tier por usuario/rol)
	tierSubscriptionService := services.NewTierSubscriptionService(db, userRoleDao, roleDao, tierDao, tierSubscriptionDao, installmentDao)
	tierSubscriptionController := controllers.NewTierSubscriptionController(tierSubscriptionService)

	// Team Subscription flow (D3: GET /api/v1/users/:id/teams/:team_id/subscription)
	teamSubscriptionService := services.NewTeamSubscriptionService(teamDao, teamUserDao, installmentDao)
	teamSubscriptionController := controllers.NewTeamSubscriptionController(teamSubscriptionService)

	// Team Configuration flow (configuración por tier del entrenador)
	teamConfigurationService := services.NewTeamConfigurationService(roleDao, userRoleDao, tierSubscriptionDao, tierDao)
	teamConfigurationController := controllers.NewTeamConfigurationController(teamConfigurationService)

	// Attendance DAO/service (asistencia por QR + gestión de asistencia del
	// entrenador). El controller se construye después del notifier: emite
	// update:attendance_event (Gap 28) con la misma instancia compartida.
	attendanceDao := daos.NewAttendanceDao(db)
	attendanceService := services.NewAttendanceService(attendanceDao, groupDao, groupUserDao, userDao, config.AttendanceBaseURL)

	// Realtime WS gateway (ws-gateway-sesiones D8): hub en memoria + authorizer
	// session:{id} (delega HasInstanceAccess) + mismos orígenes que el middleware CORS.
	sessionInstanceDao := daos.NewSessionInstanceDao(db)

	// Workout Feedback flow (feedback de entrenamiento)
	workoutFeedbackDao := daos.NewWorkoutFeedbackDao(db)
	workoutFeedbackService := services.NewWorkoutFeedbackService(workoutFeedbackDao, sessionInstanceDao)

	// Comparación planificado vs realizado (comparacion-planificado-realizado):
	// DAO de solo lectura propio + HasInstanceAccess para el acceso.
	activityComparisonDao := daos.NewActivityComparisonDao(db)
	activityComparisonService := services.NewActivityComparisonService(activityComparisonDao, sessionInstanceDao)
	activityComparisonController := controllers.NewActivityComparisonController(activityComparisonService)
	realtimeHub := realtime.NewHub()
	realtimeGateway := realtime.NewGateway(realtimeHub, newChannelAuthorizer(sessionInstanceDao), allowedOrigins())

	// Supervisión operativa (sección 6, modulo-administrador-sistema):
	// presencia (last_seen_at, tocada por TouchLastSeenMiddleware) +
	// resumen operativo (usuarios online, altas, sesiones en vivo del Hub).
	presenceDao := daos.NewPresenceDao(db)
	adminOperationsDao := daos.NewAdminOperationsDao(db)
	adminOperationsService := services.NewAdminOperationsService(roleDao, userRoleDao, adminOperationsDao, realtimeHub, sessionChannelPrefix)
	adminOperationsController := controllers.NewAdminOperationsController(adminOperationsService)
	touchLastSeen := TouchLastSeenMiddleware(presenceDao)

	// Gamificación (gamificacion-core E1): rachas recalculadas fresco del
	// histórico; unseen para el punto rojo con su POST seen; trigger de racha
	// post-write del PATCH de runner session (hook async best-effort D3).
	gamificationDao := daos.NewGamificationDao(db)
	streakService := services.NewStreakService(gamificationDao)
	streakController := controllers.NewStreakController(streakService)
	gamificationSeenController := controllers.NewGamificationSeenController(services.NewGamificationSeenService(gamificationDao))
	streakTrigger := services.NewStreakTriggerService(gamificationDao, streakService)

	// Gamificación (gamificacion-core E2): catálogo + evaluadores de logros.
	// La misma instancia alimenta la vitrina y el hook de evaluación (trigger)
	// que los controllers llevan opcional.
	achievementDao := daos.NewAchievementDao(db)
	achievementsService := services.NewAchievementsService(achievementDao, gamificationDao, streakService, pushTokenDao, expoPushClient)
	achievementsController := controllers.NewAchievementsController(achievementsService)

	// Gamificación (gamificacion-core E3): leaderboard por team (D7).
	leaderboardService := services.NewLeaderboardService(daos.NewLeaderboardDao(db))
	leaderboardController := controllers.NewLeaderboardController(leaderboardService)

	// Gamificación (gamificacion-core E4.1/E4.2): competencias (CRUD +
	// moderación + cierre con winners).
	// D7: el broadcast de feedback sale hub→Notifier→hook en el controller.
	// La misma instancia alimenta los WS de competencias (E4.2, D9).
	realtimeNotifier := realtime.NewHubNotifier(realtimeHub)

	competitionDao := daos.NewCompetitionDao(db)
	// DAO de runner sessions compartido: el intake de intentos de competencias
	// de ruta (competencias-ruta-intake D2) inserta el wip tagueado con el
	// mismo DAO que el flujo normal del corredor.
	runnerSessionDao := daos.NewRunnerSessionDao(db)
	competitionService := services.NewCompetitionService(competitionDao, pushTokenDao, expoPushClient, runnerSessionDao)
	competitionController := controllers.NewCompetitionController(competitionService, realtimeNotifier)
	workoutFeedbackController := controllers.NewWorkoutFeedbackController(workoutFeedbackService, realtimeNotifier, achievementsService)
	attendanceController := controllers.NewAttendanceController(attendanceService, realtimeNotifier, achievementsService)

	// Session messages (chat de sesión instanciada, Gap 27). El controller emite
	// control:message_created con la misma instancia compartida del notifier.
	sessionMessageDao := daos.NewSessionMessageDao(db)
	sessionMessageService := services.NewSessionMessageService(sessionMessageDao, sessionInstanceDao, groupAssignmentDao, groupDao, teamDao)
	sessionMessageController := controllers.NewSessionMessageController(sessionMessageService, realtimeNotifier)

	// Runner Session flow (estado de sesión del corredor, wip -> finished).
	// Gap 26: gateway presencial = gate D9 del corredor + hooks D7 de
	// apertura/cierre del entrenador; el controller emite update:session_state.
	presencialSessionService := services.NewPresencialSessionService(groupAssignmentDao)
	// Dashboard analítico (change dashboard-analitico-rendimiento): el scope del
	// solicitante se resuelve una vez por request (dashboardScopeService) y el
	// dashboardDao ya lo recibe resuelto — ningún DAO del dashboard acepta un
	// group_id crudo.
	dashboardDao := daos.NewDashboardDao(db)
	dashboardScopeService := services.NewDashboardScopeService(groupDao, teamDao)
	dashboardService := services.NewDashboardService(dashboardDao, dashboardScopeService, userDao, groupUserDao)
	dashboardController := controllers.NewDashboardController(dashboardService)
	trainerHomeKpisService := services.NewTrainerHomeKpisService(
		daos.NewTrainerHomeKpisDao(db), paymentHistoryDao,
	)
	trainerHomeKpisController := controllers.NewTrainerHomeKpisController(trainerHomeKpisService)

	// `runnerSessionDao` ya se creó arriba: el intake de competencias de ruta
	// (develop) lo comparte con el flujo normal del corredor.
	runnerSessionService := services.NewRunnerSessionServiceWithAccess(runnerSessionDao, sessionInstanceDao, presencialSessionService, competitionDao)

	sessionRecordService := services.NewSessionRecordService(runnerSessionDao, sessionInstanceDao, daos.NewSessionRecordDao(db), presencialSessionService, competitionDao)
	runnerSessionController := controllers.NewRunnerSessionControllerWithRecord(runnerSessionService, sessionRecordService, presencialSessionService, realtimeNotifier, streakTrigger, achievementsService)

	// Estado batch de participantes de la sesión en vivo
	// (session-participants-status): cinco lecturas constantes, reutilizando
	// los DAOs de calendario, roster, runner_session y feedback ya construidos.
	teamMembershipDao := daos.NewTeamMembershipDao(db)
	sessionParticipantsStatusService := services.NewSessionParticipantsStatusService(
		groupAssignmentDao, groupUserDao, teamMembershipDao, runnerSessionDao, workoutFeedbackDao,
	)
	sessionParticipantsStatusController := controllers.NewSessionParticipantsStatusController(sessionParticipantsStatusService)

	return &Application{
		requireAdminRole:                    requireAdminRole,
		touchLastSeen:                       touchLastSeen,
		adminOperationsController:           adminOperationsController,
		adminFinanceController:              adminFinanceController,
		tosController:                       tosController,
		pingController:                      controllers.NewPingController(),
		userController:                      userController,
		authController:                      authController,
		exampleWeatherController:            exampleWeatherController,
		userWeatherController:               userWeatherController,
		permissionController:                permissionController,
		tierController:                      tierController,
		roleController:                      roleController,
		tierPermissionController:            tierPermissionController,
		userRoleController:                  userRoleController,
		adminRoleController:                 adminRoleController,
		adminUserController:                 adminUserController,
		userTotpController:                  userTotpController,
		permissionsQueryController:          permissionsQueryController,
		passwordResetController:             passwordResetController,
		teamController:                      teamController,
		groupController:                     groupController,
		teamUserController:                  teamUserController,
		groupUserController:                 groupUserController,
		invitationController:                invitationController,
		joinRequestController:               joinRequestController,
		exerciseController:                  exerciseController,
		sessionController:                   sessionController,
		trainingPlanController:              trainingPlanController,
		calendarController:                  calendarController,
		pushTokenController:                 pushTokenController,
		notificationController:              notificationController,
		paymentController:                   paymentController,
		paymentHistoryController:            paymentHistoryController,
		activityComparisonController:        activityComparisonController,
		tierSubscriptionController:          tierSubscriptionController,
		mpConnectController:                 mpConnectController,
		platformSettingController:           platformSettingController,
		teamSubscriptionController:          teamSubscriptionController,
		teamConfigurationController:         teamConfigurationController,
		attendanceController:                attendanceController,
		workoutFeedbackController:           workoutFeedbackController,
		dashboardController:                 dashboardController,
		trainerHomeKpisController:           trainerHomeKpisController,
		sessionMessageController:            sessionMessageController,
		runnerSessionController:             runnerSessionController,
		sessionParticipantsStatusController: sessionParticipantsStatusController,
		streakController:                    streakController,
		gamificationSeenController:          gamificationSeenController,
		achievementsController:              achievementsController,
		leaderboardController:               leaderboardController,
		competitionController:               competitionController,
		realtimeGateway:                     realtimeGateway,
	}
}
