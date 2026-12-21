package daos

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"simple-arq-golang/cmd/api/domains/dbs"
	"simple-arq-golang/cmd/api/testutils"
)

func TestAiConversationDao_CicloCompleto(t *testing.T) {
	db := testutils.SetupTestDB(t)
	dao := NewAiConversationDao(db)

	vacia := dbs.AiConversation{UserID: 900001, SessionID: "s-vacia", Harness: "rag"}
	conv := dbs.AiConversation{UserID: 900001, SessionID: "s-1", Harness: "rag"}
	otra := dbs.AiConversation{UserID: 900002, SessionID: "s-2", Harness: "sql"}
	for _, c := range []*dbs.AiConversation{&vacia, &conv, &otra} {
		require.NoError(t, dao.Create(nil, c))
	}

	require.NoError(t, dao.RecordTurn(nil, "s-1", "¿cómo creo un plan?", false))
	require.NoError(t, dao.RecordTurn(nil, "s-1", "otra pregunta", true))
	require.NoError(t, dao.RecordTurn(nil, "s-2", "x", false))

	got, err := dao.FindBySessionID(nil, "s-1")
	require.NoError(t, err)
	assert.Equal(t, "¿cómo creo un plan?", got.Title, "el título es el del primer turno")
	assert.Equal(t, 2, got.MessageCount)
	assert.Equal(t, "closed", got.Status)

	// Solo las del usuario y con al menos un turno (la vacía no se lista).
	list, err := dao.ListByUser(nil, 900001, 20)
	require.NoError(t, err)
	require.Len(t, list, 1)
	assert.Equal(t, "s-1", list[0].SessionID)

	missing, err := dao.FindBySessionID(nil, "no-existe")
	require.NoError(t, err)
	assert.Nil(t, missing)
}
