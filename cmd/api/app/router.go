package app

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"

	"simple-arq-golang/cmd/api/config"
	"simple-arq-golang/cmd/api/daos"
	"simple-arq-golang/cmd/api/infrastructure/customlogger"
	"simple-arq-golang/cmd/api/infrastructure/warmup"
	"simple-arq-golang/cmd/api/services"

	"github.com/gin-gonic/gin"
)

const banner = `
 ____   _    ____ _____ ____   ___  _   _ 
|  _ \ / \  / ___| ____|  _ \ / _ \| \ | |
| |_) / _ \| |   |  _| | |_) | | | |  \| |
|  __/ ___ \ |___| |___|  _ <| |_| | |\  |
|_| /_/   \_\____|_____|_| \_\\___/|_| \_|
`

// bannerLocal se imprime SOLO bajo --stage=local. El log "stage resolved" dice
// a que ambiente se resolvio, pero pasa desapercibido en un scroll de arranque;
// esto es lo que uno ve. La ballena es el logo de Docker a proposito: el mensaje
// es "esto corre contra el stack de Docker", no "estoy en develop".
//
// Importa que la info sea accionable y no decorativa: los tres comandos del
// quickstart (local-logs, local-reset, local-restore) son lo que uno necesita
// cuando se acuerda de que esta mal, y el reminder del flag evita el error
// clasico — olvidarse del flag y estar pegando contra Supabase sin saberlo.
const bannerLocal = `
                       ##
                     ##  ##
     ##   ##    ##   ##  ##  ##
   ##  ## ##  ## ##  ##  ##  ## ##
  ##  ##  ##  ##  ##  ##  ##  ## ##
  ## ##    ########  ##  ##  ## ##
   ####   ##      ## ##  ##  ## ##
     ##  ##       ## ##  ##  ##
      ##  ##       ##########
       ####       ##  ##  ##
         ##        ####  ####

  ENTORNO LOCAL DOCKERIZADO

  base     postgresql://postgres:postgres@localhost:5432/paceron_local
  storage  http://localhost:9000     consola http://localhost:9001
  bucket   paceron-media (lectura publica)

  make local-logs      ver logs        make local-reset    borrar todo
  make local-restore   recargar la base desde Supabase

  Sin --stage=local esto no aparece: el flag es lo unico que activa el stack.
  No tenes flag? estas pegando contra Supabase. Ver docs/ENTORNO_LOCAL.md
`

// Router único de la app: además de Recovery, fija los proxies de confianza
// RFC1918 — determina qué peers pueden mover el resultado de c.ClientIP() vía
// X-Forwarded-For. Sin esto Gin confía en 0.0.0.0/0 y el rate limiter por IP
// es evadible (XFF forjado = bucket nuevo por request). El LB de Render es
// interno (RFC1918), así que camina el XFF desde la derecha y quedan a la
// vista el IP real del cliente y las entradas forjadas a la izquierda.
// Loopback NO está en la lista: un request directo de localhost ignora su XFF.
var trustedProxies = []string{"10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16"}

func newRouter() *gin.Engine {
	router := gin.New()
	_ = router.SetTrustedProxies(trustedProxies)
	router.Use(gin.Recovery())
	return router
}

func StartApp() {
	fmt.Print(banner)
	if config.IsLocalStage() {
		fmt.Print(bannerLocal)
	}
	customlogger.CustomConfig(customlogger.DebugLevel, true, true, true)
	customlogger.SetShowURL(true)

	// Loguear el stage resuelto no es un detalle: los tres se ven igual desde
	// afuera (misma app, mismos endpoints) y confundirse produce síntomas que
	// parecen bugs. El caso típico es haberse olvidado de --stage=local y estar
	// pegados contra la base de Supabase cloud sin saberlo.
	customlogger.Info(nil, "stage resolved", customlogger.Tag("stage", config.ResolvedStage()))

	// Antes de abrir la base ni registrar rutas: SEEDING_ENABLED sin
	// --stage=local aborta acá (design.md D14). Con la bandera inerte, que es el
	// estado de todos los deploys, no hay ninguna comprobación.
	config.AssertSeedingStage()
	if config.SeedingEnabled() {
		customlogger.Warn(nil, "seeding enabled: past calendar days are writable",
			customlogger.Tag("stage", config.ResolvedStage()))
	}

	// Sin base no hay nada que servir. Salir con error deja el motivo a la vista
	// en el deploy y Render reintenta solo; seguir con la base en nil hacía que
	// /ping respondiera 200 mientras toda otra consulta daba un 500 vacío.
	db, err := openDatabase(connectDatabase, databaseOpenAttempts, databaseRetryDelay)
	if err != nil {
		customlogger.Error(nil, "database unavailable, shutting down", err,
			customlogger.Tag("host", config.MyDB.Host),
			customlogger.Tag("stage", config.ResolvedStage()))
		os.Exit(1)
	}

	router := newRouter()
	app := NewApplication(db)
	mapUrls(router, app)
	go services.NewNotificationService(daos.NewNotificationDao(db)).PurgeOld()

	for _, route := range router.Routes() {
		customlogger.Info(nil, "endpoint registered",
			customlogger.Tag("method", route.Method),
			customlogger.Tag("path", route.Path),
			customlogger.Tag("handler", route.Handler))
	}

	warmupConfig := config.LoadWarmupConfig()
	if warmupConfig.Warning != "" {
		customlogger.Warn(nil, "warmup configuration warning",
			customlogger.Tag("warning", warmupConfig.Warning))
	}
	if warmupConfig.BaseURL != "" {
		customlogger.Info(nil, "starting server warmup",
			customlogger.Tag("base_url", warmupConfig.BaseURL),
			customlogger.Tag("interval", warmupConfig.Interval.String()))
		warmupContext, cancelWarmup := context.WithCancel(context.Background())
		defer cancelWarmup()
		go warmup.Run(warmupContext, warmupConfig)
	}

	baseCtx, cancelBaseCtx := context.WithCancel(context.Background())
	defer cancelBaseCtx()

	server := newHTTPServer(":8080", router, baseCtx)
	if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		customlogger.Error(nil, "error when trying to start the application", err)
		panic(err)
	}
}
