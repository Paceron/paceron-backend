package services

import (
	"fmt"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"simple-arq-golang/cmd/api/daos"
	"simple-arq-golang/cmd/api/domains/dbs"
)

// El leaderboard pagina/ordena antes de resolver nombres: con una página de 2,
// el batch de usuarios recibe solo esos dos IDs.
func TestDashboardService_LeaderboardSoloResuelveNombresDeLaPagina(t *testing.T) {
	service, dao, _ := dashboardFixture(t)
	date := time.Date(2026, 9, 15, 0, 0, 0, 0, time.UTC)
	rows := make([]daos.DashboardSeriesRow, 0, 6)
	users := make([]*dbs.User, 0, 6)
	for i := int64(1); i <= 6; i++ {
		rows = append(rows, dashboardSeriesRow(i, 300000-i*1000, 1000, date))
		users = append(users, &dbs.User{ID: i, Name: fmt.Sprintf("User%d", i), Surname: "Test"})
	}
	dao.findSeriesFn = func(_ *gin.Context, _ daos.DashboardScopeFilter) ([]daos.DashboardSeriesRow, error) {
		return rows, nil
	}
	userDao := &mockDashboardUserDao{users: users}
	service.userDao = userDao

	query := dashboardQuery()
	query.Page, query.PageSize = "2", "2"
	response, err := service.Leaderboard(nil, dashboardOwnerID, query)

	require.NoError(t, err)
	require.Len(t, response.Items, 2)
	assert.Equal(t, int64(4), response.Items[0].AthleteUserID)
	assert.Equal(t, int64(3), response.Items[1].AthleteUserID)
	assert.Equal(t, "User4", response.Items[0].Name)
	assert.Equal(t, "User3", response.Items[1].Name)
	assert.Equal(t, 6, response.Total, "el total sigue siendo el scope completo")
	assert.Equal(t, 3, response.Items[0].Position, "position global de la página")
	assert.Equal(t, 1, userDao.findNamesByIDsCalls, "un solo batch por request")
	assert.ElementsMatch(t, []int64{4, 3}, userDao.lastNameIDs, "solo los IDs de la página")
}
