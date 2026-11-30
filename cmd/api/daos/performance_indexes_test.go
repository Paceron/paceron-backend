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
// se puede aplicar dos veces, deja extensión e índices, y las queries reales
// (búsquedas ILIKE, historial de pagos, intentos de competencia, par
// sesión/ejercicio y unseen por equipo) tienen camino indexado. Con tablas
// vacías hace falta enable_seqscan=off (SET LOCAL dentro de una transacción,
// si no no aplica) para que el planner no prefiera un Seq Scan; lo que se
// asserta es que exista un plan indexado concreto, no el costo.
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
		{
			name:     "idx_runner_session_competition_athlete",
			table:    "runner_session",
			contains: []string{"(competition_id, athlete_user_id)", "where (competition_id is not null)"},
		},
		{
			name:     "idx_session_exercise_instances_session_exercise",
			table:    "session_exercise_instances",
			contains: []string{"(session_instance_id, exercise_instance_id)"},
		},
		{
			name:     "idx_gamification_unseen_user_section_team",
			table:    "gamification_unseen",
			contains: []string{"(user_id, section, team_id)", "where (team_id is not null)"},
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

	queries := []struct {
		name  string
		query string
		// indexes: todos deben aparecer en el plan (el OR de trigram necesita
		// BitmapOr con una rama por índice).
		indexes []string
		// indexAlternatives: alcanza con uno. Con tablas vacías el planner
		// puede elegir el índice simple en lugar del compuesto; la existencia
		// y las columnas del compuesto ya se verifican arriba por catálogo.
		indexAlternatives []string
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
		{
			name:    "runner_session intento por competencia y atleta",
			query:   `SELECT COUNT(*) FROM runner_session WHERE competition_id = 1 AND athlete_user_id = 2`,
			indexes: []string{"idx_runner_session_competition_athlete"},
		},
		{
			name: "runner_session intentos por competencia del atleta",
			query: `SELECT cp.competition_id, COUNT(rs.id) AS attempt_count
				FROM competition_participant cp
				LEFT JOIN runner_session rs ON rs.competition_id = cp.competition_id AND rs.athlete_user_id = cp.user_id
				WHERE cp.user_id = 1 AND cp.competition_id IN (1, 2)
				GROUP BY cp.competition_id`,
			// Con tablas vacías el planner puede resolver el join con el índice
			// simple de competencia; en la query directa de dos columnas el
			// compuesto es siempre al menos igual de barato.
			indexAlternatives: []string{"idx_runner_session_competition_athlete", "idx_runner_session_competition"},
		},
		{
			name:    "session_exercise_instances par sesión/ejercicio",
			query:   `SELECT COUNT(*) FROM session_exercise_instances WHERE session_instance_id = 1 AND exercise_instance_id = 2`,
			indexes: []string{"idx_session_exercise_instances_session_exercise"},
		},
		{
			name:    "gamification_unseen por equipo",
			query:   `SELECT COUNT(*) FROM gamification_unseen WHERE user_id = 1 AND section = 'competitions' AND team_id = 2`,
			indexes: []string{"idx_gamification_unseen_user_section_team"},
		},
	}
	for _, tc := range queries {
		t.Run(tc.name, func(t *testing.T) {
			var plan []string
			// SET LOCAL solo aplica dentro de la transacción donde corre el
			// EXPLAIN; fuera de una transacción se ignora según cómo el pool
			// reutilice la conexión.
			require.NoError(t, db.Transaction(func(tx *gorm.DB) error {
				if err := tx.Exec("SET LOCAL enable_seqscan = off").Error; err != nil {
					return err
				}
				return tx.Raw("EXPLAIN (COSTS OFF) " + tc.query).Scan(&plan).Error
			}))
			require.NotEmpty(t, plan)
			joined := strings.ToLower(strings.Join(plan, "\n"))
			assert.NotContains(t, joined, "seq scan")
			// El OR de tres columnas exige los tres índices trigram (BitmapOr);
			// con seqscan apagado, si falta uno el planner no tiene otra rama.
			for _, index := range tc.indexes {
				assert.Contains(t, joined, index)
			}
			if len(tc.indexAlternatives) > 0 {
				matched := false
				for _, index := range tc.indexAlternatives {
					matched = matched || strings.Contains(joined, index)
				}
				assert.True(t, matched, "el plan debería usar alguno de %v:\n%s",
					tc.indexAlternatives, strings.Join(plan, "\n"))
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
