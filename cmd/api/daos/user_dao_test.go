package daos

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
	gl "gorm.io/gorm/logger"

	"simple-arq-golang/cmd/api/domains/dbs"
	"simple-arq-golang/cmd/api/testutils"
)

// userSQLCaptureLogger recolecta el SQL explicado de una sesión DryRun.
type userSQLCaptureLogger struct {
	sql []string
}

func (l *userSQLCaptureLogger) LogMode(gl.LogLevel) gl.Interface { return l }
func (l *userSQLCaptureLogger) Info(context.Context, string, ...interface{}) {
}
func (l *userSQLCaptureLogger) Warn(context.Context, string, ...interface{}) {
}
func (l *userSQLCaptureLogger) Error(context.Context, string, ...interface{}) {
}
func (l *userSQLCaptureLogger) Trace(_ context.Context, _ time.Time, fc func() (string, int64), _ error) {
	sql, _ := fc()
	l.sql = append(l.sql, sql)
}

func TestNewUserDao(t *testing.T) {
	dao := NewUserDao(&gorm.DB{})
	assert.NotNil(t, dao)
}

func TestUserDao_ImplementsInterface(t *testing.T) {
	dao := NewUserDao(&gorm.DB{})
	var iface UserDaoInterface = dao
	_ = iface
}

func TestUserDao_NoPanic(t *testing.T) {
	assert.NotPanics(t, func() {
		_ = NewUserDao(&gorm.DB{})
	})
}

func TestUserDao_GetByID_Found(t *testing.T) {
	db := testutils.SetupTestDB(t)
	dao := NewUserDao(db)
	user := persistUser(db, "ud-getbyid@test.com", "11100001")

	found, err := dao.GetByID(nil, user.ID)

	require.NoError(t, err)
	require.NotNil(t, found)
	assert.Equal(t, "ud-getbyid@test.com", found.Email)
}

func TestUserDao_GetByID_NotFound(t *testing.T) {
	db := testutils.SetupTestDB(t)
	dao := NewUserDao(db)

	found, err := dao.GetByID(nil, 999999)

	require.NoError(t, err)
	assert.Nil(t, found)
}

func TestUserDao_FindByID_Found(t *testing.T) {
	db := testutils.SetupTestDB(t)
	dao := NewUserDao(db)
	user := persistUser(db, "ud-findid@test.com", "11100002")

	found, err := dao.FindByID(nil, user.ID)

	require.NoError(t, err)
	require.NotNil(t, found)
	assert.Equal(t, user.ID, found.ID)
}

func TestUserDao_FindByEmail_Found(t *testing.T) {
	db := testutils.SetupTestDB(t)
	dao := NewUserDao(db)
	persistUser(db, "ud-findemail@test.com", "11100003")

	found, err := dao.FindByEmail(nil, "ud-findemail@test.com")

	require.NoError(t, err)
	require.NotNil(t, found)
	assert.Equal(t, "11100003", found.DNI)
}

func TestUserDao_FindByEmail_NotFound(t *testing.T) {
	db := testutils.SetupTestDB(t)
	dao := NewUserDao(db)

	found, err := dao.FindByEmail(nil, "no-existe@test.com")

	require.NoError(t, err)
	assert.Nil(t, found)
}

func TestUserDao_Update_Success(t *testing.T) {
	db := testutils.SetupTestDB(t)
	dao := NewUserDao(db)
	user := persistUser(db, "ud-update@test.com", "11100004")

	user.Name = "Actualizado"
	err := dao.Update(nil, user)

	require.NoError(t, err)
	found, findErr := dao.FindByID(nil, user.ID)
	require.NoError(t, findErr)
	assert.Equal(t, "Actualizado", found.Name)
}

func TestUserDao_UpdateStatus_Success(t *testing.T) {
	db := testutils.SetupTestDB(t)
	dao := NewUserDao(db)
	user := persistUser(db, "ud-updatestatus@test.com", "11100005")

	err := dao.UpdateStatus(nil, user.ID, "inactive")

	require.NoError(t, err)
	found, findErr := dao.FindByID(nil, user.ID)
	require.NoError(t, findErr)
	assert.Equal(t, "inactive", found.Status)
}

func TestUserDao_SearchActive_MatchesNameSurnameEmail(t *testing.T) {
	db := testutils.SetupTestDB(t)
	dao := NewUserDao(db)
	match := persistUser(db, "search-target@test.com", "11100006")
	match.Name = "Buscable"
	require.NoError(t, dao.Update(nil, match))
	persistUser(db, "no-match@test.com", "11100007")

	results, err := dao.SearchActive(nil, "buscable", 5)

	require.NoError(t, err)
	require.Len(t, results, 1)
	assert.Equal(t, match.ID, results[0].ID)
}

