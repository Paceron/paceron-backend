package daos

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"simple-arq-golang/cmd/api/domains/dbs"
	"simple-arq-golang/cmd/api/testutils"
)

func TestAiParameterDao_FindByNameMissingDevuelveNil(t *testing.T) {
	db := testutils.SetupTestDB(t)
	p, err := NewAiParameterDao(db).FindByName(nil, "NO_EXISTE")
	require.NoError(t, err)
	assert.Nil(t, p)
}

func TestAiParameterDao_DiezFallosSeguidosDesactivan(t *testing.T) {
	db := testutils.SetupTestDB(t)
	dao := NewAiParameterDao(db)
	row := dbs.AiParameter{Name: "AI_TEST", Active: true, TextValOne: strPtr("http://x")}
	require.NoError(t, db.Create(&row).Error)

	for i := 1; i < DefaultAiMaxFailures; i++ {
		blocked, err := dao.RegisterFailure(nil, row.ID)
		require.NoError(t, err)
		assert.False(t, blocked, "fallo %d", i)
	}
	// Un éxito en el medio reinicia la cuenta.
	require.NoError(t, dao.ResetFailures(nil, row.ID))
	for i := 1; i < DefaultAiMaxFailures; i++ {
		blocked, _ := dao.RegisterFailure(nil, row.ID)
		assert.False(t, blocked)
	}
	blocked, err := dao.RegisterFailure(nil, row.ID)
	require.NoError(t, err)
	assert.True(t, blocked)

	found, err := dao.FindByName(nil, "AI_TEST")
	require.NoError(t, err)
	assert.False(t, found.Active)
	assert.Equal(t, DefaultAiMaxFailures, *found.NumericValOne)
}

func TestAiParameterDao_RespetaElTopeConfigurado(t *testing.T) {
	db := testutils.SetupTestDB(t)
	dao := NewAiParameterDao(db)
	tope := 2
	row := dbs.AiParameter{Name: "AI_TEST2", Active: true, NumericValTwo: &tope}
	require.NoError(t, db.Create(&row).Error)

	blocked, _ := dao.RegisterFailure(nil, row.ID)
	assert.False(t, blocked)
	blocked, _ = dao.RegisterFailure(nil, row.ID)
	assert.True(t, blocked)
}
