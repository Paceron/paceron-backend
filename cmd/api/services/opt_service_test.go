package services

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"simple-arq-golang/cmd/api/domains/dbs"
	"simple-arq-golang/cmd/api/infrastructure/mailer"
)

// mockStorageClient es el doble de prueba compartido por todos los tests de
// services que dependen de storageclient.StorageClientInterface (foto de
// usuario, ícono de equipo). Sin mockUpload/mockDelete seteados, ambos son
// no-op exitosos.
type mockStorageClient struct {
	lastUploadKey         string
	lastUploadContent     []byte
	lastUploadContentType string
	lastDeleteKey         string

	mockUpload func(ctx context.Context, key string, content []byte, contentType string) error
	mockDelete func(ctx context.Context, key string) error
}

func (m *mockStorageClient) Upload(ctx context.Context, key string, content []byte, contentType string) error {
	m.lastUploadKey = key
	m.lastUploadContent = content
	m.lastUploadContentType = contentType
	if m.mockUpload != nil {
		return m.mockUpload(ctx, key, content, contentType)
	}
	return nil
}

func (m *mockStorageClient) Delete(ctx context.Context, key string) error {
	m.lastDeleteKey = key
	if m.mockDelete != nil {
		return m.mockDelete(ctx, key)
	}
	return nil
}

// mockExpoPushClient es el doble de prueba compartido por todos los tests de
// services que dependen de expopushclient.ExpoPushClientInterface. Sin mockSend
// seteado, Send es un no-op exitoso — seguro de usar como &mockExpoPushClient{}.
type mockExpoPushClient struct {
	sendCallCount int
	lastToken     string
	lastTokens    []string
	lastTitle     string
	lastBody      string
	lastData      map[string]string

	mockSend      func(ctx context.Context, token, title, body string, data map[string]string) error
	mockSendBatch func(ctx context.Context, tokens []string, title, body string, data map[string]string) error
}

func (m *mockExpoPushClient) Send(ctx context.Context, token, title, body string, data map[string]string) error {
	m.sendCallCount++
	m.lastToken = token
	m.lastTitle = title
	m.lastBody = body
	m.lastData = data

	if m.mockSend != nil {
		return m.mockSend(ctx, token, title, body, data)
	}
	return nil
}

func (m *mockExpoPushClient) SendBatch(ctx context.Context, tokens []string, title, body string, data map[string]string) error {
	// Sin mockSendBatch explícito, cae al per-token mockSend para que los tests
	// que inyectaban fallo por Send sigan ejercitando el mismo path de prod.
	if m.mockSendBatch == nil && m.mockSend != nil {
		for _, token := range tokens {
			_ = m.Send(ctx, token, title, body, data)
		}
		return nil
	}

	m.sendCallCount++
	m.lastTokens = tokens
	if len(tokens) > 0 {
		m.lastToken = tokens[0]
	}
	m.lastTitle = title
	m.lastBody = body
	m.lastData = data

	if m.mockSendBatch != nil {
		return m.mockSendBatch(ctx, tokens, title, body, data)
	}
	return nil
}

// mockMailer es el doble de prueba compartido por todos los tests de services
// que dependen de mailer.MailerInterface. Registra la última invocación para
// poder assertar sin tener que definir un closure en cada test.
type mockMailer struct {
	sendEmailCalled bool
	lastTo          string
	lastEmailType   mailer.EmailType
	lastData        mailer.EmailData

	mockSend      func(ctx context.Context, to, subject, htmlBody string) error
	mockSendEmail func(ctx context.Context, to string, emailType mailer.EmailType, data mailer.EmailData) error
}

func (m *mockMailer) Send(ctx context.Context, to, subject, htmlBody string) error {
	if m.mockSend != nil {
		return m.mockSend(ctx, to, subject, htmlBody)
	}
	return nil
}

func (m *mockMailer) SendEmail(ctx context.Context, to string, emailType mailer.EmailType, data mailer.EmailData) error {
	m.sendEmailCalled = true
	m.lastTo = to
	m.lastEmailType = emailType
	m.lastData = data

	if m.mockSendEmail != nil {
		return m.mockSendEmail(ctx, to, emailType, data)
	}
	return nil
}

