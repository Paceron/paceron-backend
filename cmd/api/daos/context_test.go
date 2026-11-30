package daos

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"simple-arq-golang/cmd/api/config"
	"simple-arq-golang/cmd/api/domains/dbs"
	postgresdb "simple-arq-golang/cmd/api/infrastructure/postgresdb"
	"simple-arq-golang/cmd/api/testutils"
)

// TestContextDB_NilContext cubre la regresión de scripts/tests: sin ctx (o sin
// Request) el helper devuelve el DB original y los DAOs siguen respondiendo.
func TestContextDB_NilContext(t *testing.T) {
	db := testutils.SetupTestDB(t)
	user := &dbs.User{
		Name: "Nil", Surname: "Context", Email: "nil-context@test.com",
		DNI: "6198", BirthDate: time.Date(1990, 1, 1, 0, 0, 0, 0, time.UTC), Password: "hashed",
	}
	require.NoError(t, db.Create(user).Error)

	assert.Same(t, db, contextDB(nil, db))

	dao := NewUserDao(db)
	got, err := dao.FindByID(nil, user.ID)
	require.NoError(t, err)
	require.NotNil(t, got)
	assert.Equal(t, user.ID, got.ID)

	ctxWithoutRequest, _ := gin.CreateTestContext(httptest.NewRecorder())
	ctxWithoutRequest.Request = nil
	got, err = dao.FindByID(ctxWithoutRequest, user.ID)
	require.NoError(t, err)
	require.NotNil(t, got)
}

// TestUserDao_CanceledContext comprueba que el DAO propaga el contexto de la
// request: una query con el contexto ya cancelado no llega a ejecutarse.
func TestUserDao_CanceledContext(t *testing.T) {
	db := testutils.SetupTestDB(t)
	dao := NewUserDao(db)

	ginCtx, _ := gin.CreateTestContext(httptest.NewRecorder())
	reqCtx, cancel := context.WithCancel(context.Background())
	ginCtx.Request = httptest.NewRequest(http.MethodGet, "/api/v1/users/me", nil).WithContext(reqCtx)
	cancel()

	_, err := dao.FindByID(ginCtx, 1)
	require.Error(t, err)
	require.ErrorIs(t, err, context.Canceled)
}

// TestContextDB_BlockedQueryCanceled cancela una consulta realmente en vuelo
// (pg_sleep) y verifica que la conexión se libere con context.Canceled.
//
// La cancelación espera a que la query aparezca activa en pg_stat_activity en
// lugar de un Sleep fijo: en una máquina lenta el cancel podía llegar antes de
// que el servidor arrancara la query (o después de que terminara).
func TestContextDB_BlockedQueryCanceled(t *testing.T) {
	db := testutils.SetupTestDB(t)
	observer := openObserverDB(t)

	ginCtx, _ := gin.CreateTestContext(httptest.NewRecorder())
	reqCtx, cancel := context.WithCancel(context.Background())
	ginCtx.Request = httptest.NewRequest(http.MethodGet, "/api/v1/users/me", nil).WithContext(reqCtx)

	done := make(chan error, 1)
	go func() {
		done <- contextDB(ginCtx, db).Raw("SELECT pg_sleep(5)").Scan(&struct{}{}).Error
	}()

	waitForActiveSleep(t, observer)
	cancel()

	select {
	case err := <-done:
		require.Error(t, err)
		require.ErrorIs(t, err, context.Canceled)
	case <-time.After(5 * time.Second):
		t.Fatal("la query bloqueada no se canceló")
	}
}

// openObserverDB abre una conexión independiente de la transacción de
// SetupTestDB: la query bloqueada ocupa su conexión, así que la observación de
// pg_stat_activity necesita otra sesión.
func openObserverDB(t *testing.T) *gorm.DB {
	t.Helper()
	cfg := config.DB{
		Host:     os.Getenv("TEST_DB_HOST"),
		Port:     envOrDefault("TEST_DB_PORT", "5432"),
		Username: envOrDefault("TEST_DB_USER", "postgres"),
		Password: envOrDefault("TEST_DB_PASSWORD", "postgres"),
		Name:     envOrDefault("TEST_DB_NAME", "paceron_test"),
	}
	observer, err := gorm.Open(postgres.Open(postgresdb.ConnString(cfg)), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
	})
	require.NoError(t, err)
	sqlDB, err := observer.DB()
	require.NoError(t, err)
	t.Cleanup(func() { sqlDB.Close() })
	return observer
}

// waitForActiveSleep espera (con timeout) a que la sesión bloqueada esté
// ejecutando pg_sleep en el servidor antes de cancelar.
func waitForActiveSleep(t *testing.T, observer *gorm.DB) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for {
		var active int64
		err := observer.Raw(`SELECT COUNT(*) FROM pg_stat_activity
			WHERE datname = current_database() AND state = 'active' AND query LIKE 'SELECT pg_sleep%'`).
			Scan(&active).Error
		require.NoError(t, err)
		if active > 0 {
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("la query pg_sleep no apareció activa en pg_stat_activity")
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func envOrDefault(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}