func TestUserDao_SearchActive_ExcludesInactive(t *testing.T) {
	db := testutils.SetupTestDB(t)
	dao := NewUserDao(db)
	inactive := persistUser(db, "search-inactive@test.com", "11100008")
	inactive.Name = "Inactivobuscable"
	inactive.Status = "inactive"
	require.NoError(t, dao.Update(nil, inactive))

	results, err := dao.SearchActive(nil, "inactivobuscable", 5)

	require.NoError(t, err)
	assert.Empty(t, results)
}

func TestUserDao_SearchActive_RespectsLimit(t *testing.T) {
	db := testutils.SetupTestDB(t)
	dao := NewUserDao(db)
	for i := 0; i < 3; i++ {
		u := persistUser(db, "search-limit-"+string(rune('a'+i))+"@test.com", "1120000"+string(rune('0'+i)))
		u.Name = "Limitable"
		require.NoError(t, dao.Update(nil, u))
	}

	results, err := dao.SearchActive(nil, "limitable", 2)

	require.NoError(t, err)
	assert.Len(t, results, 2)
}

func TestUserDao_SearchActive_ProjectionSinPassword(t *testing.T) {
	db := testutils.SetupTestDB(t)
	capture := &userSQLCaptureLogger{}
	dry := db.Session(&gorm.Session{DryRun: true, Logger: capture})

	results, err := NewUserDao(dry).SearchActive(nil, "buscable", 5)

	require.NoError(t, err)
	assert.Empty(t, results)
	require.NotEmpty(t, capture.sql)
	sql := strings.Join(capture.sql, "\n")
	assert.NotContains(t, strings.ToLower(sql), "password")
	for _, column := range []string{"id", "name", "surname", "email", "photo_key", "photo_updated_at"} {
		assert.Contains(t, sql, column, "la proyección debe incluir %s", column)
	}
	assert.Contains(t, sql, "status")
	assert.Contains(t, sql, "ILIKE")
	assert.Contains(t, sql, "ORDER BY name ASC")
	assert.Contains(t, sql, "LIMIT")
}

func TestUserDao_FindByIDs_ReturnsMatchingOnly(t *testing.T) {
	db := testutils.SetupTestDB(t)
	dao := NewUserDao(db)
	user1 := persistUser(db, "batch1@test.com", "11100010")
	user2 := persistUser(db, "batch2@test.com", "11100011")
	persistUser(db, "batch3@test.com", "11100012")

	results, err := dao.FindByIDs(nil, []int64{user1.ID, user2.ID, 999999})

	require.NoError(t, err)
	require.Len(t, results, 2)
	ids := []int64{results[0].ID, results[1].ID}
	assert.Contains(t, ids, user1.ID)
	assert.Contains(t, ids, user2.ID)
}

func TestUserDao_FindByIDs_EmptyResult(t *testing.T) {
	db := testutils.SetupTestDB(t)
	dao := NewUserDao(db)

	results, err := dao.FindByIDs(nil, []int64{999999})

	require.NoError(t, err)
	assert.Empty(t, results)
}

func TestUserDao_UpdatePhoto_Success(t *testing.T) {
	db := testutils.SetupTestDB(t)
	dao := NewUserDao(db)
	user := persistUser(db, "ud-updatephoto@test.com", "11100013")
	updatedAt := time.Now().UTC().Truncate(time.Second)
	key := fmt.Sprintf("avatars/user-%d.jpg", user.ID)

	err := dao.UpdatePhoto(nil, user.ID, key, updatedAt)

	require.NoError(t, err)
	found, findErr := dao.FindByID(nil, user.ID)
	require.NoError(t, findErr)
	require.NotNil(t, found.PhotoKey)
	assert.Equal(t, key, *found.PhotoKey)
	require.NotNil(t, found.PhotoUpdatedAt)
	assert.WithinDuration(t, updatedAt, *found.PhotoUpdatedAt, time.Second)
}

func TestUserDao_ClearPhoto_Success(t *testing.T) {
	db := testutils.SetupTestDB(t)
	dao := NewUserDao(db)
	user := persistUser(db, "ud-clearphoto@test.com", "11100014")
	require.NoError(t, dao.UpdatePhoto(nil, user.ID, "avatars/user-x.jpg", time.Now()))

	err := dao.ClearPhoto(nil, user.ID)

	require.NoError(t, err)
	found, findErr := dao.FindByID(nil, user.ID)
	require.NoError(t, findErr)
	assert.Nil(t, found.PhotoKey)
	assert.Nil(t, found.PhotoUpdatedAt)
}

func TestUserDao_FindNamesByIDs(t *testing.T) {
	db := testutils.SetupTestDB(t)
	dao := NewUserDao(db)
	user1 := persistUser(db, "names1@test.com", "11100015")
	user2 := persistUser(db, "names2@test.com", "11100016")
	persistUser(db, "names3@test.com", "11100017")

	results, err := dao.FindNamesByIDs(nil, []int64{user1.ID, user2.ID, 999999})

	require.NoError(t, err)
	require.Len(t, results, 2)
	byID := map[int64]string{}
	for _, u := range results {
		byID[u.ID] = u.Email
	}
	assert.Equal(t, user1.Email, byID[user1.ID])
	assert.Equal(t, user2.Email, byID[user2.ID])
}