type mockUserDao struct {
	mockGetByID      func(ctx *gin.Context, userID int64) (*dbs.User, error)
	mockFindByID     func(ctx *gin.Context, userID int64) (*dbs.User, error)
	mockFindByEmail  func(ctx *gin.Context, email string) (*dbs.User, error)
	mockUpdate       func(ctx *gin.Context, user *dbs.User) error
	mockUpdateStatus func(ctx *gin.Context, userID int64, status string) error
	mockSearchActive func(ctx *gin.Context, query string, limit int) ([]dbs.UserContact, error)
	mockFindByIDs    func(ctx *gin.Context, userIDs []int64) ([]*dbs.User, error)
	mockUpdatePhoto  func(ctx *gin.Context, userID int64, key string, updatedAt time.Time) error
	mockClearPhoto   func(ctx *gin.Context, userID int64) error
}

func (m mockUserDao) GetByID(ctx *gin.Context, userID int64) (*dbs.User, error) {
	return m.mockGetByID(ctx, userID)
}

func (m mockUserDao) FindByID(ctx *gin.Context, userID int64) (*dbs.User, error) {
	return m.mockFindByID(ctx, userID)
}

func (m mockUserDao) FindByEmail(ctx *gin.Context, email string) (*dbs.User, error) {
	return m.mockFindByEmail(ctx, email)
}

func (m mockUserDao) Update(ctx *gin.Context, user *dbs.User) error {
	return m.mockUpdate(ctx, user)
}

func (m mockUserDao) UpdateStatus(ctx *gin.Context, userID int64, status string) error {
	return m.mockUpdateStatus(ctx, userID, status)
}

func (m mockUserDao) SearchActive(ctx *gin.Context, query string, limit int) ([]dbs.UserContact, error) {
	return m.mockSearchActive(ctx, query, limit)
}

func (m mockUserDao) FindByIDs(ctx *gin.Context, userIDs []int64) ([]*dbs.User, error) {
	return m.mockFindByIDs(ctx, userIDs)
}

func (m mockUserDao) FindNamesByIDs(ctx *gin.Context, userIDs []int64) ([]dbs.UserName, error) {
	if m.mockFindByIDs == nil {
		return nil, nil
	}
	users, err := m.mockFindByIDs(ctx, userIDs)
	if err != nil {
		return nil, err
	}
	out := make([]dbs.UserName, 0, len(users))
	for _, u := range users {
		out = append(out, dbs.UserName{ID: u.ID, Name: u.Name, Surname: u.Surname, Email: u.Email})
	}
	return out, nil
}

func (m mockUserDao) FindCardsByIDs(ctx *gin.Context, userIDs []int64) ([]dbs.UserCard, error) {
	if m.mockFindByIDs == nil {
		return nil, nil
	}
	users, err := m.mockFindByIDs(ctx, userIDs)
	if err != nil {
		return nil, err
	}
	out := make([]dbs.UserCard, 0, len(users))
	for _, u := range users {
		out = append(out, dbs.UserCard{ID: u.ID, Name: u.Name, Surname: u.Surname, PhotoKey: u.PhotoKey, PhotoUpdatedAt: u.PhotoUpdatedAt})
	}
	return out, nil
}

func (m mockUserDao) FindContactsByIDs(ctx *gin.Context, userIDs []int64) ([]dbs.UserContact, error) {
	if m.mockFindByIDs == nil {
		return nil, nil
	}
	users, err := m.mockFindByIDs(ctx, userIDs)
	if err != nil {
		return nil, err
	}
	out := make([]dbs.UserContact, 0, len(users))
	for _, u := range users {
		out = append(out, dbs.UserContact{
			ID: u.ID, Name: u.Name, Surname: u.Surname, Email: u.Email,
			PhotoKey: u.PhotoKey, PhotoUpdatedAt: u.PhotoUpdatedAt,
		})
	}
	return out, nil
}

func (m mockUserDao) UpdatePhoto(ctx *gin.Context, userID int64, key string, updatedAt time.Time) error {
	if m.mockUpdatePhoto != nil {
		return m.mockUpdatePhoto(ctx, userID, key, updatedAt)
	}
	return nil
}

func (m mockUserDao) ClearPhoto(ctx *gin.Context, userID int64) error {
	if m.mockClearPhoto != nil {
		return m.mockClearPhoto(ctx, userID)
	}
	return nil
}

func TestGetUser_Success(t *testing.T) {
	expectedUser := &dbs.User{ID: 1, Name: "test"}

	mockDao := mockUserDao{
		mockGetByID: func(ctx *gin.Context, userID int64) (*dbs.User, error) {
			return expectedUser, nil
		},
	}

	service := NewUserService(mockDao, nil, mockPushTokenDao{}, nil, &mockExpoPushClient{}, nil)
	result, err := service.GetUser(nil, 1)

	assert.NoError(t, err)
	assert.Equal(t, int64(1), result.ID)
	assert.Equal(t, "test", result.Name)
}

