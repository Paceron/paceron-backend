package app

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"gorm.io/gorm"
)

func TestOpenDatabase_ReturnsErrorWhenEveryAttemptFails(t *testing.T) {
	cause := errors.New("tenant/user not found")
	calls := 0

	db, err := openDatabase(func() (*gorm.DB, error) {
		calls++
		return nil, cause
	}, 3, 0)

	assert.Nil(t, db)
	assert.ErrorIs(t, err, cause)
	assert.Equal(t, 3, calls)
}

func TestOpenDatabase_RecoversFromATransientFailure(t *testing.T) {
	want := &gorm.DB{}
	calls := 0

	db, err := openDatabase(func() (*gorm.DB, error) {
		calls++
		if calls == 1 {
			return nil, errors.New("connection refused")
		}
		return want, nil
	}, 3, 0)

	assert.NoError(t, err)
	assert.Same(t, want, db)
	assert.Equal(t, 2, calls)
}

func TestOpenDatabase_TreatsANilDatabaseAsAFailure(t *testing.T) {
	db, err := openDatabase(func() (*gorm.DB, error) { return nil, nil }, 1, 0)

	assert.Nil(t, db)
	assert.Error(t, err)
}
