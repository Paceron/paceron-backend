package postgresdb

// Accesos para los tests del paquete externo, que usan testutils (testutils
// importa este paquete, así que no pueden vivir adentro).
var (
	EnsureSchema      = ensureSchema
	SchemaFingerprint = schemaFingerprint
	SchemaModels      = schemaModels
)