func TestGetUser_NotFound(t *testing.T) {
	mockDao := mockUserDao{
		mockGetByID: func(ctx *gin.Context, userID int64) (*dbs.User, error) {
			return nil, nil
		},
	}

	service := NewUserService(mockDao, nil, mockPushTokenDao{}, nil, &mockExpoPushClient{}, nil)
	_, err := service.GetUser(nil, 999)

	assert.Error(t, err)
	assert.Contains(t, err.Error(), "not found")
}

func TestGetUser_DaoError(t *testing.T) {
	mockDao := mockUserDao{
		mockGetByID: func(ctx *gin.Context, userID int64) (*dbs.User, error) {
			return nil, errors.New("dao error")
		},
	}

	service := NewUserService(mockDao, nil, mockPushTokenDao{}, nil, &mockExpoPushClient{}, nil)
	_, err := service.GetUser(nil, 1)

	assert.Error(t, err)
}

func TestUserService_Search_Success(t *testing.T) {
	mockDao := mockUserDao{
		mockSearchActive: func(ctx *gin.Context, query string, limit int) ([]dbs.UserContact, error) {
			assert.Equal(t, "ana", query)
			assert.Equal(t, searchResultsLimit, limit)
			return []dbs.UserContact{
				{ID: 1, Name: "Ana", Surname: "Gomez", Email: "ana@test.com"},
			}, nil
		},
	}

	service := NewUserService(mockDao, nil, mockPushTokenDao{}, nil, &mockExpoPushClient{}, nil)
	result, err := service.Search(nil, "ana")

	assert.NoError(t, err)
	assert.Len(t, result.Results, 1)
	assert.Equal(t, int64(1), result.Results[0].UserID)
	assert.Equal(t, "Ana", result.Results[0].Name)
	assert.Equal(t, "Gomez", result.Results[0].Surname)
	assert.Equal(t, "ana@test.com", result.Results[0].Email)
}

func TestUserService_Search_TrimsQuery(t *testing.T) {
	mockDao := mockUserDao{
		mockSearchActive: func(ctx *gin.Context, query string, limit int) ([]dbs.UserContact, error) {
			assert.Equal(t, "ana", query)
			return []dbs.UserContact{}, nil
		},
	}

	service := NewUserService(mockDao, nil, mockPushTokenDao{}, nil, &mockExpoPushClient{}, nil)
	_, err := service.Search(nil, "  ana  ")

	assert.NoError(t, err)
}

func TestUserService_Search_QueryTooShort(t *testing.T) {
	service := NewUserService(mockUserDao{}, nil, mockPushTokenDao{}, nil, &mockExpoPushClient{}, nil)
	_, err := service.Search(nil, "an")

	assert.Error(t, err)
	assert.Contains(t, err.Error(), "al menos")
}

func TestUserService_Search_BlankQuery(t *testing.T) {
	service := NewUserService(mockUserDao{}, nil, mockPushTokenDao{}, nil, &mockExpoPushClient{}, nil)
	_, err := service.Search(nil, "   ")

	assert.Error(t, err)
}

func TestUserService_Search_DaoError(t *testing.T) {
	mockDao := mockUserDao{
		mockSearchActive: func(ctx *gin.Context, query string, limit int) ([]dbs.UserContact, error) {
			return nil, errors.New("dao error")
		},
	}

	service := NewUserService(mockDao, nil, mockPushTokenDao{}, nil, &mockExpoPushClient{}, nil)
	_, err := service.Search(nil, "ana")

	assert.Error(t, err)
	assert.Contains(t, err.Error(), "error al buscar usuarios")
}

