package tos

// PublishVersionRequest es el body de POST /admin/tos-versions. VersionLabel
// es un rótulo libre (ej. "2026-12-25", "v3") -- no se infiere ni autoincrementa,
// lo decide quien publica.
type PublishVersionRequest struct {
	VersionLabel string `json:"version_label" binding:"required"`
	Content      string `json:"content" binding:"required"`
}
