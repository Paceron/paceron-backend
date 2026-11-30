package daos

import (
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// contextDB asocia el contexto de la request a la query para que una
// cancelación libere la conexión del pool. Tolera ctx/Request nulos (scripts y
// tests) devolviendo el DB original.
func contextDB(ctx *gin.Context, db *gorm.DB) *gorm.DB {
	if ctx == nil || ctx.Request == nil {
		return db
	}
	return db.WithContext(ctx.Request.Context())
}
