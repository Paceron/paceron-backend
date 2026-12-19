package services

import (
	"encoding/json"
	"fmt"

	"github.com/gin-gonic/gin"

	"simple-arq-golang/cmd/api/daos"
	"simple-arq-golang/cmd/api/domains/dbs"
	"simple-arq-golang/cmd/api/infrastructure/customlogger"
)

// adminRoleName es el nombre del rol de plataforma (moderación/administración),
// distinto de los roles de negocio "corredor"/"entrenador". Ver
// openspec/changes/modulo-administrador-sistema para el diseño completo.
const adminRoleName = "admin"

// IsPlatformAdmin resuelve si un usuario tiene el rol admin asignado y activo.
// Función de paquete, no un service, por el mismo motivo que isEntrenadorOfTeam/
// sendPushToUser: .agentics/CONVENTIONS.md prohíbe que un service importe a otro,
// y esta verificación la necesitan varios services (platform settings, admin
// role, el resto de los endpoints de este change) sin que se importen entre sí.
func IsPlatformAdmin(ctx *gin.Context, roleDao daos.RoleDaoInterface, userRoleDao daos.UserRoleDaoInterface, userID int64) (bool, error) {
	adminRole, err := roleDao.FindByName(ctx, adminRoleName)
	if err != nil {
		return false, fmt.Errorf("error resolviendo el rol admin: %w", err)
	}
	if adminRole == nil {
		// El rol admin todavía no fue seedeado en este ambiente (ver
		// scripts/seed_admin_role.sql) — nadie puede ser admin, pero no es un
		// error de la request en curso.
		return false, nil
	}

	userRole, err := userRoleDao.FindByUserAndRole(ctx, userID, adminRole.ID)
	if err != nil {
		return false, fmt.Errorf("error verificando el rol admin del usuario: %w", err)
	}
	if userRole == nil || userRole.Status != "active" {
		return false, nil
	}
	return true, nil
}

// WriteAdminAuditLog registra una acción administrativa. Best-effort: un fallo
// de escritura del audit log se loguea pero NO deshace ni bloquea la acción ya
// realizada (mismo criterio que el resto de las escrituras best-effort del
// repo, ej. sendPushToUser) — la acción administrativa ya ocurrió, perder su
// registro es grave mientras que como no detener al usuario por mas que el
// log falle lo cuida el operador de la plataforma, no al usuario final.
// before/after son opcionales: pasar nil cuando no aplique.
func WriteAdminAuditLog(ctx *gin.Context, auditDao daos.AdminAuditLogDaoInterface, actorID int64, action, entityType string, entityID int64, before, after interface{}) {
	entry := dbs.AdminAuditLog{
		ActorID:    actorID,
		Action:     action,
		EntityType: entityType,
		EntityID:   entityID,
		Before:     marshalAuditValue(ctx, before),
		After:      marshalAuditValue(ctx, after),
	}
	if err := auditDao.Create(ctx, &entry); err != nil {
		customlogger.Error(ctx, "error writing admin audit log", err,
			customlogger.Tag("action", action),
			customlogger.Tag("entity_type", entityType),
			customlogger.TagMethod("WriteAdminAuditLog"))
	}
}

func marshalAuditValue(ctx *gin.Context, value interface{}) *string {
	if value == nil {
		return nil
	}
	bytes, err := json.Marshal(value)
	if err != nil {
		customlogger.Error(ctx, "error marshaling admin audit log value", err,
			customlogger.TagMethod("marshalAuditValue"))
		return nil
	}
	serialized := string(bytes)
	return &serialized
}
