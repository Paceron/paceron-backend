package services

import (
	"encoding/json"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"simple-arq-golang/cmd/api/domains/dbs"
)

// TestUserService_Search_ParidadJSON fija el contrato de /users/search: la
// proyección cambió a UserContact (sin password), pero el JSON sigue teniendo
// exactamente user_id/name/surname/email/photo_url y [] cuando no hay filas.
func TestUserService_Search_ParidadJSON(t *testing.T) {
	dao := mockUserDao{
		mockSearchActive: func(ctx *gin.Context, query string, limit int) ([]dbs.UserContact, error) {
			return []dbs.UserContact{
				{ID: 1, Name: "Ana", Surname: "Gomez", Email: "ana@test.com"},
			}, nil
		},
	}
	svc := NewUserService(dao, nil, mockPushTokenDao{}, nil, &mockExpoPushClient{}, nil)

	response, err := svc.Search(nil, "ana")

	require.NoError(t, err)
	raw, err := json.Marshal(response)
	require.NoError(t, err)
	assert.JSONEq(t, `{"results":[{"user_id":1,"name":"Ana","surname":"Gomez","email":"ana@test.com","photo_url":null}]}`, string(raw))

	empty := mockUserDao{
		mockSearchActive: func(ctx *gin.Context, query string, limit int) ([]dbs.UserContact, error) {
			return []dbs.UserContact{}, nil
		},
	}
	response, err = NewUserService(empty, nil, mockPushTokenDao{}, nil, &mockExpoPushClient{}, nil).Search(nil, "ana")
	require.NoError(t, err)
	raw, err = json.Marshal(response)
	require.NoError(t, err)
	assert.JSONEq(t, `{"results":[]}`, string(raw), "sin resultados el arreglo no puede ser null")
}
