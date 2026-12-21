package dbs

// AiParameter es la paramétrica de la integración con el servidor de IA. Hoy hay
// un solo registro, name = "AI_SERVER":
//   - text_val_one:    URL base del servidor de IA (harness), ej. http://127.0.0.1:8100
//   - text_val_two:    token de servicio (Bearer) del servidor de IA
//   - text_val_three:  harness a usar (default "rag")
//   - numeric_val_one: intentos fallidos consecutivos de conexión
//   - numeric_val_two: tope de fallos consecutivos antes de desactivar (default 10)
//
// Al llegar al tope, active pasa a false y el asistente queda apagado hasta que
// alguien cargue una clave/URL nueva y lo reactive.
type AiParameter struct {
	ID            int64   `gorm:"column:id;primaryKey;autoIncrement"`
	Name          string  `gorm:"column:name;type:varchar(10);not null;uniqueIndex"`
	Description   string  `gorm:"column:description;type:varchar(500)"`
	Active        bool    `gorm:"column:active;not null;default:false"`
	TextValOne    *string `gorm:"column:text_val_one;type:varchar(200)"`
	TextValTwo    *string `gorm:"column:text_val_two;type:varchar(200)"`
	TextValThree  *string `gorm:"column:text_val_three;type:varchar(200)"`
	TextValFour   *string `gorm:"column:text_val_four;type:varchar(200)"`
	NumericValOne *int    `gorm:"column:numeric_val_one"`
	NumericValTwo *int    `gorm:"column:numeric_val_two"`
}

func (AiParameter) TableName() string {
	return "ai_parameters"
}
