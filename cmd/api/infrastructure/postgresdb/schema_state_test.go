package postgresdb_test

import (
	"errors"
	"testing"

	"simple-arq-golang/cmd/api/infrastructure/postgresdb"
	"simple-arq-golang/cmd/api/testutils"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestSchemaFingerprint_CambiaConElModelo(t *testing.T) {
	type before struct {
		ID   int64  `gorm:"primaryKey"`
		Name string `gorm:"column:name"`
	}
	type newTag struct {
		ID   int64  `gorm:"primaryKey"`
		Name string `gorm:"column:name;index"`
	}
	type newField struct {
		ID    int64  `gorm:"primaryKey"`
		Name  string `gorm:"column:name"`
		Extra bool
	}

	base := postgresdb.SchemaFingerprint([]any{&before{}})

	assert.Equal(t, base, postgresdb.SchemaFingerprint([]any{&before{}}), "el mismo modelo da siempre la misma huella")
	assert.NotEqual(t, base, postgresdb.SchemaFingerprint([]any{&newTag{}}))
	assert.NotEqual(t, base, postgresdb.SchemaFingerprint([]any{&newField{}}))
	assert.NotEqual(t, base, postgresdb.SchemaFingerprint([]any{&before{}, &newTag{}}), "sumar una tabla también cuenta")
}

func TestSchemaFingerprint_ModelosReales(t *testing.T) {
	first := postgresdb.SchemaFingerprint(postgresdb.SchemaModels())
	assert.Len(t, first, 64)
	assert.Equal(t, first, postgresdb.SchemaFingerprint(postgresdb.SchemaModels()), "no puede depender del orden de un map")
}

func TestEnsureSchema(t *testing.T) {
	db := testutils.SetupTestDB(t)
	t.Setenv("DB_FORCE_MIGRATE", "")
	runs := 0
	migrate := func(*gorm.DB) error { runs++; return nil }

	require.NoError(t, postgresdb.EnsureSchema(db, "huella-de-prueba-1", migrate))
	assert.Equal(t, 1, runs, "una huella nueva migra")

	require.NoError(t, postgresdb.EnsureSchema(db, "huella-de-prueba-1", migrate))
	assert.Equal(t, 1, runs, "la misma huella no vuelve a migrar")

	require.NoError(t, postgresdb.EnsureSchema(db, "huella-de-prueba-2", migrate))
	assert.Equal(t, 2, runs, "si cambia, migra")

	t.Setenv("DB_FORCE_MIGRATE", "true")
	require.NoError(t, postgresdb.EnsureSchema(db, "huella-de-prueba-2", migrate))
	assert.Equal(t, 3, runs, "forzado migra igual")
}

func TestEnsureSchema_SiFallaNoGuardaLaHuella(t *testing.T) {
	db := testutils.SetupTestDB(t)
	t.Setenv("DB_FORCE_MIGRATE", "")
	broken := errors.New("migración rota")

	err := postgresdb.EnsureSchema(db, "huella-que-falla-1", func(*gorm.DB) error { return broken })
	require.ErrorIs(t, err, broken)

	runs := 0
	require.NoError(t, postgresdb.EnsureSchema(db, "huella-que-falla-1", func(*gorm.DB) error { runs++; return nil }))
	assert.Equal(t, 1, runs, "el próximo arranque lo tiene que reintentar")
}
