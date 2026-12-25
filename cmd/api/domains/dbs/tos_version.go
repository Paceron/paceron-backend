package dbs

import "time"

// TosVersion es una versión publicada de los Términos y Condiciones (D6,
// modulo-administrador-sistema). Content vive acá como fuente de verdad para
// usuarios ya logueados (reaceptación bloqueante) -- el archivo estático
// data/legal/terms-and-conditions.md del frontend sigue existiendo aparte,
// para la vista previa del registro (usuario todavía no autenticado, sin
// versión contra la cual comparar).
type TosVersion struct {
	ID           int64     `gorm:"column:id;primaryKey"`
	VersionLabel string    `gorm:"column:version_label;not null"`
	Content      string    `gorm:"column:content;not null"`
	PublishedBy  int64     `gorm:"column:published_by;not null"`
	PublishedAt  time.Time `gorm:"column:published_at;not null;autoCreateTime"`
}

func (TosVersion) TableName() string {
	return "tos_versions"
}
