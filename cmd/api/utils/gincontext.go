package utils

import (
	"context"

	"github.com/gin-gonic/gin"
)

// DetachContext copia el *gin.Context para trabajo que sigue después de la
// respuesta. Conserva keys y datos de logging, pero reemplaza Request por uno
// con contexto no cancelable: un request cancelado no corta la persistencia
// async. nil-safe.
func DetachContext(ctx *gin.Context) *gin.Context {
	if ctx == nil {
		return nil
	}
	detached := ctx.Copy()
	if ctx.Request != nil {
		detached.Request = ctx.Request.WithContext(context.WithoutCancel(ctx.Request.Context()))
	}
	return detached
}