func TestUserDao_FindNamesByIDs_EmptyInput(t *testing.T) {
	db := testutils.SetupTestDB(t)
	dao := NewUserDao(db)

	results, err := dao.FindNamesByIDs(nil, nil)

	require.NoError(t, err)
	assert.Nil(t, results)
}

func TestUserDao_FindNamesByIDs_DBError(t *testing.T) {
	db := testutils.SetupTestDB(t)
	failing := testutils.FailingDB(t, db, nthFail("select", 1))

	_, err := NewUserDao(failing).FindNamesByIDs(nil, []int64{1})

	require.Error(t, err)
	assert.Contains(t, err.Error(), "error finding user names by ids")
}

func TestUserDao_FindCardsByIDs(t *testing.T) {
	db := testutils.SetupTestDB(t)
	dao := NewUserDao(db)
	user1 := persistUser(db, "cards1@test.com", "11100025")
	user2 := persistUser(db, "cards2@test.com", "11100026")
	persistUser(db, "cards3@test.com", "11100027")
	photoUpdatedAt := time.Date(2026, 10, 1, 12, 0, 0, 0, time.UTC)
	require.NoError(t, dao.UpdatePhoto(nil, user1.ID, "users/card-1.jpg", photoUpdatedAt))

	cards, err := dao.FindCardsByIDs(nil, []int64{user1.ID, user2.ID, 999999})

	require.NoError(t, err)
	require.Len(t, cards, 2)
	byID := make(map[int64]dbs.UserCard, len(cards))
	for _, card := range cards {
		byID[card.ID] = card
	}
	assert.Equal(t, user1.Name, byID[user1.ID].Name)
	require.NotNil(t, byID[user1.ID].PhotoKey)
	assert.Equal(t, "users/card-1.jpg", *byID[user1.ID].PhotoKey)
	require.NotNil(t, byID[user1.ID].PhotoUpdatedAt)
	assert.True(t, photoUpdatedAt.Equal(*byID[user1.ID].PhotoUpdatedAt))
	assert.Nil(t, byID[user2.ID].PhotoKey)
}

func TestUserDao_FindCardsByIDs_EmptyInput(t *testing.T) {
	db := testutils.SetupTestDB(t)

	cards, err := NewUserDao(db).FindCardsByIDs(nil, nil)

	require.NoError(t, err)
	assert.Nil(t, cards)
}

func TestUserDao_FindCardsByIDs_DBError(t *testing.T) {
	db := testutils.SetupTestDB(t)
	failing := testutils.FailingDB(t, db, nthFail("select", 1))

	_, err := NewUserDao(failing).FindCardsByIDs(nil, []int64{1})

	require.Error(t, err)
	assert.Contains(t, err.Error(), "error finding user cards by ids")
}

func TestUserDao_FindContactsByIDs(t *testing.T) {
	db := testutils.SetupTestDB(t)
	dao := NewUserDao(db)
	user1 := persistUser(db, "contacts1@test.com", "11100028")
	user2 := persistUser(db, "contacts2@test.com", "11100029")
	persistUser(db, "contacts3@test.com", "11100030")
	photoUpdatedAt := time.Date(2026, 10, 2, 9, 30, 0, 0, time.UTC)
	require.NoError(t, dao.UpdatePhoto(nil, user2.ID, "users/contact-2.jpg", photoUpdatedAt))

	contacts, err := dao.FindContactsByIDs(nil, []int64{user1.ID, user2.ID, 999999})

	require.NoError(t, err)
	require.Len(t, contacts, 2)
	byID := make(map[int64]dbs.UserContact, len(contacts))
	for _, contact := range contacts {
		byID[contact.ID] = contact
	}
	assert.Equal(t, user1.Email, byID[user1.ID].Email)
	assert.Nil(t, byID[user1.ID].PhotoKey)
	require.NotNil(t, byID[user2.ID].PhotoKey)
	assert.Equal(t, "users/contact-2.jpg", *byID[user2.ID].PhotoKey)
}

func TestUserDao_FindContactsByIDs_EmptyInput(t *testing.T) {
	db := testutils.SetupTestDB(t)

	contacts, err := NewUserDao(db).FindContactsByIDs(nil, nil)

	require.NoError(t, err)
	assert.Nil(t, contacts)
}

func TestUserDao_FindContactsByIDs_DBError(t *testing.T) {
	db := testutils.SetupTestDB(t)
	failing := testutils.FailingDB(t, db, nthFail("select", 1))

	_, err := NewUserDao(failing).FindContactsByIDs(nil, []int64{1})

	require.Error(t, err)
	assert.Contains(t, err.Error(), "error finding user contacts by ids")
}
