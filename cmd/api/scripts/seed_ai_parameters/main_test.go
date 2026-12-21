package main

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"simple-arq-golang/cmd/api/testutils"
)

func TestUpsertSinTokenQuedaApagadoYConTokenSeActiva(t *testing.T) {
	db := testutils.SetupTestDB(t)

	row, err := upsert(db, "http://127.0.0.1:8100", "")
	require.NoError(t, err)
	assert.False(t, row.Active)
	assert.Equal(t, "(vacío)", mask(row.TextValTwo))

	row, err = upsert(db, "http://pod:8100", "secreto")
	require.NoError(t, err)
	assert.True(t, row.Active)
	assert.Equal(t, "http://pod:8100", deref(row.TextValOne))
	assert.Equal(t, "(7 caracteres)", mask(row.TextValTwo))
	assert.Equal(t, 10, *row.NumericValTwo)

	// Cambiar solo la URL mantiene el token.
	row, err = upsert(db, "http://otra:8100", "")
	require.NoError(t, err)
	assert.True(t, row.Active)
}

func TestUpsertSinURLFalla(t *testing.T) {
	_, err := upsert(nil, "", "x")
	assert.Error(t, err)
}

func TestHelpers(t *testing.T) {
	assert.Equal(t, "", deref(nil))
	assert.Equal(t, "(vacío)", mask(nil))
}
