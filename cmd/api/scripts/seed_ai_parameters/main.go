// seed_ai_parameters crea (o actualiza) el registro AI_SERVER de ai_parameters:
// la URL y el token del servidor de IA que usa el asistente del entrenador.
//
// Lee la URL y el token del entorno para que el token nunca quede en la línea
// de comandos ni en el historial de la shell:
//
//	AI_SERVER_URL=http://127.0.0.1:8100 AI_SERVER_TOKEN=... go run ./cmd/api/scripts/seed_ai_parameters
//
// Sin AI_SERVER_TOKEN crea el registro apagado (active=false). Con token lo
// activa y pone en cero los fallos. Nunca corre contra producción.
package main

import (
	"fmt"
	"os"
	"strings"

	"gorm.io/gorm"

	"simple-arq-golang/cmd/api/config"
	"simple-arq-golang/cmd/api/daos"
	"simple-arq-golang/cmd/api/domains/dbs"
	"simple-arq-golang/cmd/api/infrastructure/postgresdb"
	"simple-arq-golang/cmd/api/services"
)

const description = "Servidor de IA del asistente: text_val_one = URL, text_val_two = token, " +
	"text_val_three = harness, numeric_val_one = fallos seguidos, numeric_val_two = tope de fallos"

func main() {
	if config.IsProductionStage() {
		fatal("no se corre contra producción")
	}
	db, err := postgresdb.ConfigDB(config.MyDB) // AutoMigrate crea ai_parameters si falta
	if err != nil {
		fatal("no se pudo conectar: %v", err)
	}
	row, err := upsert(db, strings.TrimSpace(os.Getenv("AI_SERVER_URL")), strings.TrimSpace(os.Getenv("AI_SERVER_TOKEN")))
	if err != nil {
		fatal("%v", err)
	}
	fmt.Printf("ai_parameters id=%d name=%s active=%t url=%s token=%s\n",
		row.ID, row.Name, row.Active, deref(row.TextValOne), mask(row.TextValTwo))
}

func upsert(db *gorm.DB, url, token string) (*dbs.AiParameter, error) {
	if url == "" {
		return nil, fmt.Errorf("falta AI_SERVER_URL")
	}
	var row dbs.AiParameter
	err := db.Where("name = ?", services.AiServerParamName).First(&row).Error
	if err != nil && err != gorm.ErrRecordNotFound {
		return nil, err
	}
	zero, limit, harness := 0, daos.DefaultAiMaxFailures, "rag"
	row.Name = services.AiServerParamName
	row.Description = description
	row.TextValOne = &url
	row.TextValThree = &harness
	row.NumericValOne = &zero
	if row.NumericValTwo == nil {
		row.NumericValTwo = &limit
	}
	if token != "" {
		row.TextValTwo = &token
	}
	row.Active = row.TextValTwo != nil && *row.TextValTwo != ""
	if err := db.Save(&row).Error; err != nil {
		return nil, err
	}
	return &row, nil
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func mask(s *string) string {
	if s == nil || *s == "" {
		return "(vacío)"
	}
	return fmt.Sprintf("(%d caracteres)", len(*s))
}

func fatal(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "seed_ai_parameters: "+format+"\n", args...)
	os.Exit(1)
}
