package services

import (
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"simple-arq-golang/cmd/api/daos"
)

// El volumen suma también la entrada en calor; las marcas, solo los tipos que se miden.
func TestDashboardService_RunnerProgressSumaTodosLosTipos(t *testing.T) {
	service, dao, _ := dashboardFixtureAs(t, 77, false)
	ms, warmup, main := int64(600_000), 1000.0, 2000.0
	dao.findRunnerFn = func(_ *gin.Context, id int64, _, _ time.Time) ([]daos.DashboardSeriesRow, error) {
		assert.Equal(t, int64(77), id)
		return []daos.DashboardSeriesRow{
			{Kind: "liviano", ExerciseName: "Trote", SessionInstanceID: 1, SessionDate: time.Now(), DurationMs: &ms, DistanceMeters: &warmup},
			{Kind: "ritmo_continuo", ExerciseName: "Rodaje", SessionInstanceID: 1, SessionDate: time.Now(), DurationMs: &ms, DistanceMeters: &main},
		}, nil
	}

	got, err := service.RunnerProgress(nil, 77)

	require.NoError(t, err)
	assert.Equal(t, 3000.0, got.Totals.DistanceM)
	require.Len(t, got.Records, 1)
	assert.Equal(t, "Rodaje", got.Records[0].Name)
}
