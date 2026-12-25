package tos

// Version es una versión publicada de ToS, sin estadísticas -- lo que
// necesita CUALQUIER usuario autenticado (GET /tos-versions/current). Las
// estadísticas de aceptación son admin-only (ver VersionWithStats).
type Version struct {
	ID           int64  `json:"id"`
	VersionLabel string `json:"version_label"`
	Content      string `json:"content"`
	PublishedBy  int64  `json:"published_by"`
	PublishedAt  string `json:"published_at"`
}

// VersionWithStats suma "cuántos aceptaron esta versión de cuántos usuarios
// totales" -- evita un N+1 del lado del frontend al listar (la lista ya trae
// la estadística de cada versión, no hace falta pedirla aparte por cada una).
type VersionWithStats struct {
	Version
	AcceptedCount int64 `json:"accepted_count"`
	TotalUsers    int64 `json:"total_users"`
}

// ListVersionsResponse es GET /admin/tos-versions.
type ListVersionsResponse struct {
	Versions []VersionWithStats `json:"versions"`
}

// AcceptanceStatsResponse es GET /admin/tos-versions/:id/acceptance-stats --
// mismo par accepted_count/total_users que ya viaja en VersionWithStats,
// expuesto también suelto para el caso de consultar una sola versión sin
// traer la lista entera.
type AcceptanceStatsResponse struct {
	VersionID     int64 `json:"version_id"`
	AcceptedCount int64 `json:"accepted_count"`
	TotalUsers    int64 `json:"total_users"`
}

// CurrentResponse es GET /tos-versions/current -- para CUALQUIER usuario
// autenticado (no admin-only). Version es nil si todavía no se publicó
// ninguna versión en este ambiente (antes del primer Publish): en ese caso
// Accepted siempre es true, no hay nada que bloquear.
type CurrentResponse struct {
	Version  *Version `json:"version"`
	Accepted bool     `json:"accepted"`
}
