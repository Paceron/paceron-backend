package services

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"

	"simple-arq-golang/cmd/api/daos"
	"simple-arq-golang/cmd/api/domains/dbs"
	"simple-arq-golang/cmd/api/testutils"
)

// signalingGamificationDao avisa cuando el upsert terminó de persistir: el
// test espera esa señal antes de leer, sin tocar la misma tx en paralelo.
type signalingGamificationDao struct {
	daos.GamificationDAOInterface
	upserted chan int64
}

func (s *signalingGamificationDao) UpsertStreakState(ctx *gin.Context, userID int64, strict, flexible int) error {
	if err := s.GamificationDAOInterface.UpsertStreakState(ctx, userID, strict, flexible); err != nil {
		return err
	}
	s.upserted <- userID
	return nil
}

// TestStreakTrigger_AsyncPersistsAfterRequestCancel es la regresión del hook
// async: con el request ya cancelado, el trigger debe persistir igual el
// estado de racha (el contexto de la goroutine no hereda la cancelación).
func TestStreakTrigger_AsyncPersistsAfterRequestCancel(t *testing.T) {
	db := testutils.SetupTestDB(t)
	user := &dbs.User{
		Name: "Async", Surname: "Cancel", Email: "async-cancel@test.com",
		DNI: "6199", BirthDate: time.Date(1990, 1, 1, 0, 0, 0, 0, time.UTC), Password: "hashed",
	}
	require.NoError(t, db.Create(user).Error)

	gamificationDao := daos.NewGamificationDao(db)
	recording := &signalingGamificationDao{
		GamificationDAOInterface: gamificationDao,
		upserted:                 make(chan int64, 1),
	}
	trigger := NewStreakTriggerService(recording, NewStreakService(gamificationDao))

	gin.SetMode(gin.TestMode)
	ginCtx, _ := gin.CreateTestContext(httptest.NewRecorder())
	reqCtx, cancel := context.WithCancel(context.Background())
	ginCtx.Request = httptest.NewRequest(http.MethodPatch, "/api/v1/session-instances/1/runner", nil).WithContext(reqCtx)
	cancel()

	trigger.OnRunnerSessionCompletion(ginCtx, user.ID)

	select {
	case got := <-recording.upserted:
		require.Equal(t, user.ID, got)
	case <-time.After(3 * time.Second):
		t.Fatal("el hook async no persistió el estado tras cancelar el request")
	}

	var state dbs.GamificationStreakState
	require.NoError(t, db.Where("user_id = ?", user.ID).First(&state).Error)
}
