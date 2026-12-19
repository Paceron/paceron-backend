package daos

import (
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"simple-arq-golang/cmd/api/domains/dbs"
	"simple-arq-golang/cmd/api/testutils"
)

func TestNewAdminUserDao(t *testing.T) {
	dao := NewAdminUserDao(&gorm.DB{})
	assert.NotNil(t, dao)
}

func TestAdminUserDao_ImplementsInterface(t *testing.T) {
	dao := NewAdminUserDao(&gorm.DB{})
	var iface AdminUserDaoInterface = dao
	_ = iface
}

func seedAdminUserDaoFixtures(t *testing.T, db *gorm.DB) (corredor, admin, blocked dbs.User) {
	t.Helper()

	unique := time.Now().UnixNano()
	corredor = dbs.User{
		Name: "Ana", Surname: "Lista", Email: fmt.Sprintf("ana-%d@admin-user-dao-test.com", unique),
		DNI: fmt.Sprintf("D%d1", unique), BirthDate: time.Now(), Password: "x", Status: "active",
	}
	admin = dbs.User{
		Name: "Beto", Surname: "Moderador", Email: fmt.Sprintf("beto-%d@admin-user-dao-test.com", unique),
		DNI: fmt.Sprintf("D%d2", unique), BirthDate: time.Now(), Password: "x", Status: "active",
	}
	blocked = dbs.User{
		Name: "Caro", Surname: "Bloqueada", Email: fmt.Sprintf("caro-%d@admin-user-dao-test.com", unique),
		DNI: fmt.Sprintf("D%d3", unique), BirthDate: time.Now(), Password: "x", Status: "blocked",
	}
	require.NoError(t, db.Create(&corredor).Error)
	require.NoError(t, db.Create(&admin).Error)
	require.NoError(t, db.Create(&blocked).Error)

	role := dbs.Role{Name: fmt.Sprintf("admin-user-dao-test-role-%d", unique)}
	require.NoError(t, db.Create(&role).Error)
	require.NoError(t, db.Create(&dbs.UserRole{UserID: admin.ID, RoleID: role.ID, TierID: 1, AssignmentDate: time.Now(), Status: "active"}).Error)

	return corredor, admin, blocked
}

func TestAdminUserDao_List_FiltersByStatus(t *testing.T) {
	db := testutils.SetupTestDB(t)
	dao := NewAdminUserDao(db)
	_, _, blocked := seedAdminUserDaoFixtures(t, db)

	rows, total, err := dao.List(nil, AdminUserFilter{Status: "blocked", Query: blocked.Email}, 10, 0)

	require.NoError(t, err)
	require.Len(t, rows, 1)
	assert.Equal(t, int64(1), total)
	assert.Equal(t, blocked.ID, rows[0].ID)
	assert.Equal(t, "blocked", rows[0].Status)
}

func TestAdminUserDao_List_FiltersByFreeText(t *testing.T) {
	db := testutils.SetupTestDB(t)
	dao := NewAdminUserDao(db)
	corredor, _, _ := seedAdminUserDaoFixtures(t, db)

	rows, _, err := dao.List(nil, AdminUserFilter{Query: corredor.Email}, 10, 0)

	require.NoError(t, err)
	require.Len(t, rows, 1)
	assert.Equal(t, corredor.ID, rows[0].ID)
}

func TestAdminUserDao_List_FiltersByRoleAndResolvesRoleNames(t *testing.T) {
	db := testutils.SetupTestDB(t)
	dao := NewAdminUserDao(db)
	_, admin, _ := seedAdminUserDaoFixtures(t, db)

	// El filtro por rol usa el NOMBRE de rol real sembrado en el fixture
	// (único por corrida, ver seedAdminUserDaoFixtures) -- se resuelve desde
	// el propio resultado en vez de hardcodear un nombre.
	roleRows, err := findRoleNamesForTest(db, admin.ID)
	require.NoError(t, err)
	require.Len(t, roleRows, 1)
	roleName := roleRows[0]

	rows, _, err := dao.List(nil, AdminUserFilter{RoleName: roleName}, 10, 0)

	require.NoError(t, err)
	require.Len(t, rows, 1)
	assert.Equal(t, admin.ID, rows[0].ID)
	assert.Contains(t, rows[0].Roles, roleName)
}

func findRoleNamesForTest(db *gorm.DB, userID int64) ([]string, error) {
	var names []string
	err := db.Table("user_roles ur").
		Select("r.name").
		Joins("JOIN roles r ON r.id = ur.role_id").
		Where("ur.user_id = ? AND ur.deleted_at IS NULL AND ur.status = ?", userID, "active").
		Scan(&names).Error
	return names, err
}
