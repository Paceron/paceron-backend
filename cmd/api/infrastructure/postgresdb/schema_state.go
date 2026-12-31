package postgresdb

import (
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"reflect"
	"sort"
	"strings"
	"time"

	"gorm.io/gorm"

	"simple-arq-golang/cmd/api/domains/constants"
	"simple-arq-golang/cmd/api/infrastructure/customlogger"
)

// Revisar el esquema completo son unas 880 consultas en serie. Con la base al
// lado no se nota; con Render y la base en regiones distintas (unos 160 ms por
// consulta) cada arranque dejaba la API más de dos minutos sin responder. Por
// eso se guarda la huella del esquema aplicado: si no cambió, no se revisa.

// envForceMigrate obliga a revisar aunque la huella coincida. Hace falta si
// alguien cambió el esquema a mano en la base.
const envForceMigrate = "DB_FORCE_MIGRATE"

// El SQL de las migraciones es parte de la huella: así, cambiar un índice o un
// backfill vuelve a revisar sin que nadie se acuerde de subir una versión.
//
//go:embed postgres.go
var migrationSource string

//go:embed backfill_source_exercise.go
var backfillSource string

// schemaFingerprint resume todo lo que decide el esquema: los modelos con sus
// tags, el código de las migraciones y los valores que ese código lee de afuera.
func schemaFingerprint(models []any) string {
	hash := sha256.New()
	for _, model := range models {
		t := reflect.TypeOf(model)
		for t.Kind() == reflect.Pointer {
			t = t.Elem()
		}
		if named, ok := model.(interface{ TableName() string }); ok {
			fmt.Fprintf(hash, "table %s\n", named.TableName())
		}
		describeType(hash, t, "")
	}
	kinds := constants.LegacyExerciseKindMigrations()
	legacy := make([]string, 0, len(kinds))
	for from, to := range kinds {
		legacy = append(legacy, fmt.Sprintf("%s>%s", from, to))
	}
	sort.Strings(legacy)
	fmt.Fprintln(hash, strings.Join(legacy, ","))
	fmt.Fprintln(hash, strings.ReplaceAll(migrationSource+backfillSource, "\r\n", "\n"))
	return hex.EncodeToString(hash.Sum(nil))
}

func describeType(w io.Writer, t reflect.Type, prefix string) {
	fmt.Fprintf(w, "%s%s\n", prefix, t.Name())
	for i := 0; i < t.NumField(); i++ {
		field := t.Field(i)
		fmt.Fprintf(w, "%s  %s %s `%s`\n", prefix, field.Name, field.Type, field.Tag.Get("gorm"))
		if field.Anonymous && field.Type.Kind() == reflect.Struct {
			describeType(w, field.Type, prefix+"  ")
		}
	}
}

// ensureSchema aplica las migraciones solo si la huella guardada es otra. Ante
// cualquier duda (no hay tabla, no hay fila, falla la lectura) revisa todo.
func ensureSchema(db *gorm.DB, fingerprint string, migrate func(*gorm.DB) error) error {
	force := strings.EqualFold(strings.TrimSpace(os.Getenv(envForceMigrate)), "true")
	if !force && appliedFingerprint(db) == fingerprint {
		customlogger.Info(nil, "schema unchanged, skipping migrations",
			customlogger.Tag("fingerprint", fingerprint[:12]))
		return nil
	}
	started := time.Now()
	if err := migrate(db); err != nil {
		return err
	}
	if err := saveFingerprint(db, fingerprint); err != nil {
		// La base quedó bien: solo se pierde el atajo del próximo arranque.
		customlogger.Warn(nil, "could not store schema fingerprint", customlogger.Tag("cause", err.Error()))
	}
	customlogger.Info(nil, "schema migrated",
		customlogger.Tag("fingerprint", fingerprint[:12]),
		customlogger.Tag("took", time.Since(started).Round(time.Millisecond).String()))
	return nil
}

func appliedFingerprint(db *gorm.DB) string {
	var fingerprint string
	if err := db.Raw(`SELECT fingerprint FROM schema_state WHERE id = 1`).Scan(&fingerprint).Error; err != nil {
		return ""
	}
	return fingerprint
}

func saveFingerprint(db *gorm.DB, fingerprint string) error {
	if err := db.Exec(`CREATE TABLE IF NOT EXISTS schema_state (
		id smallint PRIMARY KEY CHECK (id = 1),
		fingerprint text NOT NULL,
		applied_at timestamptz NOT NULL DEFAULT now()
	)`).Error; err != nil {
		return err
	}
	return db.Exec(`INSERT INTO schema_state (id, fingerprint) VALUES (1, ?)
		ON CONFLICT (id) DO UPDATE SET fingerprint = EXCLUDED.fingerprint, applied_at = now()`, fingerprint).Error
}
