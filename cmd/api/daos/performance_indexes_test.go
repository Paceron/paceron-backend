package daos

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"simple-arq-golang/cmd/api/testutils"
)

// TestDaos_PerformanceIndexesScript valida scripts/performance_indexes.sql:
// se puede aplicar dos veces, deja extensión e índices, y las búsquedas ILIKE
// tienen camino indexado. Con tablas vacías el planner necesita
// enable_seqscan=off para no preferir un Seq Scan; lo que se asserta es que
// exista un plan indexado concreto, no el costo.
func TestDaos_PerformanceIndexesScript(t *testing.T) {
	db := testutils.SetupTestDB(t)

	script, err := os.ReadFile(filepath.Join("..", "..", "..", "scripts", "performance_indexes.sql"))
	require.NoError(t, err)

	for i := 0; i < 2; i++ {
		require.NoError(t, applySQLScript(db, string(script)), "aplicación %d del script", i+1)
	}

	var installed bool
	require.NoError(t, db.Raw(`SELECT EXISTS (SELECT 1 FROM pg_extension WHERE extname = 'pg_trgm')`).Scan(&installed).Error)
	assert.True(t, installed, "pg_trgm debe quedar instalada")

	expected := []expectedIndex{
		{name: "idx_users_name_trgm", table: "users", contains: []string{"using gin", "(name gin_trgm_ops)"}},
		{name: "idx_users_surname_trgm", table: "users", contains: []string{"using gin", "(surname gin_trgm_ops)"}},
		{name: "idx_users_email_trgm", table: "users", contains: []string{"using gin", "(email gin_trgm_ops)"}},
		{name: "idx_teams_name_trgm", table: "teams", contains: []string{"using gin", "(name gin_trgm_ops)"}},
		{
			name:     "idx_payments_seller_concept_created_at_id",
			table:    "payments",
			contains: []string{"(seller_user_id, concept, created_at desc, id desc)"},
		},
	}
	for _, exp := range expected {
		var defs []string
		err := db.Raw(`SELECT indexdef FROM pg_indexes WHERE tablename = ? AND indexname = ?`, exp.table, exp.name).Scan(&defs).Error
		require.NoError(t, err)
		require.Len(t, defs, 1, "falta el índice %s en la tabla %s", exp.name, exp.table)
		def := strings.ToLower(defs[0])
		for _, want := range exp.contains {
			assert.Contains(t, def, strings.ToLower(want), "indexdef inesperado para %s: %s", exp.name, defs[0])
		}
	}

	require.NoError(t, db.Exec("SET LOCAL enable_seqscan = off").Error)

	queries := []struct {
		name    string
		query   string
		indexes []string
	}{
		{
			name:    "users name/surname/email ILIKE",
			query:   `SELECT id FROM users WHERE status = 'active' AND (name ILIKE '%ana%' OR surname ILIKE '%ana%' OR email ILIKE '%ana%') ORDER BY name ASC LIMIT 10`,
			indexes: []string{"idx_users_name_trgm", "idx_users_surname_trgm", "idx_users_email_trgm"},
		},
		{
			name:    "teams name ILIKE",
			query:   `SELECT id FROM teams WHERE visible = true AND deleted_at IS NULL AND name ILIKE '%ana%'`,
			indexes: []string{"idx_teams_name_trgm"},
		},
		{
			name:    "payments historial por vendedor ordenado",
			query:   `SELECT id FROM payments WHERE seller_user_id = 1 AND concept = 'team_subscription' ORDER BY created_at DESC, id DESC LIMIT 21`,
			indexes: []string{"idx_payments_seller_concept_created_at_id"},
		},
	}
	for _, tc := range queries {
		t.Run(tc.name, func(t *testing.T) {
			var plan []string
			require.NoError(t, db.Raw("EXPLAIN (COSTS OFF) "+tc.query).Scan(&plan).Error)
			require.NotEmpty(t, plan)
			joined := strings.ToLower(strings.Join(plan, "\n"))
			assert.NotContains(t, joined, "seq scan")
			// El OR de tres columnas exige los tres índices trigram (BitmapOr);
			// con seqscan apagado, si falta uno el planner no tiene otra rama.
			for _, index := range tc.indexes {
				assert.Contains(t, joined, index)
			}
		})
	}
}

// applySQLScript ejecuta el SQL sentencia por sentencia: el protocolo extendido
// de Postgres no acepta varios comandos en un mismo Exec.
func applySQLScript(db *gorm.DB, script string) error {
	var lines []string
	for _, line := range strings.Split(script, "\n") {
		if i := strings.Index(line, "--"); i >= 0 {
			line = line[:i]
		}
		lines = append(lines, line)
	}
	for _, stmt := range strings.Split(strings.Join(lines, "\n"), ";") {
		if strings.TrimSpace(stmt) == "" {
			continue
		}
		if err := db.Exec(stmt).Error; err != nil {
			return err
		}
	}
	return nil
}
