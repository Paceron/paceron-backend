package app

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"

	"simple-arq-golang/cmd/api/daos"
	"simple-arq-golang/cmd/api/utils"
)

type stubPresenceDao struct {
	touchFn func(ctx *gin.Context, userID int64, at time.Time) error
	calls   int
}

func (m *stubPresenceDao) TouchLastSeen(ctx *gin.Context, userID int64, at time.Time) error {
	m.calls++
	if m.touchFn != nil {
		return m.touchFn(ctx, userID, at)
	}
	return nil
}

var _ daos.PresenceDaoInterface = (*stubPresenceDao)(nil)

func newTouchLastSeenTestContext(userID int64, setAuth bool) (*gin.Context, *httptest.ResponseRecorder) {
	gin.SetMode(gin.ReleaseMode)
	response := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(response)
	c.Request, _ = http.NewRequest(http.MethodGet, "/anything", nil)
	if setAuth {
		c.Set(utils.AuthUserIDKey, userID)
	}
	return c, response
}

func TestTouchLastSeenMiddleware_NoAuthContext_DoesNotTouch(t *testing.T) {
	presenceDao := &stubPresenceDao{}
	c, _ := newTouchLastSeenTestContext(1, false)

	TouchLastSeenMiddleware(presenceDao)(c)

	assert.Equal(t, 0, presenceDao.calls)
	assert.False(t, c.IsAborted())
}

func TestTouchLastSeenMiddleware_FirstRequest_Touches(t *testing.T) {
	presenceDao := &stubPresenceDao{}
	c, _ := newTouchLastSeenTestContext(1, true)

	TouchLastSeenMiddleware(presenceDao)(c)

	assert.Equal(t, 1, presenceDao.calls)
}

func TestTouchLastSeenMiddleware_ThrottlesWithinWindow(t *testing.T) {
	presenceDao := &stubPresenceDao{}
	middleware := TouchLastSeenMiddleware(presenceDao)

	c1, _ := newTouchLastSeenTestContext(1, true)
	middleware(c1)
	c2, _ := newTouchLastSeenTestContext(1, true)
	middleware(c2)

	assert.Equal(t, 1, presenceDao.calls)
}

func TestTouchLastSeenMiddleware_DoesNotThrottleAcrossDifferentUsers(t *testing.T) {
	presenceDao := &stubPresenceDao{}
	middleware := TouchLastSeenMiddleware(presenceDao)

	c1, _ := newTouchLastSeenTestContext(1, true)
	middleware(c1)
	c2, _ := newTouchLastSeenTestContext(2, true)
	middleware(c2)

	assert.Equal(t, 2, presenceDao.calls)
}

func TestTouchLastSeenMiddleware_DaoErrorDoesNotAbortRequest(t *testing.T) {
	presenceDao := &stubPresenceDao{
		touchFn: func(ctx *gin.Context, userID int64, at time.Time) error {
			return errors.New("db down")
		},
	}
	c, _ := newTouchLastSeenTestContext(1, true)

	TouchLastSeenMiddleware(presenceDao)(c)

	assert.False(t, c.IsAborted())
}
