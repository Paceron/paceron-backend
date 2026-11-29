package postgresdb

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"simple-arq-golang/cmd/api/config"
)

func TestConnString_IncluyeTodosLosCampos(t *testing.T) {
	dsn := ConnString(config.DB{
		Host: "db.local", Port: "5433", Username: "user", Password: "pass", Name: "paceron",
	})

	assert.Contains(t, dsn, "host=db.local")
	assert.Contains(t, dsn, "port=5433")
	assert.Contains(t, dsn, "user=user")
	assert.Contains(t, dsn, "password=pass")
	assert.Contains(t, dsn, "dbname=paceron")
	assert.Contains(t, dsn, "sslmode=disable")
	assert.Contains(t, dsn, "TimeZone=UTC")
}

func TestConfigDB_ErrorDeConexionDevuelveError(t *testing.T) {
	_, err := ConfigDB(config.DB{
		Host: "127.0.0.1", Port: "1", Username: "postgres", Password: "postgres",
		Name: "paceron_test", ConnMaxLifetime: time.Second,
	})

	require.Error(t, err)
}

func TestEffectivePoolSettings_Defaults(t *testing.T) {
	maxIdle, maxOpen, lifetime := effectivePoolSettings(config.DB{})

	assert.Equal(t, defaultDBPoolSize, maxIdle)
	assert.Equal(t, defaultDBPoolSize, maxOpen)
	assert.Equal(t, defaultDBConnMaxLifetime, lifetime)
}

func TestEffectivePoolSettings_PreservesConfiguredValues(t *testing.T) {
	maxIdle, maxOpen, lifetime := effectivePoolSettings(config.DB{
		MaxIdleConnections: 3,
		MaxOpenConnections: 12,
		ConnMaxLifetime:    45 * time.Minute,
	})

	assert.Equal(t, 3, maxIdle)
	assert.Equal(t, 12, maxOpen)
	assert.Equal(t, 45*time.Minute, lifetime)
}
