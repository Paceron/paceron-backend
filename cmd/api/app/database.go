package app

import (
	"fmt"
	"time"

	"gorm.io/gorm"

	"simple-arq-golang/cmd/api/config"
	"simple-arq-golang/cmd/api/infrastructure/customlogger"
	"simple-arq-golang/cmd/api/infrastructure/postgresdb"
)

const (
	// Cubren un corte corto del pooler sin demorar el diagnóstico de una base
	// que directamente no está.
	databaseOpenAttempts = 4
	databaseRetryDelay   = 3 * time.Second
)

func connectDatabase() (*gorm.DB, error) {
	return postgresdb.ConfigDB(config.MyDB)
}

// openDatabase abre la base (conexión y migraciones) reintentando los fallos.
// Nunca devuelve una base nil sin error: quien la recibe puede usarla.
func openDatabase(connect func() (*gorm.DB, error), attempts int, delay time.Duration) (*gorm.DB, error) {
	var lastErr error
	for attempt := 1; attempt <= attempts; attempt++ {
		db, err := connect()
		if err == nil && db != nil {
			return db, nil
		}
		if err == nil {
			err = fmt.Errorf("la conexión devolvió una base vacía")
		}
		lastErr = err
		customlogger.Warn(nil, "database not ready",
			customlogger.Tag("attempt", fmt.Sprintf("%d/%d", attempt, attempts)),
			customlogger.Tag("cause", err.Error()))
		if attempt < attempts {
			time.Sleep(delay)
		}
	}
	return nil, fmt.Errorf("no se pudo abrir la base en %d intentos: %w", attempts, lastErr)
}