func TestUserService_Search_PhotoURL(t *testing.T) {
	photoUpdatedAt := time.Date(2026, time.October, 1, 12, 0, 0, 0, time.UTC)
	photoKey := "avatars/user-1.jpg"
	mockDao := mockUserDao{
		mockSearchActive: func(ctx *gin.Context, query string, limit int) ([]dbs.UserContact, error) {
			return []dbs.UserContact{
				{ID: 1, Name: "Ana", Surname: "Gomez", Email: "ana@test.com", PhotoKey: &photoKey, PhotoUpdatedAt: &photoUpdatedAt},
				{ID: 2, Name: "Bob", Surname: "Perez", Email: "bob@test.com"},
			}, nil
		},
	}

	service := NewUserService(mockDao, nil, mockPushTokenDao{}, nil, &mockExpoPushClient{}, nil)
	result, err := service.Search(nil, "ana")

	assert.NoError(t, err)
	assert.Len(t, result.Results, 2)
	require.NotNil(t, result.Results[0].PhotoURL)
	assert.Contains(t, *result.Results[0].PhotoURL, photoKey)
	assert.Contains(t, *result.Results[0].PhotoURL, fmt.Sprintf("?v=%d", photoUpdatedAt.Unix()))
	assert.Nil(t, result.Results[1].PhotoURL)
}

func TestUserService_BatchLookup_Success(t *testing.T) {
	mockDao := mockUserDao{
		mockFindByIDs: func(ctx *gin.Context, userIDs []int64) ([]*dbs.User, error) {
			assert.Equal(t, []int64{1, 2}, userIDs)
			return []*dbs.User{
				{ID: 1, Name: "Ana", Surname: "Gomez", Email: "ana@test.com"},
				{ID: 2, Name: "Bob", Surname: "Perez", Email: "bob@test.com"},
			}, nil
		},
	}

	service := NewUserService(mockDao, nil, mockPushTokenDao{}, nil, &mockExpoPushClient{}, nil)
	result, err := service.BatchLookup(nil, []int64{1, 2})

	assert.NoError(t, err)
	assert.Len(t, result.Results, 2)
	assert.Equal(t, int64(1), result.Results[0].UserID)
	assert.Equal(t, "Ana", result.Results[0].Name)
}

func TestUserService_BatchLookup_EmptyIDs(t *testing.T) {
	service := NewUserService(mockUserDao{}, nil, mockPushTokenDao{}, nil, &mockExpoPushClient{}, nil)
	_, err := service.BatchLookup(nil, []int64{})

	assert.Error(t, err)
	assert.Contains(t, err.Error(), "se requiere al menos un id")
}

func TestUserService_BatchLookup_TooManyIDs(t *testing.T) {
	ids := make([]int64, batchLookupMaxIDs+1)
	for i := range ids {
		ids[i] = int64(i + 1)
	}

	service := NewUserService(mockUserDao{}, nil, mockPushTokenDao{}, nil, &mockExpoPushClient{}, nil)
	_, err := service.BatchLookup(nil, ids)

	assert.Error(t, err)
	assert.Contains(t, err.Error(), "no se pueden consultar más de")
}

func TestUserService_BatchLookup_DaoError(t *testing.T) {
	mockDao := mockUserDao{
		mockFindByIDs: func(ctx *gin.Context, userIDs []int64) ([]*dbs.User, error) {
			return nil, errors.New("dao error")
		},
	}

	service := NewUserService(mockDao, nil, mockPushTokenDao{}, nil, &mockExpoPushClient{}, nil)
	_, err := service.BatchLookup(nil, []int64{1})

	assert.Error(t, err)
	assert.Contains(t, err.Error(), "error al consultar usuarios")
}

func TestUserService_BatchLookup_PhotoURL(t *testing.T) {
	photoUpdatedAt := time.Date(2026, time.October, 1, 12, 0, 0, 0, time.UTC)
	photoKey := "avatars/user-2.webp"
	mockDao := mockUserDao{
		mockFindByIDs: func(ctx *gin.Context, userIDs []int64) ([]*dbs.User, error) {
			return []*dbs.User{
				{ID: 1, Name: "Ana", Surname: "Gomez", Email: "ana@test.com"},
				{ID: 2, Name: "Bob", Surname: "Perez", Email: "bob@test.com", PhotoKey: &photoKey, PhotoUpdatedAt: &photoUpdatedAt},
			}, nil
		},
	}

	service := NewUserService(mockDao, nil, mockPushTokenDao{}, nil, &mockExpoPushClient{}, nil)
	result, err := service.BatchLookup(nil, []int64{1, 2})

	assert.NoError(t, err)
	assert.Len(t, result.Results, 2)
	assert.Nil(t, result.Results[0].PhotoURL)
	require.NotNil(t, result.Results[1].PhotoURL)
	assert.Contains(t, *result.Results[1].PhotoURL, photoKey)
	assert.Contains(t, *result.Results[1].PhotoURL, fmt.Sprintf("?v=%d", photoUpdatedAt.Unix()))
}
